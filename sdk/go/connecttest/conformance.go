package connecttest

import (
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// The world Conformance runs in, which each backend under test must hold:
//
//   - the connection asks for users.read, leads.read, notify.send and tasks.create, with a day's
//     budget of 100 notifications and 2 tasks, and its audience is the team T1 ("Salt Lake");
//   - the team: u1 Asha (T1 "Salt Lake"), u2 Ravi (T2 "Rajarhat"), u9 Admin (an admin, no team);
//   - the leads: L1 Priya Sen (owner u1), L2 Raj Das (owner u2);
//   - one schedule, "morning", at 09:30 Monday to Saturday India time;
//   - nothing kept, sent or given yet; the clock the suite moves.
var (
	// ConformanceStart is when the suite begins: a Thursday afternoon in India.
	ConformanceStart = time.Date(2026, 12, 10, 14, 30, 0, 0, IST)
	conformanceWhen  = "09:30, Monday to Saturday"
)

// ConformanceWorld is that world as connecttest holds it, on clock.
func ConformanceWorld(clock func() time.Time) *Backend {
	return &Backend{
		Clock:  clock,
		Scopes: []string{"users.read", "leads.read", "notify.send", "tasks.create"},
		Team: []connect.Person{
			{ID: "u1", Name: "Asha", CanNotify: true, Teams: []connect.TeamRef{{ID: "T1", Name: "Salt Lake"}}},
			{ID: "u2", Name: "Ravi", Teams: []connect.TeamRef{{ID: "T2", Name: "Rajarhat"}}},
			{ID: "u9", Name: "Admin", Admin: true, Teams: []connect.TeamRef{}},
		},
		Leads: []Lead{
			{LeadInfo: connect.LeadInfo{ID: "L1", Name: "Priya Sen", Status: "New", Source: "Web Site", OwnerID: "u1", OwnerName: "Asha"}},
			{LeadInfo: connect.LeadInfo{ID: "L2", Name: "Raj Das", Status: "New", OwnerID: "u2", OwnerName: "Ravi"}},
		},
		Budgets:   map[string]int{"notify.send": 100, "tasks.create": 2},
		Schedules: map[string]Schedule{"morning": {Next: morningAfter, When: conformanceWhen}},
	}
}

// morningAfter: 09:30 India time, Monday to Saturday, the first after t.
func morningAfter(t time.Time) time.Time {
	d := t.In(IST)
	at := time.Date(d.Year(), d.Month(), d.Day(), 9, 30, 0, 0, IST)
	for !at.After(t) || at.Weekday() == time.Sunday {
		at = at.AddDate(0, 0, 1)
	}
	return at
}

// Conformance runs the same calls (the team, values, a notification and its key again, everyone,
// "not now", refusals, tasks, a schedule) against the backend mk builds, holding the world above on
// clock, and fails where it answers otherwise than Ringtrail does. Ringtrail runs it against this
// package, the tool's pretend Ringtrail and its own service.
func Conformance(t *testing.T, mk func(t *testing.T, clock func() time.Time) connect.Backend) {
	t.Helper()
	now := ConformanceStart
	c := connect.NewCtx(t.Context(), mk(t, func() time.Time { return now }))
	ok := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Fatalf("%s: %v", what, err)
		}
	}

	// The team, and whom the connection may tell.
	team, err := c.Team()
	ok("team", err)
	byID := map[string]connect.Person{}
	for _, p := range team {
		byID[p.ID] = p
	}
	if len(team) != 3 || !byID["u1"].CanNotify || byID["u2"].CanNotify || byID["u9"].CanNotify || !byID["u9"].Admin ||
		!slices.Equal(byID["u1"].Teams, []connect.TeamRef{{ID: "T1", Name: "Salt Lake"}}) || byID["u9"].Teams == nil {
		t.Errorf("team: %+v", team)
	}
	l, err := c.Lead("L1")
	ok("lead", err)
	if l == nil || l.Name != "Priya Sen" || l.OwnerID != "u1" {
		t.Errorf("lead L1: %+v", l)
	}
	if l, err := c.Lead("L404"); err != nil || l != nil {
		t.Errorf("no such lead: %+v %v", l, err)
	}

	// Values.
	ok("save", c.Save("seen", "1"))
	if all, err := c.LoadAll(); err != nil || len(all) != 1 || all["seen"] != "1" {
		t.Errorf("load: %v %v", all, err)
	}
	ok("remove", c.Save("seen", ""))

	// A notification: the audience only; its key again tells nobody; Ringtrail's own values stay
	// its own.
	r, err := c.Notify(connect.Notice{To: connect.To{People: []string{"u1", "u2"}}, Title: "Hello", Body: "A line.", Key: "hello"})
	ok("notify", err)
	if !slices.Equal(r.Sent, []string{"u1"}) || !strings.Contains(r.Skipped["u2"], "outside") || r.Already {
		t.Errorf("notify: %+v", r)
	}
	r, err = c.Notify(connect.Notice{To: connect.To{People: []string{"u1"}}, Title: "Hello", Key: "hello"})
	ok("notify again", err)
	if len(r.Sent) != 0 || !r.Already {
		t.Errorf("the same key again: %+v", r)
	}
	if r, err := c.Notify(connect.Notice{To: connect.To{OwnerOf: "L2"}, Title: "x"}); err != nil || len(r.Sent) != 0 || !strings.Contains(r.Skipped["u2"], "outside") {
		t.Errorf("a lead's owner outside the audience: %+v %v", r, err)
	}
	if all, err := c.LoadAll(); err != nil || len(all) != 0 {
		t.Errorf("values after keyed notifications: %v %v", all, err)
	}
	if _, err := c.Notify(connect.Notice{To: connect.To{People: []string{"u1"}}}); !errors.Is(err, connect.ErrRefused) {
		t.Errorf("no title: %v", err)
	}
	if _, err := c.Notify(connect.Notice{Title: "To nobody"}); !errors.Is(err, connect.ErrRefused) {
		t.Errorf("nobody: %v", err)
	}
	if n, err := c.NotifyAll(connect.Notice{Title: "Everyone", Key: "all"}); err != nil || n != 1 {
		t.Errorf("everyone: %d %v", n, err)
	}
	if n, err := c.NotifyAll(connect.Notice{Title: "Everyone", Key: "all"}); err != nil || n != 0 {
		t.Errorf("everyone again: %d %v", n, err)
	}

	// Tasks: the audience only; the same key while open gives it back; then the day's budget.
	if _, err := c.AddTask(connect.TaskIn{To: "u2", Name: "Sign in"}); !errors.Is(err, connect.ErrRefused) {
		t.Errorf("a task outside the audience: %v", err)
	}
	if _, err := c.AddTask(connect.TaskIn{To: "u404", Name: "Sign in"}); !errors.Is(err, connect.ErrRefused) {
		t.Errorf("a task for no one: %v", err)
	}
	first, err := c.AddTask(connect.TaskIn{To: "u1", Name: "Sign in", Key: "signin"})
	ok("task", err)
	if first.ID == "" || first.Existing {
		t.Errorf("task: %+v", first)
	}
	again, err := c.AddTask(connect.TaskIn{To: "u1", Name: "Sign in", Key: "signin"})
	ok("task again", err)
	if again.ID != first.ID || !again.Existing {
		t.Errorf("the same key, still open: %+v", again)
	}
	if _, err := c.AddTask(connect.TaskIn{OwnerOf: "L1", Name: "Call Priya"}); err != nil {
		t.Errorf("a lead's owner's task: %v", err)
	}
	if _, err := c.AddTask(connect.TaskIn{To: "u1", Name: "A third"}); !connect.IsLater(err) {
		t.Errorf("past the day's 2 tasks: %v", err)
	}

	// A schedule.
	if next := c.NextRunAfter("morning", ConformanceStart); !next.Equal(time.Date(2026, 12, 11, 9, 30, 0, 0, IST)) {
		t.Errorf("the next morning after Thursday afternoon: %s", next)
	}
	if next := c.NextRunAfter("morning", time.Date(2026, 12, 12, 10, 0, 0, 0, IST)); !next.Equal(time.Date(2026, 12, 14, 9, 30, 0, 0, IST)) {
		t.Errorf("after Saturday's: Monday's, got %s", next)
	}
	if w := c.When("morning"); w != conformanceWhen {
		t.Errorf("in words: %q", w)
	}
	if next := c.NextRun("evening"); !next.IsZero() || c.When("evening") != "" {
		t.Errorf("no such schedule: %s", next)
	}

	// Not now: at night, until 08:00.
	now = time.Date(2026, 12, 10, 22, 30, 0, 0, IST)
	_, err = c.Notify(connect.Notice{To: connect.To{People: []string{"u1"}}, Title: "Late"})
	var later *connect.LaterError
	if !connect.IsLater(err) || !errors.As(err, &later) || !later.Until.Equal(time.Date(2026, 12, 11, 8, 0, 0, 0, IST)) {
		t.Errorf("at night: %v", err)
	}
	if !c.Can(connect.BlockCall) || c.Can("no-such-block") {
		t.Error("the blocks it offers")
	}
}
