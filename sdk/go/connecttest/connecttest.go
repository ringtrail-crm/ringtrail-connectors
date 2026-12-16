// Package connecttest is a pretend Ringtrail for a Go connector's own tests: the connection's
// settings, a team, what it keeps, and the notifications and tasks it sends, answered as Ringtrail
// answers them (a notification's key isn't sent twice, 21:00 to 08:00 India time is "not now", a
// day's budget runs out, someone outside the connection's audience is refused); requests to its
// hosts go to Hosts. Ringtrail's own tests run one suite against this, the tool's pretend
// Ringtrail and the real service (Conformance), so they answer alike.
//
//	b := connecttest.New()
//	b.Settings["city"] = "Kolkata"
//	err := myConnector{}.Scheduled(b.Ctx(), "morning")
//	// b.Notices(), b.Tasks(), b.Values()
//
// Standard library only.
package connecttest

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// Schedule is one of the connection's schedules: its next run after a time, and its time in words.
type Schedule struct {
	Next func(after time.Time) time.Time
	When string
}

// Sent is a notification as Ringtrail took it: what was asked, and whom it reached.
type Sent struct {
	connect.Notice
	To []string // whom it reached
	At time.Time
}

// Lead is a lead as Ringtrail has it: what a connector sees, and its numbers (LeadByPhone).
type Lead struct {
	connect.LeadInfo
	Phones []string
}

// Task is a task given, and whether it is done (Done).
type Task struct {
	connect.TaskIn
	ID   string
	Done bool
	At   time.Time
}

// Backend is the pretend Ringtrail (connect.Backend). Set its fields before the first step; read
// what happened with its methods. Its zero value works: New fills in the defaults the same way.
type Backend struct {
	ID       string            // the connection's id (default "c_test")
	Settings map[string]string // as entered
	Addr     string            // its own address, a Receiver's ("" none)
	Clock    func() time.Time  // nil: time.Now
	// Team: everyone who can take work; CanNotify marks those in the connection's audience (default:
	// Asha and Ravi, both).
	Team  []connect.Person
	Leads []Lead
	// Scopes: what its manifest asks for (nil: every scope); a block that needs another is refused.
	Scopes []string
	// Budgets: a day's limit by scope, "notify.send" and "tasks.create" (none: no limit).
	Budgets   map[string]int
	Schedules map[string]Schedule
	// Hosts answers its requests to its hosts (nil: nothing goes out, each refused for good).
	Hosts func(o connect.Out) (*connect.Resp, error)
	// Secrets: the settings that are secrets (type: secret, without expose: program). As on a server
	// (from 0.1.77), Setting gives connect.SecretRef(key), and Do puts the value in where a request
	// carries it before Hosts sees it.
	Secrets []string
	// Blocks: what it offers (nil: every block this SDK names).
	Blocks []string

	mu      sync.Mutex
	ready   bool
	values  map[string]string // with Ringtrail's own, "_…"
	notices []Sent
	tasks   []Task
	logs    []string
	acts    map[string][]act // "notify", "task"
}

type act struct {
	who string
	at  time.Time
}

// The limits Ringtrail keeps.
const (
	NotifyPerPerson = 10                 // a connection's notifications one person gets a day
	noticeKeyKeep   = 7 * 24 * time.Hour // a notification's key holds this long
)

// IST is India time, the day Ringtrail counts budgets and quiet hours by.
var IST = time.FixedZone("IST", 5*3600+30*60)

// New is a pretend Ringtrail with two people, both in the audience, and no settings.
func New() *Backend {
	b := &Backend{}
	b.init()
	return b
}

func (b *Backend) init() {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.ready {
		return
	}
	b.ready = true
	if b.ID == "" {
		b.ID = "c_test"
	}
	if b.Settings == nil {
		b.Settings = map[string]string{}
	}
	if b.Team == nil {
		b.Team = []connect.Person{
			{ID: "u1", Name: "Asha Rao", CanNotify: true, Teams: []connect.TeamRef{}},
			{ID: "u2", Name: "Ravi Kumar", CanNotify: true, Teams: []connect.TeamRef{}},
		}
	}
	b.values, b.acts = map[string]string{}, map[string][]act{}
}

