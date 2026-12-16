package connect

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"time"
)

// The building blocks a Go connector's code may use: requests to its own hosts, its
// own address, its own storage, and, with the scopes for them, the team, leads, notifications and
// tasks. The last ones are routes of the Ringtrail service that only this service's token opens
// (/v1/connect/<connection>/…); the service checks each against the connection's manifest (its
// scopes and budgets) and the admin's settings (its audience) before doing anything, so what
// the code decides can never go past them.

// ErrNotRunning: a block that needs the connection running, asked for during Test connection.
var ErrNotRunning = errors.New("only while the connection runs, not during Test connection")

// ErrRefused: the service said no: a scope the manifest lacks, someone outside the audience, a
// lead or person that isn't one. Another try won't change it.
var ErrRefused = errors.New("refused")

// LaterError: not now (a daily budget used up, quiet hours); Until says when.
type LaterError struct {
	Until time.Time
	Why   string
}

func (e *LaterError) Error() string { return e.Why }

// IsLater: err is Ringtrail's "not now" (night, or today's notifications or tasks used up): keep
// what was to happen (Save) and do it then, or let it go.
func IsLater(err error) bool {
	var l *LaterError
	return errors.As(err, &l)
}

// --- requests ---

// Out is one request to a host the manifest lists.
type Out struct {
	Method   string // GET (default), POST, PUT, PATCH, DELETE
	URL      string
	Header   http.Header // its own; the manifest's credentials are added on their hosts
	Body     []byte
	MaxBytes int64 // of the answer; default 1 MB
}

// SecretRef is how a program sees a secret setting, "{{secret:<key>}}" (from server 0.1.77; before,
// its value): put it where a request needs the value (its address, a header, its body) and the
// connect service puts the value in, on the manifest's hosts only. A secret whose setting says
// expose: program is seen as it is.
func SecretRef(key string) string { return "{{secret:" + key + "}}" }

// Resp is what came back.
type Resp struct {
	Status int
	Header http.Header
	Body   []byte
}

// Do sends o. An Authorization header of the code's own (a token it signed in for) goes only to
// o's host; a redirect elsewhere drops it.
func (c *Ctx) Do(o Out) (*Resp, error) {
	if o.Method == "" {
		o.Method = http.MethodGet
	}
	if o.MaxBytes <= 0 {
		o.MaxBytes = 1 << 20
	}
	return c.b.Do(c, o)
}

// Get fetches an address the manifest may reach: its status and at most maxBytes of its body.
func (c *Ctx) Get(raw string, maxBytes int64) (int, []byte, error) {
	r, err := c.Do(Out{URL: raw, MaxBytes: maxBytes})
	if err != nil {
		return 0, nil, err
	}
	return r.Status, r.Body, nil
}

// PostForm posts a form (a sign-in's token exchange).
func (c *Ctx) PostForm(raw string, form url.Values, header http.Header) (*Resp, error) {
	h := header.Clone()
	if h == nil {
		h = http.Header{}
	}
	h.Set("Content-Type", "application/x-www-form-urlencoded")
	return c.Do(Out{Method: http.MethodPost, URL: raw, Header: h, Body: []byte(form.Encode())})
}

// PostJSON posts v as JSON.
func (c *Ctx) PostJSON(raw string, v any, header http.Header) (*Resp, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	h := header.Clone()
	if h == nil {
		h = http.Header{}
	}
	h.Set("Content-Type", "application/json")
	return c.Do(Out{Method: http.MethodPost, URL: raw, Header: h, Body: b})
}

// --- the connection itself ---

// Address is the connection's own address (a Receiver's: a sign-in's return address, a link in a
// task); "" for other connectors and during Test connection.
func (c *Ctx) Address() string { return c.b.Address() }

// Setting is one of the connection's settings as entered (secrets too: the code may need one in
// a request body, a sign-in's client secret). Never log it.
func (c *Ctx) Setting(key string) string { return c.b.Setting(key) }

// Now is the service's clock (tests set it).
func (c *Ctx) Now() time.Time { return c.b.Now() }

// Log notes something about the run on the service's log (never a key or a person's details).
func (c *Ctx) Log(msg string, args ...any) { c.b.Log(msg, args...) }

// --- storage ---

// Storage limits: each value, and the keys a connection may keep.
const (
	MaxStoreValue = 16 << 10
	MaxStoreKeys  = 50
)

