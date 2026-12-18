package main

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// Tata Tele Smartflo's program (connector.yml beside it): catching up on calls its webhook missed
// (Ringtrail restarting, a send that failed), from Smartflo's call records, and a Test connection
// that tries the login. API reference: docs.smartflo.tatatelebusiness.com (reference/
// generate-a-token, v1authrefresh, v1callrecords).
//   - Smartflo's API has no lasting key: a login (POST /v1/auth/login with the account's email
//     and password) gives a token for an hour (expires_in), and POST /v1/auth/refresh with it
//     gives the next one. The program keeps the token in memory, renews it before its hour is up
//     and logs in again when renewing fails (after a restart, or a pause over an hour).
//   - A login Smartflo refuses isn't tried again until the email or password changes: failed
//     logins count (login_failed_count) and could lock the account. Smartflo asks for a new
//     password every 90 days (number_of_days_left): Test connection says when it's near. The
//     password is exposed to this program (expose: program) for that: it is hashed with the email
//     to notice a change, and goes in the login's JSON body as it is.
//   - The docs don't say whether the records' Authorization is "Bearer <token>" or the bare token
//     (refresh's example is bare, the login says token_type bearer): Bearer first, then the bare
//     token if Smartflo answers 401, and the one that worked is kept.
//   - The records' fields aren't the webhook's: each record is put in the shape of the webhook
//     body the setup steps give, so the manifest's one map reads both, and a call both bring is
//     one call (call_id). Times are IST (the docs' example: call_id 1715235734.129662, a Unix
//     time, is 2024-05-09 11:52:14 IST, its date and time).
type smartflo struct{}

func main() { connect.Serve(smartflo{}) }

// api: Smartflo's API (a test build points it at a stand-in: -ldflags -X main.api=…).
var api = "https://api-smartflo.tatateleservices.com"

const (
	pageSize = 100 // records a page (the docs give no maximum)
	maxPages = 50  // 5,000 calls a catch-up; more come next time (logged)
	renew    = 10 * time.Minute
)

// ist: India's time, which has no summer time (so no zone files are needed).
var ist = time.FixedZone("IST", 5*3600+1800)

// logins: each connection's token while the program runs, and logins Smartflo refused (by the
// email and password's hash), never tried again.
var logins = struct {
	sync.Mutex
	tokens  map[string]*token
	refused map[string]string
}{tokens: map[string]*token{}, refused: map[string]string{}}

type token struct {
	creds string // the hash of the email and password it came from
	value string
	until time.Time
	bare  bool // Smartflo took the token without "Bearer "
}

type auth struct {
	Success   any    `json:"success"` // true, or "false" (a string) in some answers
	Token     string `json:"access_token"`
	ExpiresIn int    `json:"expires_in"`
	DaysLeft  *int   `json:"number_of_days_left"`
	Message   string `json:"message"`
}

func (a *auth) ok() bool { return a.Token != "" && a.Success != false && a.Success != "false" }

// errRefused: Smartflo refused the email and password.
var errRefused = connect.NoRetry("Smartflo refused the email and password: enter them again under More options")

func creds(c *connect.Ctx) (email, password, hash string, err error) {
	email, password = strings.TrimSpace(c.Setting("api_email")), c.Setting("api_password")
	if email == "" || password == "" {
		return "", "", "", connect.ErrNoCredentials
	}
	h := sha256.Sum256([]byte(email + "\x00" + password))
	return email, password, hex.EncodeToString(h[:]), nil
}

