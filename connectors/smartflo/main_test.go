package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connecttest"
)

// Smartflo's catch-up and Test connection against a stand-in for its API that answers as its
// reference shows (docs.smartflo.tatatelebusiness.com: reference/generate-a-token, v1authrefresh,
// v1callrecords; made-up numbers and tokens).
type standIn struct {
	mu        sync.Mutex
	password  string
	bareOnly  bool // takes the token only without "Bearer "
	daysLeft  int
	logins    int
	refreshes int
	unauth    int
	queries   []string
	records   []map[string]any
	issued    int
	valid     map[string]bool
	others    []string // requests to anything but Smartflo's API
}

func (f *standIn) answer(o connect.Out) (*connect.Resp, error) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.valid == nil {
		f.valid = map[string]bool{}
	}
	u, err := url.Parse(o.URL)
	if err != nil || u.Scheme != "https" || u.Host != "api-smartflo.tatateleservices.com" {
		f.others = append(f.others, o.URL)
		return nil, connect.NoRetry("not Smartflo's API")
	}
	reply := func(status int, body string) (*connect.Resp, error) {
		return &connect.Resp{Status: status, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(body)}, nil
	}
	newToken := func() string {
		f.issued++
		t := fmt.Sprintf("jwt-test-%d", f.issued)
		f.valid[t] = true
		return t
	}
	authorized := func() (string, bool) {
		h := o.Header.Get("Authorization")
		t := strings.TrimPrefix(h, "Bearer ")
		if f.bareOnly && t != h {
			return t, false
		}
		return t, f.valid[t]
	}
	switch u.Path {
	case "/v1/auth/login":
		f.logins++
		var in struct{ Email, Password string }
		_ = json.Unmarshal(o.Body, &in)
		if o.Method != http.MethodPost || in.Email != "ringtrail@acme.test" || in.Password != f.password {
			return reply(http.StatusUnauthorized, `{"success": false, "message": "Invalid credentials"}`)
		}
		return reply(http.StatusOK, fmt.Sprintf(`{"success": true, "access_token": %q, "token_type": "bearer", "expires_in": 3600, "number_of_days_left": %d}`, newToken(), f.daysLeft))
	case "/v1/auth/refresh":
		f.refreshes++
		old, ok := authorized()
		if !ok {
			return reply(http.StatusOK, `{"success": false, "message": "Invalid token provided"}`)
		}
		delete(f.valid, old)
		return reply(http.StatusOK, fmt.Sprintf(`{"success": true, "access_token": %q, "token_type": "bearer", "expires_in": 3600, "number_of_days_left": 0}`, newToken()))
	case "/v1/call/records":
		if _, ok := authorized(); !ok {
			f.unauth++
			return reply(http.StatusUnauthorized, `{"success": false, "message": "Unauthorized"}`)
		}
		q := u.Query()
		f.queries = append(f.queries, q.Encode())
		var page, limit int
		fmt.Sscan(q.Get("page"), &page)
		fmt.Sscan(q.Get("limit"), &limit)
		from := (page - 1) * limit
		res := []map[string]any{}
		if from < len(f.records) {
			res = f.records[from:min(from+limit, len(f.records))]
		}
		b, _ := json.Marshal(map[string]any{"count": len(f.records), "limit": limit, "page": page, "results": res})
		return reply(http.StatusOK, string(b))
	}
	return reply(http.StatusNotFound, `{}`)
}

// record is a call record as reference/v1callrecords shows one.
func record(id, dir, status, client, date, clock string, answered int) map[string]any {
	return map[string]any{"id": "663c6bc92b66f80b611f8f40", "call_id": id, "uuid": "u-" + id, "direction": dir,
		"status": status, "description": "Call " + status, "client_number": client, "caller_id_num": "+" + client,
		"did_number": "+918012345678", "agent_number": "Extension-06047530219", "agent_number_with_prefix": "+919812345670",
		"agent_name": "Asha", "date": date, "time": clock, "end_stamp": date + " " + clock, "call_duration": answered + 10,
		"answered_seconds": answered, "recording_url": "https://cloudphone.tatateleservices.com/file/recording?callId=" + id + "&type=rec&token=not-real",
		"contact_details": map[string]any{"field_0": client, "field_1": "Priya"}}
}

// connection is the pretend Ringtrail for connection c_sf (the password exposed to the program, as
// its manifest says), with a clock the test moves; what the program kept from earlier tests goes.
func connection(f *standIn, settings map[string]string, now *time.Time) *connecttest.Backend {
	logins.Lock()
	logins.tokens, logins.refused = map[string]*token{}, map[string]string{}
	logins.Unlock()
	b := connecttest.New()
	b.ID, b.Settings, b.Hosts, b.Secrets = "c_sf", settings, f.answer, []string{"webhook_token"}
	b.Clock = func() time.Time { return *now }
	return b
}

var login = map[string]string{"api_email": "ringtrail@acme.test", "api_password": "pw-1"}