// StoreKeyOK: a storage key is short and plain.
func StoreKeyOK(k string) bool {
	if k == "" || len(k) > 64 || strings.HasPrefix(k, "_") {
		return false
	}
	for _, r := range k {
		if !(r >= 'a' && r <= 'z' || r >= '0' && r <= '9' || r == '_' || r == '.' || r == '-') {
			return false
		}
	}
	return true
}

// Load is one value the connection keeps ("" when there is none). Kept encrypted in Ringtrail's
// database, removed with the connection.
func (c *Ctx) Load(key string) (string, error) {
	all, err := c.LoadAll()
	return all[key], err
}

// LoadAll is everything the connection keeps.
func (c *Ctx) LoadAll() (map[string]string, error) {
	var out struct {
		Values map[string]string `json:"values"`
	}
	if err := c.api(http.MethodGet, "/store", nil, &out); err != nil {
		return nil, err
	}
	if out.Values == nil {
		out.Values = map[string]string{}
	}
	return out.Values, nil
}

// Save keeps value under key ("" removes it): lower-case letters, digits and . _ -, up to 64;
// at most 16 KB a value and 50 keys.
func (c *Ctx) Save(key, value string) error {
	if !StoreKeyOK(key) {
		return fmt.Errorf("%w: storage key %q", ErrNotAllowed, key)
	}
	if len(value) > MaxStoreValue {
		return fmt.Errorf("%w: over %d KB", ErrNotAllowed, MaxStoreValue>>10)
	}
	return c.api(http.MethodPut, "/store/"+key, map[string]string{"value": value}, nil)
}

// --- the team and leads ---

// Person is someone on the team (users.read). CanNotify: in this connection's audience (everyone,
// unless an admin narrowed it to the admins or a team): notifications and tasks go only to them.
type Person struct {
	ID        string    `json:"id"`
	Name      string    `json:"name"`
	Admin     bool      `json:"admin,omitempty"`
	Teams     []TeamRef `json:"teams"`
	CanNotify bool      `json:"can_notify"`
}

type TeamRef struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// Team is everyone who can take work.
func (c *Ctx) Team() ([]Person, error) {
	var out struct {
		People []Person `json:"people"`
	}
	err := c.api(http.MethodGet, "/team", nil, &out)
	return out.People, err
}

// LeadInfo is a lead as a Go connector sees it (leads.read).
type LeadInfo struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Status    string `json:"status"`
	Source    string `json:"source"`
	OwnerID   string `json:"owner_id"`
	OwnerName string `json:"owner_name"`
}

// LeadByPhone is the lead with this number (nil: none).
func (c *Ctx) LeadByPhone(phone string) (*LeadInfo, error) {
	return c.lead(url.Values{"phone": {phone}})
}

// Lead is a lead by its id (nil: none).
func (c *Ctx) Lead(id string) (*LeadInfo, error) {
	return c.lead(url.Values{"id": {id}})
}

func (c *Ctx) lead(q url.Values) (*LeadInfo, error) {
	var out struct {
		Lead *LeadInfo `json:"lead"`
	}
	err := c.api(http.MethodGet, "/lead?"+q.Encode(), nil, &out)
	return out.Lead, err
}

// TaskInfo is a task as it is now (tasks.read): an event's task looked at again.
type TaskInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Status  string `json:"status"`
	Done    bool   `json:"done"` // completed or cancelled
	OwnerID string `json:"owner_id"`
	LeadID  string `json:"lead_id"`
}

// Task is a task by its id (nil: none, or deleted).
func (c *Ctx) Task(id string) (*TaskInfo, error) {
	var out struct {
		Task *TaskInfo `json:"task"`
	}
	err := c.api(http.MethodGet, "/task/"+url.PathEscape(id), nil, &out)
	return out.Task, err
}

// --- visits and assets (server 0.1.59) ---

// Ref is a record named by its id.
type Ref struct {
	ID   string `json:"id"`
	Name string `json:"name"`
}