// login signs in with the connection's email and password.
func (smartflo) login(c *connect.Ctx, email, password string) (*auth, error) {
	r, err := c.PostJSON(api+"/v1/auth/login", map[string]string{"email": email, "password": password},
		http.Header{"Accept": {"application/json"}})
	if err != nil {
		return nil, err
	}
	var a auth
	_ = json.Unmarshal(r.Body, &a)
	switch {
	case r.Status == http.StatusOK && a.ok():
		return &a, nil
	case r.Status == http.StatusOK, r.Status == http.StatusBadRequest, r.Status == http.StatusUnauthorized,
		r.Status == http.StatusForbidden, r.Status == http.StatusUnprocessableEntity:
		return nil, errRefused
	}
	return nil, fmt.Errorf("Smartflo answered HTTP %d", r.Status)
}

// refresh trades a token still in its hour for the next one.
func (smartflo) refresh(c *connect.Ctx, t *token) (*auth, error) {
	r, err := c.Do(connect.Out{Method: http.MethodPost, URL: api + "/v1/auth/refresh",
		Header: http.Header{"Authorization": {t.header()}, "Accept": {"application/json"}}})
	if err != nil {
		return nil, err
	}
	var a auth
	if r.Status != http.StatusOK || json.Unmarshal(r.Body, &a) != nil || !a.ok() {
		return nil, fmt.Errorf("Smartflo didn't renew the token (HTTP %d)", r.Status)
	}
	return &a, nil
}

func (t *token) header() string {
	if t.bare {
		return t.value
	}
	return "Bearer " + t.value
}

func (t *token) take(a *auth, now time.Time) {
	t.value = a.Token
	life := time.Duration(a.ExpiresIn) * time.Second
	if life <= 0 || life > 24*time.Hour {
		life = time.Hour
	}
	t.until = now.Add(life)
}

// token is the connection's token: the one it has, renewed when its hour is nearly up, or a new
// login (fresh: always).
func (s smartflo) token(c *connect.Ctx, fresh bool) (*token, error) {
	email, password, hash, err := creds(c)
	if err != nil {
		return nil, err
	}
	id := c.Connection()
	now := c.Now()
	logins.Lock()
	t := logins.tokens[id]
	refused := logins.refused[id] == hash
	logins.Unlock()
	if refused {
		return nil, errRefused
	}
	if t != nil && t.creds == hash && !fresh {
		if now.Before(t.until.Add(-renew)) {
			return t, nil
		}
		if now.Before(t.until) {
			if a, err := s.refresh(c, t); err == nil {
				n := &token{creds: hash, bare: t.bare}
				n.take(a, now)
				s.keep(id, n)
				return n, nil
			}
		}
	}
	a, err := s.login(c, email, password)
	if errors.Is(err, errRefused) && id != "" {
		logins.Lock()
		logins.refused[id] = hash
		delete(logins.tokens, id)
		logins.Unlock()
		c.Log("Smartflo refused the login: not tried again until the email or password changes")
	}
	if err != nil {
		return nil, err
	}
	n := &token{creds: hash}
	if t != nil {
		n.bare = t.bare
	}
	n.take(a, now)
	s.keep(id, n)
	return n, nil
}

func (smartflo) keep(id string, t *token) {
	if id == "" {
		return // Test connection: nothing kept
	}
	logins.Lock()
	logins.tokens[id] = t
	logins.Unlock()
}

// records fetches one page of call records: Bearer first, then the bare token on a 401 (and
// that's kept), then a new login.
func (s smartflo) records(c *connect.Ctx, q url.Values) ([]map[string]any, error) {
	u := api + "/v1/call/records?" + q.Encode()
	t, err := s.token(c, false)
	if err != nil {
		return nil, err
	}
	for try := 0; ; try++ {
		r, err := c.Do(connect.Out{URL: u, Header: http.Header{"Authorization": {t.header()}, "Accept": {"application/json"}},
			MaxBytes: 8 << 20})
		if err != nil {
			return nil, err
		}
		if r.Status == http.StatusUnauthorized && try < 2 {
			t.bare = !t.bare // the other way of sending it; on the second 401, back, with a new login
			if try == 1 {
				if t, err = s.token(c, true); err != nil {
					return nil, err
				}
			}
			continue
		}
		if r.Status != http.StatusOK {
			return nil, fmt.Errorf("Smartflo's call records answered HTTP %d", r.Status)
		}
		var page struct {
			Results []map[string]any `json:"results"`
		}
		if err := json.Unmarshal(r.Body, &page); err != nil {
			return nil, errors.New("Smartflo's call records aren't JSON")
		}
		return page.Results, nil
	}
}

