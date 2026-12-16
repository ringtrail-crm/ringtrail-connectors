package main

import (
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connecttest"
)

// 12 December 2026 is a Saturday.
func ist(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, appIST) }

func TestHighFive(t *testing.T) {
	now := ist(11, 12, 0)
	b := &connecttest.Backend{Clock: func() time.Time { return now }, Team: []connect.Person{
		{ID: "u1", Name: "Asha Rao", CanNotify: true}, {ID: "u2", Name: "Ravi", CanNotify: true},
		{ID: "u3", Name: "Meena"}, {ID: "u4", Name: "Kiran", CanNotify: true}, {ID: "u5", Name: "Zoya", CanNotify: true}}}
	var n int64
	call := func(id, who, dir, status string, started time.Time) *connect.OutEvent {
		n++
		return &connect.OutEvent{ID: n, Connection: "c_test", Type: "call.created", At: started.Add(time.Minute), Call: map[string]any{
			"id": id, "user_id": who, "direction": dir, "status": status, "started_at": started.UTC().Format(time.RFC3339)}}
	}
	calls := func(at time.Time, evs ...*connect.OutEvent) {
		t.Helper()
		now = at
		for _, e := range evs {
			if err := (highFive{}).Event(b.Ctx(), e); err != nil {
				t.Fatalf("event %d: %v", e.ID, err)
			}
		}
	}
	tick := func(at time.Time) {
		t.Helper()
		now = at
		if err := (highFive{}).Tick(b.Ctx()); err != nil {
			t.Fatal(err)
		}
	}
	told := func(from int) map[string]string {
		out := map[string]string{}
		for _, nt := range b.Notices()[from:] {
			out[nt.To[0]] = nt.Title + " " + nt.Body
		}
		return out
	}

	// Friday: Asha dials 2 (one counted twice is one), Ravi answers 1 and dials 3, misses 1 (not
	// his); a call nobody's, one of Thursday's filed late, and Meena's (outside the audience).
	day1 := ist(11, 10, 0)
	calls(ist(11, 12, 0),
		call("C1", "u1", "Outbound", "Not Held", day1), call("C2", "u1", "Outbound", "Held", day1), call("C1", "u1", "Outbound", "Not Held", day1),
		call("C3", "u2", "Inbound", "Held", day1), call("C4", "u2", "Inbound", "Not Held", day1),
		call("C5", "u2", "Outbound", "Held", day1), call("C6", "u2", "Outbound", "Held", day1), call("C7", "u2", "Outbound", "Held", day1),
		call("C8", "", "Outbound", "Held", day1), call("C9", "u1", "Outbound", "Held", ist(10, 23, 0)), call("C10", "u3", "Outbound", "Held", day1))
	tick(ist(11, 18, 25))
	if len(b.Notices()) != 0 {
		t.Fatalf("before 18:30: %+v", b.Notices())
	}
	tick(ist(11, 18, 30))
	got := told(0)
	if len(got) != 2 || got["u1"] != "High five, Asha! You made 2 calls today. Every one of them counts. Rest well!" ||
		got["u2"] != "High five, Ravi! You made 4 calls today. Every one of them counts. Rest well!" || b.Values()["told"] != "2026-12-11" {
		t.Fatalf("Friday: %v", got)
	}
	if b.Notices()[0].Key != "high5-2026-12-11-u1" {
		t.Errorf("key: %+v", b.Notices()[0])
	}
	tick(ist(11, 18, 35))
	if len(b.Notices()) != 2 {
		t.Fatalf("told twice: %+v", b.Notices())
	}

	// Saturday: four callers, so the top 3 mean something. Asha beats her best and leads; Kiran and
	// Zoya share second; Ravi made fewer than yesterday, and hears just that his call counts.
	day2 := ist(12, 11, 0)
	var evs []*connect.OutEvent
	for i := range 5 {
		evs = append(evs, call("D1"+strconv.Itoa(i), "u1", "Outbound", "Held", day2))
	}
	evs = append(evs, call("D20", "u2", "Outbound", "Held", day2), call("D40", "u4", "Outbound", "Held", day2),
		call("D41", "u4", "Outbound", "Held", day2), call("D50", "u5", "Outbound", "Held", day2), call("D51", "u5", "Outbound", "Held", day2))
	calls(day2, evs...)
	tick(ist(12, 18, 40))
	got = told(2)
	for who, want := range map[string]string{
		"u1": "High five, Asha! You made 5 calls today. A new personal best! The most on the team today! Rest well!",
		"u2": "High five, Ravi! You made 1 call today. Every one of them counts. Rest well!",
		"u4": "High five, Kiran! You made 2 calls today. Top 3 on the team today. Rest well!", // a first day: no best yet
		"u5": "High five, Zoya! You made 2 calls today. Top 3 on the team today. Rest well!",
	} {
		if got[who] != want {
			t.Errorf("Saturday, %s: %q", who, got[who])
		}
	}

	// Sunday: Ravi makes 3, more than yesterday though not his best; Kiran left the audience.
	b.Team[3].CanNotify = false
	day3 := ist(13, 11, 0)
	calls(day3, call("E1", "u2", "Outbound", "Held", day3), call("E2", "u2", "Outbound", "Held", day3), call("E3", "u2", "Outbound", "Held", day3),
		call("E4", "u4", "Outbound", "Held", day3))
	before := len(b.Notices())
	tick(ist(13, 19, 0))
	if got = told(before); len(got) != 1 || got["u2"] != "High five, Ravi! You made 3 calls today. That's 2 more than yesterday. Rest well!" ||
		b.Values()["told"] != "2026-12-13" {
		t.Fatalf("Sunday: %v %v", got, b.Values()["told"])
	}
	// Only today's and yesterday's counts are kept; the days before are in everyone's best.
	vals := b.Values()
	if _, ok := vals["day.2026-12-11"]; ok || vals["day.2026-12-12"] == "" || vals["day.2026-12-13"] == "" ||
		!strings.Contains(vals["best"], `"through":"2026-12-12"`) || !strings.Contains(vals["best"], `"u1":5`) {
		t.Errorf("kept: %v", vals)
	}

	// Monday: notifications not possible (today's used up): nothing, and not tried again.
	b.Budgets = map[string]int{"notify.send": 1}
	calls(ist(14, 11, 0), call("F1", "u1", "Outbound", "Held", ist(14, 11, 0)), call("F2", "u2", "Outbound", "Held", ist(14, 11, 0)))
	before = len(b.Notices())
	tick(ist(14, 18, 30))
	tick(ist(14, 18, 35))
	if len(b.Notices()) != before+1 || b.Values()["told"] != "2026-12-14" {
		t.Errorf("today's used up: %+v %v", b.Notices()[before:], b.Values()["told"])
	}

	// Never anything but good news.
	for _, nt := range b.Notices() {
		for _, w := range []string{"behind", "fewer", "less", "only", "worse", "last"} {
			if strings.Contains(strings.ToLower(nt.Body), w) {
				t.Errorf("%q says %q", nt.Body, w)
			}
		}
	}
}