// VisitInfo is a site visit (visits.read): who went, when, the address, what was seen and the
// lead. Never its coordinates: that is where a person was. Summary is the note's summary, once
// it has one (it may come after the visit ended).
type VisitInfo struct {
	ID        string     `json:"id"`
	Name      string     `json:"name"`
	How       string     `json:"how"` // how it was recorded (the CRM's value)
	UserID    string     `json:"user_id"`
	User      string     `json:"user"`
	ArrivedAt time.Time  `json:"arrived_at"`
	LeftAt    *time.Time `json:"left_at,omitempty"` // nil: still there
	Minutes   int        `json:"minutes,omitempty"` // 0: not known
	Address   string     `json:"address,omitempty"`
	Verified  bool       `json:"verified"` // the phone placed them there
	LeadID    string     `json:"lead_id,omitempty"`
	LeadName  string     `json:"lead_name,omitempty"`
	Assets    []Ref      `json:"assets"`
	Category  string     `json:"category,omitempty"`
	Summary   string     `json:"summary,omitempty"`
}

// Visit is a visit by its id (nil: none, or deleted).
func (c *Ctx) Visit(id string) (*VisitInfo, error) {
	var out struct {
		Visit *VisitInfo `json:"visit"`
	}
	err := c.api(http.MethodGet, "/visit/"+url.PathEscape(id), nil, &out)
	return out.Visit, err
}

// Visits are the visits that started from..to (at most 31 days), oldest first: at most 200, and
// more says there were others after the last (ask again from its ArrivedAt).
func (c *Ctx) Visits(from, to time.Time) (visits []VisitInfo, more bool, err error) {
	var out struct {
		Visits []VisitInfo `json:"visits"`
		More   bool        `json:"more"`
	}
	q := url.Values{"from": {from.UTC().Format(time.RFC3339)}, "to": {to.UTC().Format(time.RFC3339)}}
	err = c.api(http.MethodGet, "/visits?"+q.Encode(), nil, &out)
	return out.Visits, out.More, err
}

// AssetInfo is an asset (assets.read): what it is, where (a place, not a person: its
// coordinates are given), the lead who listed it, and the business's own fields by their keys
// (Business settings: whatever the business describes its assets with).
type AssetInfo struct {
	ID          string         `json:"id"`
	Name        string         `json:"name"`
	Type        string         `json:"type,omitempty"`
	Status      string         `json:"status,omitempty"`
	Description string         `json:"description,omitempty"`
	Address     string         `json:"address,omitempty"`
	Lat         *float64       `json:"lat,omitempty"`
	Lng         *float64       `json:"lng,omitempty"`
	Sold        bool           `json:"sold"`
	ListedBy    *Ref           `json:"listed_by,omitempty"` // a lead
	OwnerID     string         `json:"owner_id,omitempty"`
	Photos      int            `json:"photos"`
	CreatedAt   time.Time      `json:"created_at"`
	Fields      map[string]any `json:"fields"`
}

// Asset is an asset by its id (nil: none, or deleted).
func (c *Ctx) Asset(id string) (*AssetInfo, error) {
	var out struct {
		Asset *AssetInfo `json:"asset"`
	}
	err := c.api(http.MethodGet, "/asset/"+url.PathEscape(id), nil, &out)
	return out.Asset, err
}

// --- notifications and tasks ---

// To is whom a notification is for: any mix of people, teams, a lead's owner, or everyone. Only
// those in the connection's audience get it.
type To struct {
	People   []string `json:"people,omitempty"`
	Teams    []string `json:"teams,omitempty"`
	OwnerOf  string   `json:"owner_of,omitempty"` // a lead's id
	Everyone bool     `json:"everyone,omitempty"`
}

// Notice is one notification to people's phones: a title and a line, and the lead it opens.
type Notice struct {
	To     To     `json:"to"`
	Title  string `json:"title"` // up to 90 characters
	Body   string `json:"body"`  // up to 160
	LeadID string `json:"lead_id,omitempty"`
	// Key: a notice with the same key from this connection within 7 days isn't sent again, so a
	// step tried again (an event that failed half-way) never tells anyone twice.
	Key string `json:"key,omitempty"`
}

// NoticeResult: who it went to, and who not and why (outside the audience, turned it off, today's
// share used).
type NoticeResult struct {
	Sent    []string          `json:"sent"`
	Skipped map[string]string `json:"skipped,omitempty"`
	Already bool              `json:"already,omitempty"` // its key was sent before: nothing now
}