// Poll: every call Smartflo recorded from since to until, as the webhook would have sent it.
func (s smartflo) Poll(c *connect.Ctx, since, until time.Time) ([]map[string]any, error) {
	const layout = "2006-01-02 15:04:05"
	var out []map[string]any
	for page := 1; page <= maxPages; page++ {
		recs, err := s.records(c, url.Values{"from_date": {since.In(ist).Format(layout)},
			"to_date": {until.In(ist).Format(layout)}, "page": {strconv.Itoa(page)}, "limit": {strconv.Itoa(pageSize)}})
		if err != nil {
			return nil, err
		}
		for _, r := range recs {
			if call := asWebhook(r); call != nil {
				out = append(out, call)
			}
		}
		if len(recs) < pageSize {
			return out, nil
		}
	}
	c.Log("Smartflo catch-up: more calls than it fetches at once; the rest are left", "calls", len(out))
	return out, nil
}

// A number Smartflo writes as a phone number (not "Extension-0604…").
var phone = regexp.MustCompile(`^\+?[0-9]{10,13}$`)

// asWebhook puts a call record in the webhook body's shape (connector.yml, copy.steps).
func asWebhook(r map[string]any) map[string]any {
	str := func(k string) string {
		switch v := r[k].(type) {
		case string:
			return strings.TrimSpace(v)
		case float64:
			return strconv.FormatFloat(v, 'f', -1, 64)
		case int:
			return strconv.Itoa(v)
		case json.Number:
			return v.String()
		}
		return ""
	}
	id := str("call_id")
	if id == "" {
		return nil
	}
	dir := strings.ToLower(str("direction"))
	client, did := str("client_number"), str("did_number")
	agent := ""
	for _, k := range []string{"agent_number_with_prefix", "agent_number"} {
		if v := strings.NewReplacer(" ", "", "-", "").Replace(str(k)); phone.MatchString(v) {
			agent = v
			break
		}
	}
	start := ""
	if d, t := str("date"), str("time"); d != "" && t != "" {
		start = d + " " + t
	}
	call := map[string]any{"call_id": id, "direction": dir, "call_status": strings.ToLower(str("status")),
		"customer_number_with_prefix": client, "answered_agent_number": agent, "start_stamp": start,
		"end_stamp": str("end_stamp"), "billsec": str("answered_seconds"), "recording_url": str("recording_url")}
	if strings.HasPrefix(dir, "in") {
		call["caller_id_number"], call["call_to_number"] = firstNonEmpty(client, str("caller_id_num")), did
	} else {
		call["caller_id_number"], call["call_to_number"] = did, client
	}
	return call
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}

// Check: Test connection tries the login, when one is given.
func (s smartflo) Check(c *connect.Ctx) (bool, string) {
	email, password, _, err := creds(c)
	if err != nil {
		return true, "Calls come in by the webhook. To also catch up on calls it misses, add a Smartflo login under More options."
	}
	a, err := s.login(c, email, password)
	switch {
	case errors.Is(err, errRefused):
		return false, "Smartflo refused the email and password."
	case err != nil:
		return false, "couldn't reach Smartflo: " + err.Error()
	case a.DaysLeft != nil && *a.DaysLeft > 0 && *a.DaysLeft <= 14:
		return true, fmt.Sprintf("Signed in to Smartflo. It asks for a new password in %d days: enter the new one here when you change it.", *a.DaysLeft)
	}
	return true, "Signed in to Smartflo: calls the webhook misses are fetched every 30 minutes."
}