// Ctx is a step's Ctx on this backend.
func (b *Backend) Ctx() *connect.Ctx { return b.CtxWith(context.Background()) }

// CtxWith is a step's Ctx with ctx's deadline.
func (b *Backend) CtxWith(ctx context.Context) *connect.Ctx {
	b.init()
	return connect.NewCtx(ctx, b)
}

// Notices: the notifications Ringtrail took, in order.
func (b *Backend) Notices() []Sent {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.notices)
}

// Tasks: the tasks given, in order.
func (b *Backend) Tasks() []Task {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.tasks)
}

// Done marks a task done: the same key then gives a new one.
func (b *Backend) Done(id string) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	for i := range b.tasks {
		if b.tasks[i].ID == id {
			b.tasks[i].Done = true
		}
	}
}

// Values: what the connection keeps (Save), as LoadAll gives it.
func (b *Backend) Values() map[string]string {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.own()
}

// SetValue keeps a value as if a step had saved it before.
func (b *Backend) SetValue(key, value string) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	if value == "" {
		delete(b.values, key)
	} else {
		b.values[key] = value
	}
}

// Logs: what the steps logged.
func (b *Backend) Logs() []string {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	return slices.Clone(b.logs)
}

func (b *Backend) own() map[string]string {
	out := map[string]string{}
	for k, v := range b.values {
		if !strings.HasPrefix(k, "_") {
			out[k] = v
		}
	}
	return out
}

// --- connect.Backend ---

func (b *Backend) Connection() string { b.init(); return b.ID }
func (b *Backend) Setting(key string) string {
	b.init()
	if v := b.Settings[key]; v != "" && slices.Contains(b.Secrets, key) {
		return connect.SecretRef(key)
	}
	return b.Settings[key]
}
func (b *Backend) Address() string { return b.Addr }

func (b *Backend) Now() time.Time {
	if b.Clock != nil {
		return b.Clock()
	}
	return time.Now()
}

func (b *Backend) Log(msg string, args ...any) {
	b.init()
	line := strings.TrimSpace(msg + " " + strings.TrimSuffix(fmt.Sprintln(args...), "\n"))
	b.mu.Lock()
	b.logs = append(b.logs, line)
	b.mu.Unlock()
}

func (b *Backend) Schedule(name string, now time.Time) (time.Time, string) {
	sc, ok := b.Schedules[name]
	if !ok || sc.Next == nil {
		return time.Time{}, ""
	}
	return sc.Next(now), sc.When
}

func (b *Backend) AttachRecording(_ context.Context, id, rec string) error {
	b.Log("attach recording", "call", id, "recording", rec)
	return nil
}

func (b *Backend) Do(_ context.Context, o connect.Out) (*connect.Resp, error) {
	if b.Hosts == nil {
		return nil, connect.NoRetry("connecttest: nothing goes out (set Hosts)")
	}
	return b.Hosts(b.fill(o))
}

// fill puts the secrets in, as the connect service does: in the address escaped, in headers and
// the body as they are (or form-escaped where the program form-escaped the reference).
func (b *Backend) fill(o connect.Out) connect.Out {
	var inURL, inText []string
	for _, k := range b.Secrets {
		v := b.Settings[k]
		if v == "" {
			continue
		}
		ref, esc := connect.SecretRef(k), strings.ReplaceAll(url.QueryEscape(v), "+", "%20")
		inURL = append(inURL, ref, esc, url.QueryEscape(ref), esc, url.PathEscape(ref), esc)
		inText = append(inText, ref, v, url.QueryEscape(ref), url.QueryEscape(v))
	}
	if len(inURL) == 0 {
		return o
	}
	u, t := strings.NewReplacer(inURL...), strings.NewReplacer(inText...)
	o.URL = u.Replace(o.URL)
	if len(o.Header) > 0 {
		hd := make(http.Header, len(o.Header))
		for k, vs := range o.Header {
			for _, v := range vs {
				hd.Add(k, t.Replace(v))
			}
		}
		o.Header = hd
	}
	if len(o.Body) > 0 {
		o.Body = []byte(t.Replace(string(o.Body)))
	}
	return o
}