// Notify sends n (notify.send). Night (21:00 to 08:00 IST) and a used-up daily budget answer
// a LaterError: keep it (Save) and send it then, or let it go (in an event, returning it brings
// the event back then). Give it a Key when the step that sends it may run again.
func (c *Ctx) Notify(n Notice) (*NoticeResult, error) {
	var out NoticeResult
	err := c.api(http.MethodPost, "/notify", n, &out)
	return &out, err
}

// NotifyMax: the most people one notification may go to.
const NotifyMax = 200

// NotifyAll sends n to everyone the connection may tell (CanNotify: its audience), NotifyMax at a
// time, in the same order every time (by id); with a Key, each batch is keyed <Key>.<its number>,
// so a step tried again tells nobody twice. n.To is ignored. It needs users.read and notify.send.
// sent: how many it reached now (none when each batch's key went before); a "not now" stops it
// (IsLater), and the next try with the same Key goes on from the batch it stopped at.
func (c *Ctx) NotifyAll(n Notice) (sent int, err error) {
	team, err := c.Team()
	if err != nil {
		return 0, err
	}
	var ids []string
	for _, p := range team {
		if p.CanNotify {
			ids = append(ids, p.ID)
		}
	}
	slices.Sort(ids)
	for i := 0; i < len(ids); i += NotifyMax {
		b := n
		b.To = To{People: ids[i:min(i+NotifyMax, len(ids))]}
		if n.Key != "" {
			b.Key = n.Key + "." + strconv.Itoa(i/NotifyMax)
		}
		r, err := c.Notify(b)
		if err != nil {
			return sent, err
		}
		sent += len(r.Sent)
	}
	return sent, nil
}

// TaskIn is a task for one person: To (a person's id) or the owner of OwnerOf (a lead's id).
// Key: the same key while its task is still open gives that task back, not a new one ("sign-in").
type TaskIn struct {
	To      string    `json:"to,omitempty"`
	OwnerOf string    `json:"owner_of,omitempty"`
	Name    string    `json:"name"`              // up to 150 characters
	Details string    `json:"details,omitempty"` // up to 2,000; a link in it can be tapped
	Due     time.Time `json:"due,omitempty"`     // default: in an hour
	LeadID  string    `json:"lead_id,omitempty"` // the lead it's about
	Key     string    `json:"key,omitempty"`
}

type TaskResult struct {
	ID       string `json:"id"`
	Existing bool   `json:"existing,omitempty"`
}

// AddTask adds a task (tasks.create), shown as from the connection.
func (c *Ctx) AddTask(t TaskIn) (*TaskResult, error) {
	var out TaskResult
	err := c.api(http.MethodPost, "/task", t, &out)
	return &out, err
}

// api calls the Ringtrail service for this connection.
func (c *Ctx) api(method, sub string, in, out any) error {
	var body []byte
	ct := ""
	if in != nil {
		b, err := json.Marshal(in)
		if err != nil {
			return err
		}
		body, ct = b, "application/json"
	}
	status, b, err := c.b.Call(c, method, sub, ct, body, 4<<20)
	if err != nil {
		return err
	}
	if status/100 == 2 {
		if out != nil {
			return json.Unmarshal(b, out)
		}
		return nil
	}
	return ServiceError(status, b)
}

// ServiceError is the service's answer other than 2xx as the code sees it: "not now" (429) a
// LaterError, a refusal ErrRefused (ErrNotSetUp when the CRM lacks what the block needs), anything
// else an error another try may not have.
func ServiceError(status int, b []byte) error {
	var e struct {
		Error       string `json:"error"`
		Reason      string `json:"reason"`
		Code        string `json:"code"`
		PausedUntil string `json:"paused_until"`
	}
	_ = json.Unmarshal(b, &e)
	msg := firstNonEmpty(e.Error, e.Reason, fmt.Sprintf("the service answered HTTP %d", status))
	switch {
	case status == http.StatusTooManyRequests:
		until, _ := time.Parse(time.RFC3339, e.PausedUntil)
		return &LaterError{Until: until, Why: msg}
	case e.Code == "not_set_up":
		return &stepError{ErrNotSetUp, msg}
	case status == http.StatusForbidden || status == http.StatusNotFound ||
		status == http.StatusUnprocessableEntity || status == http.StatusBadRequest:
		return &stepError{ErrRefused, msg}
	}
	return errors.New(msg)
}

func firstNonEmpty(v ...string) string {
	for _, s := range v {
		if s != "" {
			return s
		}
	}
	return ""
}