func TestCatchesUpOnCallsTheWebhookMissed(t *testing.T) {
	f := &standIn{password: "pw-1", records: []map[string]any{
		record("1796883125.4821903", "inbound", "answered", "919876543210", "2026-12-10", "11:42:05", 48),
		record("1796884302.4822117", "inbound", "missed", "919876543211", "2026-12-10", "12:01:42", 0),
		record("1796886910.4823560", "outbound", "answered", "919123456780", "2026-12-10", "12:45:10", 95),
	}}
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC) // 13:30 IST
	b := connection(f, login, &now)
	calls, err := smartflo{}.Poll(b.Ctx(), now.Add(-2*time.Hour-10*time.Minute), now)
	if err != nil || len(calls) != 3 {
		t.Fatalf("catch-up: %d %v", len(calls), err)
	}
	// IST, as Smartflo's records take it.
	if q := f.queries[0]; !strings.Contains(q, "from_date=2026-12-10+11%3A20%3A00") || !strings.Contains(q, "to_date=2026-12-10+13%3A30%3A00") ||
		!strings.Contains(q, "limit=100") || !strings.Contains(q, "page=1") {
		t.Errorf("the range: %s", q)
	}
	in, missed, out := calls[0], calls[1], calls[2]
	want := map[string]any{"call_id": "1796883125.4821903", "direction": "inbound", "call_status": "answered",
		"caller_id_number": "919876543210", "call_to_number": "+918012345678", "customer_number_with_prefix": "919876543210",
		"answered_agent_number": "+919812345670", "start_stamp": "2026-12-10 11:42:05", "billsec": "48",
		"recording_url": "https://cloudphone.tatateleservices.com/file/recording?callId=1796883125.4821903&type=rec&token=not-real"}
	for k, v := range want {
		if in[k] != v {
			t.Errorf("answered %s: %q, want %q", k, in[k], v)
		}
	}
	if missed["call_status"] != "missed" || missed["billsec"] != "0" || missed["customer_number_with_prefix"] != "919876543211" {
		t.Errorf("missed: %+v", missed)
	}
	if out["direction"] != "outbound" || out["caller_id_number"] != "+918012345678" || out["call_to_number"] != "919123456780" {
		t.Errorf("outgoing: %+v", out)
	}

	// Within the hour the token is used again; near its end it's renewed; long after, a new login.
	now = now.Add(20 * time.Minute)
	smartflo{}.Poll(b.Ctx(), now.Add(-30*time.Minute), now)
	now = now.Add(35 * time.Minute)
	smartflo{}.Poll(b.Ctx(), now.Add(-30*time.Minute), now)
	if f.logins != 1 || f.refreshes != 1 {
		t.Errorf("logins %d, renewals %d", f.logins, f.refreshes)
	}
	now = now.Add(3 * time.Hour)
	if _, err := (smartflo{}).Poll(b.Ctx(), now.Add(-30*time.Minute), now); err != nil || f.logins != 2 {
		t.Errorf("after a long pause: %v, logins %d", err, f.logins)
	}
	if f.unauth != 0 || len(f.others) != 0 {
		t.Errorf("401s: %d; elsewhere: %v", f.unauth, f.others)
	}
}

func TestPagesAndTheTokensOtherForm(t *testing.T) {
	f := &standIn{password: "pw-1", bareOnly: true}
	for i := 0; i < pageSize+5; i++ {
		f.records = append(f.records, record(fmt.Sprintf("17968831%02d.48", i), "inbound", "answered", "919876543210", "2026-12-10", "11:42:05", 10))
	}
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	b := connection(f, login, &now)
	if calls, err := (smartflo{}).Poll(b.Ctx(), now.Add(-time.Hour), now); err != nil || len(calls) != pageSize+5 {
		t.Fatalf("two pages: %d %v", len(calls), err)
	}
	// "Bearer" refused once, then the bare token, kept for the second page and the next run.
	smartflo{}.Poll(b.Ctx(), now.Add(-time.Hour), now)
	if f.unauth != 1 || f.logins != 1 || len(f.queries) != 4 {
		t.Errorf("401s %d, logins %d, pages %d", f.unauth, f.logins, len(f.queries))
	}
}

func TestNeverRetriesARefusedLogin(t *testing.T) {
	f := &standIn{password: "pw-new"}
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	b := connection(f, map[string]string{"api_email": "ringtrail@acme.test", "api_password": "pw-old"}, &now)
	for i := 0; i < 3; i++ {
		if _, err := (smartflo{}).Poll(b.Ctx(), now.Add(-time.Hour), now); !errors.Is(err, connect.ErrNoRetry) {
			t.Fatalf("refused: %v", err)
		}
	}
	if f.logins != 1 {
		t.Errorf("tried %d times: failed logins could lock the account", f.logins)
	}
	// The new password: tried at once.
	b.Settings["api_password"] = "pw-new"
	if _, err := (smartflo{}).Poll(b.Ctx(), now.Add(-time.Hour), now); err != nil || f.logins != 2 {
		t.Errorf("with the new password: %v, logins %d", err, f.logins)
	}

	// Without a login, no catch-up and no request: the connect service skips catch-up.
	g := &standIn{password: "pw-1"}
	b2 := connection(g, map[string]string{}, &now)
	if _, err := (smartflo{}).Poll(b2.Ctx(), now.Add(-time.Hour), now); !errors.Is(err, connect.ErrNoCredentials) || g.logins != 0 {
		t.Errorf("without a login: %v %d", err, g.logins)
	}
}