// Can: it offers block.
func (b *Backend) Can(block string) bool {
	if b.Blocks == nil {
		return slices.Contains(connect.HostBlocks, block)
	}
	return slices.Contains(b.Blocks, block)
}

// Call answers Ringtrail's routes for the connection as Ringtrail does.
func (b *Backend) Call(_ context.Context, method, sub, _ string, body []byte, _ int64) (int, []byte, error) {
	b.init()
	b.mu.Lock()
	defer b.mu.Unlock()
	path, query, _ := strings.Cut(sub, "?")
	q, _ := url.ParseQuery(query)
	now := b.Now()
	switch {
	case method == http.MethodGet && path == "/store":
		return answer(http.StatusOK, map[string]any{"values": b.own()})
	case method == http.MethodPut && strings.HasPrefix(path, "/store/"):
		return b.save(strings.TrimPrefix(path, "/store/"), body)
	case method == http.MethodGet && path == "/team":
		if r := b.needs("users.read"); r != nil {
			return r()
		}
		return answer(http.StatusOK, map[string]any{"people": b.Team})
	case method == http.MethodGet && path == "/lead":
		if r := b.needs("leads.read"); r != nil {
			return r()
		}
		id, phone := q.Get("id"), q.Get("phone")
		for i := range b.Leads {
			if l := &b.Leads[i]; id != "" && l.ID == id || id == "" && phone != "" && slices.Contains(l.Phones, phone) {
				return answer(http.StatusOK, map[string]any{"lead": l.LeadInfo})
			}
		}
		return answer(http.StatusOK, map[string]any{"lead": nil})
	case method == http.MethodPost && path == "/notify":
		if r := b.needs("notify.send"); r != nil {
			return r()
		}
		return b.notify(body, now)
	case method == http.MethodPost && path == "/task":
		if r := b.needs("tasks.create"); r != nil {
			return r()
		}
		return b.task(body, now)
	}
	return refuse(http.StatusNotImplemented, "the pretend Ringtrail doesn't answer "+method+" "+path+": try it on a server")
}

func answer(status int, v any) (int, []byte, error) {
	b, err := json.Marshal(v)
	return status, b, err
}

func refuse(status int, msg string) (int, []byte, error) {
	return answer(status, map[string]string{"error": msg})
}

func later(until time.Time, why string) (int, []byte, error) {
	return answer(http.StatusTooManyRequests, map[string]string{"paused_until": until.UTC().Format(time.RFC3339), "reason": why})
}

func (b *Backend) needs(scope string) func() (int, []byte, error) {
	if b.Scopes == nil || slices.Contains(b.Scopes, scope) {
		return nil
	}
	return func() (int, []byte, error) {
		return refuse(http.StatusForbidden, "this connector didn't ask for "+scope)
	}
}

func (b *Backend) save(key string, body []byte) (int, []byte, error) {
	if !connect.StoreKeyOK(key) {
		return refuse(http.StatusBadRequest, "a key: lower-case letters, digits and . _ -, up to 64")
	}
	var in struct {
		Value string `json:"value"`
	}
	if err := json.Unmarshal(body, &in); err != nil {
		return refuse(http.StatusBadRequest, "invalid JSON")
	}
	if len(in.Value) > connect.MaxStoreValue {
		return refuse(http.StatusUnprocessableEntity, "a value is at most 16 KB")
	}
	if _, there := b.values[key]; in.Value != "" && !there && len(b.own()) >= connect.MaxStoreKeys {
		return refuse(http.StatusUnprocessableEntity, "a connection keeps at most 50 values")
	}
	if in.Value == "" {
		delete(b.values, key)
	} else {
		b.values[key] = in.Value
	}
	return http.StatusNoContent, nil, nil
}