func TestPanel(t *testing.T) {
	now := ist(12, 12, 0)
	b := &connecttest.Backend{Clock: func() time.Time { return now }}
	v := highFive{}.Render(b.Ctx())
	if len(v.Pieces) != 2 || v.Pieces[0].Stats[0].Value != "0" || v.Pieces[0].Stats[2].Value != "At 18:30" || !strings.HasPrefix(v.Pieces[1].Text, "No calls yet") {
		t.Fatalf("no calls yet: %+v", v)
	}
	// Calls from six people today (one no longer on the team), and yesterday's 4.
	for i, who := range []string{"u1", "u1", "u1", "u2", "u2", "u3", "u4", "u5", "gone"} {
		e := &connect.OutEvent{ID: int64(i + 1), Type: "call.created", At: now,
			Call: map[string]any{"id": "C" + strconv.Itoa(i), "user_id": who, "direction": "Outbound"}}
		if err := (highFive{}).Event(b.Ctx(), e); err != nil {
			t.Fatal(err)
		}
	}
	b.SetValue("day.2026-12-11", `{"n":{"u1":4}}`)
	b.Team = append(b.Team, connect.Person{ID: "u3", Name: "Meena"}, connect.Person{ID: "u4", Name: "Kiran"}, connect.Person{ID: "u5", Name: "Zoya"})
	v = highFive{}.Render(b.Ctx())
	if err := v.Validate(""); err != nil {
		t.Fatal(err)
	}
	l := v.Pieces[1].List
	if v.Pieces[0].Stats[0].Value != "9" || v.Pieces[0].Stats[0].Hint != "4 yesterday" || v.Pieces[0].Stats[1].Value != "6" ||
		l == nil || l.Title != "Today so far: the top 5 of 6" || len(l.Items) != 5 || l.Items[0].Text != "Asha Rao" || l.Items[0].Value != "3 calls" ||
		l.Items[1].Text != "Ravi Kumar" {
		t.Fatalf("today: %+v %+v", v.Pieces[0], l)
	}
	// Told: it says so.
	b.SetValue("told", "2026-12-12")
	if v = (highFive{}).Render(b.Ctx()); v.Pieces[0].Stats[2].Value != "Sent" {
		t.Errorf("told: %+v", v.Pieces[0])
	}
}

func TestRanks(t *testing.T) {
	r := highFiveRanks(map[string]int{"a": 5, "b": 2, "c": 2, "d": 1})
	if r["a"] != 1 || r["b"] != 2 || r["c"] != 2 || r["d"] != 4 {
		t.Errorf("ranks: %v", r)
	}
	if r := highFiveRanks(map[string]int{"a": 5, "b": 2, "c": 1}); len(r) != 0 {
		t.Errorf("three callers are all top 3: no places, %v", r)
	}
	best := highFiveBest{N: map[string]int{}}
	for i := range 2000 {
		best.N["user-"+strconv.Itoa(i)] = i
	}
	if b := highFiveBestText(best); len(b) > connect.MaxStoreValue || !strings.Contains(b, `"user-1999":1999`) || strings.Contains(b, `"user-0":0`) {
		t.Errorf("a very big team's bests: %d bytes", len(b))
	}
}

func TestCheck(t *testing.T) {
	if ok, msg := (highFive{}).Check((&connecttest.Backend{}).Ctx()); !ok || !strings.Contains(msg, "at 18:30") || !strings.Contains(msg, "5 more than yesterday") {
		t.Errorf("Test connection: %q", msg)
	}
}