func TestTestConnection(t *testing.T) {
	f := &standIn{password: "pw-1", daysLeft: 6}
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	check := func(set map[string]string) (bool, string) {
		b := connection(f, set, &now)
		b.ID = "" // Test connection: no connection yet, nothing kept
		return smartflo{}.Check(b.Ctx())
	}
	if ok, msg := check(map[string]string{}); !ok || !strings.Contains(msg, "More options") {
		t.Errorf("no login: %v %q", ok, msg)
	}
	if ok, msg := check(map[string]string{"api_email": "ringtrail@acme.test", "api_password": "wrong"}); ok || !strings.Contains(msg, "refused") {
		t.Errorf("refused: %v %q", ok, msg)
	}
	if ok, msg := check(login); !ok || !strings.Contains(msg, "6 days") {
		t.Errorf("signed in: %v %q", ok, msg)
	}
	f.daysLeft = 40
	if ok, msg := check(login); !ok || !strings.Contains(msg, "every 30 minutes") {
		t.Errorf("signed in, the password far from due: %v %q", ok, msg)
	}
	if len(logins.tokens) != 0 || len(logins.refused) != 0 {
		t.Errorf("Test connection kept a token or a refusal: %v %v", logins.tokens, logins.refused)
	}
}

// A password with what JSON escapes goes in the login as it is (it is exposed to the program, so
// it isn't a placeholder put into the body by the connect service).
func TestPasswordAsItIs(t *testing.T) {
	f := &standIn{password: `p"w\1 ü`}
	now := time.Date(2026, 12, 10, 8, 0, 0, 0, time.UTC)
	b := connection(f, map[string]string{"api_email": " ringtrail@acme.test ", "api_password": `p"w\1 ü`}, &now)
	if _, err := (smartflo{}).Poll(b.Ctx(), now.Add(-time.Hour), now); err != nil || f.logins != 1 {
		t.Fatalf("login: %v, logins %d", err, f.logins)
	}
}

func TestRecordsInTheWebhooksShape(t *testing.T) {
	r := record("1.2", "Outbound", "Answered", "919123456780", "2026-12-10", "12:45:10", 95)
	r["agent_number_with_prefix"] = ""
	got := asWebhook(r)
	want := map[string]any{"call_id": "1.2", "direction": "outbound", "call_status": "answered",
		"caller_id_number": "+918012345678", "call_to_number": "919123456780", "customer_number_with_prefix": "919123456780",
		"answered_agent_number": "", "start_stamp": "2026-12-10 12:45:10", "end_stamp": "2026-12-10 12:45:10", "billsec": "95",
		"recording_url": "https://cloudphone.tatateleservices.com/file/recording?callId=1.2&type=rec&token=not-real"}
	for k, v := range want {
		if got[k] != v {
			t.Errorf("%s: %q, want %q", k, got[k], v)
		}
	}
	// An incoming call without client_number: the caller id; a number with spaces and dashes.
	in := record("1.3", "inbound", "answered", "", "2026-12-10", "12:45:10", 5)
	in["caller_id_num"], in["agent_number_with_prefix"] = "+919876543210", "+91 98123-45670"
	if c := asWebhook(in); c["caller_id_number"] != "+919876543210" || c["answered_agent_number"] != "+919812345670" {
		t.Errorf("incoming: %+v", c)
	}
	if asWebhook(map[string]any{"direction": "inbound"}) != nil {
		t.Error("a record without its call id isn't a call")
	}
	if c := asWebhook(map[string]any{"call_id": 1715235734.129662, "direction": "inbound"}); c == nil || c["call_id"] != "1715235734.129662" {
		t.Errorf("a call id as a number: %+v", c)
	}
}

// Its manifest lists the steps its code takes, and exposes the login password to it (only that).
func TestManifest(t *testing.T) {
	b, err := os.ReadFile("connector.yml")
	if err != nil {
		t.Fatal(err)
	}
	if got := connect.StepsOf(smartflo{}); !slices.Equal(got, []string{connect.StepCheck, connect.StepPoll}) {
		t.Fatalf("its code takes %v", got)
	}
	m := string(b)
	if !strings.Contains(m, "  steps: [check, poll]\n") {
		t.Error("connector.yml doesn't list its steps")
	}
	if strings.Count(m, "expose: program") != 1 || !strings.Contains(m, `{key: api_password, label: "Smartflo login password", type: secret, advanced: true, expose: program,`) {
		t.Error("only the login password is exposed to the program")
	}
}