// quiet: 21:00 to 08:00 India time, and when it ends.
func quiet(now time.Time) (bool, time.Time) {
	t := now.In(IST)
	if h := t.Hour(); h >= 8 && h < 21 {
		return false, time.Time{}
	}
	end := time.Date(t.Year(), t.Month(), t.Day(), 8, 0, 0, 0, IST)
	if t.Hour() >= 21 {
		end = end.Add(24 * time.Hour)
	}
	return true, end
}

func dayStart(now time.Time) time.Time {
	t := now.In(IST)
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, IST)
}

// today: kind's acts since the day began, in all and by person.
func (b *Backend) today(kind string, now time.Time) (int, map[string]int) {
	since, per, n := dayStart(now), map[string]int{}, 0
	for _, a := range b.acts[kind] {
		if !a.at.Before(since) {
			n++
			per[a.who]++
		}
	}
	return n, per
}

func (b *Backend) person(id string) *connect.Person {
	for i := range b.Team {
		if b.Team[i].ID == id {
			return &b.Team[i]
		}
	}
	return nil
}

func (b *Backend) lead(id string) *connect.LeadInfo {
	for i := range b.Leads {
		if b.Leads[i].ID == id {
			return &b.Leads[i].LeadInfo
		}
	}
	return nil
}

func (b *Backend) notify(body []byte, now time.Time) (int, []byte, error) {
	var in connect.Notice
	if err := json.Unmarshal(body, &in); err != nil {
		return refuse(http.StatusBadRequest, "invalid JSON")
	}
	in.Title, in.Body = strings.TrimSpace(in.Title), strings.TrimSpace(in.Body)
	if in.Title == "" {
		return refuse(http.StatusBadRequest, "a notification needs a title")
	}
	if in.Key != "" && !connect.StoreKeyOK(in.Key) {
		return refuse(http.StatusBadRequest, "key: lower-case letters, digits and . _ -, up to 64")
	}
	keyName := "_notice." + in.Key
	if in.Key != "" {
		if at, err := time.Parse(time.RFC3339, b.values[keyName]); err == nil && now.Sub(at) < noticeKeyKeep {
			return answer(http.StatusOK, connect.NoticeResult{Sent: []string{}, Already: true})
		}
	}
	if q, until := quiet(now); q {
		return later(until, "no notifications between 21:00 and 08:00")
	}
	limit := b.Budgets["notify.send"]
	used, per := b.today("notify", now)
	if limit > 0 && used >= limit {
		return later(dayStart(now).Add(24*time.Hour), "today's "+strconv.Itoa(limit)+" notifications from this connection are used")
	}
	var asked []string
	add := func(id string) {
		if id = strings.TrimSpace(id); id != "" && !slices.Contains(asked, id) {
			asked = append(asked, id)
		}
	}
	if in.To.Everyone {
		for _, p := range b.Team {
			add(p.ID)
		}
	}
	for _, id := range in.To.People {
		add(id)
	}
	for _, team := range in.To.Teams {
		for _, p := range b.Team {
			if slices.ContainsFunc(p.Teams, func(t connect.TeamRef) bool { return t.ID == team }) {
				add(p.ID)
			}
		}
	}
	if in.To.OwnerOf != "" {
		l := b.lead(in.To.OwnerOf)
		if l == nil {
			return refuse(http.StatusUnprocessableEntity, "no such lead")
		}
		if l.OwnerID == "" && len(asked) == 0 {
			return refuse(http.StatusUnprocessableEntity, "the lead has no owner")
		}
		add(l.OwnerID)
	}
	if len(asked) == 0 {
		return refuse(http.StatusBadRequest, "to: people, teams, owner_of or everyone")
	}
	if len(asked) > connect.NotifyMax {
		return refuse(http.StatusUnprocessableEntity, "at most "+strconv.Itoa(connect.NotifyMax)+" people at once")
	}
	res := connect.NoticeResult{Sent: []string{}, Skipped: map[string]string{}}
	for _, id := range asked {
		p := b.person(id)
		switch {
		case p == nil:
			res.Skipped[id] = "not someone who can take work"
		case !p.CanNotify:
			res.Skipped[id] = "outside whom this connection may reach"
		case per[id] >= NotifyPerPerson:
			res.Skipped[id] = "has had today's " + strconv.Itoa(NotifyPerPerson) + " from this connection"
		case limit > 0 && used >= limit:
			res.Skipped[id] = "today's " + strconv.Itoa(limit) + " notifications from this connection are used"
		default:
			res.Sent = append(res.Sent, id)
			used++
		}
	}
	if len(res.Sent) > 0 {
		for _, id := range res.Sent {
			b.acts["notify"] = append(b.acts["notify"], act{id, now})
		}
		if in.Key != "" {
			b.values[keyName] = now.UTC().Format(time.RFC3339)
		}
		b.notices = append(b.notices, Sent{Notice: in, To: slices.Clone(res.Sent), At: now})
	}
	return answer(http.StatusOK, res)
}

func (b *Backend) task(body []byte, now time.Time) (int, []byte, error) {
	var in connect.TaskIn
	if err := json.Unmarshal(body, &in); err != nil {
		return refuse(http.StatusBadRequest, "invalid JSON")
	}
	in.Name, in.Details = strings.TrimSpace(in.Name), strings.TrimSpace(in.Details)
	if in.Name == "" {
		return refuse(http.StatusBadRequest, "a task needs a name")
	}
	if in.Key != "" && !connect.StoreKeyOK(in.Key) {
		return refuse(http.StatusBadRequest, "key: lower-case letters, digits and . _ -, up to 64")
	}
	who := strings.TrimSpace(in.To)
	if who == "" && in.OwnerOf != "" {
		l := b.lead(in.OwnerOf)
		if l == nil || l.OwnerID == "" {
			return refuse(http.StatusUnprocessableEntity, "no such lead, or it has no owner")
		}
		who = l.OwnerID
		if in.LeadID == "" {
			in.LeadID = l.ID
		}
	}
	if who == "" {
		return refuse(http.StatusBadRequest, "to: a person, or owner_of: a lead")
	}
	p := b.person(who)
	if p == nil {
		return refuse(http.StatusUnprocessableEntity, "not someone who can take work")
	}
	if !p.CanNotify {
		return refuse(http.StatusForbidden, "outside whom this connection may reach")
	}
	if in.LeadID != "" && b.lead(in.LeadID) == nil {
		return refuse(http.StatusUnprocessableEntity, "no such lead")
	}
	keyName := "_task." + in.Key
	if id := b.values[keyName]; in.Key != "" && id != "" {
		for _, t := range b.tasks {
			if t.ID == id && !t.Done {
				return answer(http.StatusOK, connect.TaskResult{ID: id, Existing: true})
			}
		}
	}
	if limit := b.Budgets["tasks.create"]; limit > 0 {
		if used, _ := b.today("task", now); used >= limit {
			return later(dayStart(now).Add(24*time.Hour), "today's "+strconv.Itoa(limit)+" tasks from this connection are used")
		}
	}
	in.To = who
	id := "t" + strconv.Itoa(len(b.tasks)+1)
	b.tasks = append(b.tasks, Task{TaskIn: in, ID: id, At: now})
	b.acts["task"] = append(b.acts["task"], act{who, now})
	if in.Key != "" {
		b.values[keyName] = id
	}
	return answer(http.StatusOK, connect.TaskResult{ID: id})
}
