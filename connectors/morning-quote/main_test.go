package main

import (
	"strconv"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connecttest"
)

// 12 December 2026 is a Saturday.
func ist(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, appIST) }

// workdayMorning is the default schedule: 09:30, Monday to Saturday.
func workdayMorning(after time.Time) time.Time {
	t := appAt(after, 9*60+30)
	for !t.After(after) || t.Weekday() == time.Sunday {
		t = appAt(t.AddDate(0, 0, 1), 9*60+30)
	}
	return t
}

// app: a pretend Ringtrail at *now, with the default schedule.
func app(now *time.Time) *connecttest.Backend {
	return &connecttest.Backend{Clock: func() time.Time { return *now },
		Schedules: map[string]connecttest.Schedule{quoteSchedule: {Next: workdayMorning, When: "09:30, Monday to Saturday"}}}
}

func TestScheduled(t *testing.T) {
	now := ist(12, 9, 30)
	b := app(&now)
	run := func(at time.Time) {
		t.Helper()
		now = at
		if err := (morningQuote{}).Scheduled(b.Ctx(), quoteSchedule); err != nil {
			t.Fatal(err)
		}
	}
	run(ist(12, 9, 30))
	n := b.Notices()
	if len(n) != 1 || strings.Join(n[0].To, ",") != "u1,u2" || n[0].Body != quoteOf(now) || n[0].Key != "quote-2026-12-12.0" ||
		n[0].Title != "Good morning! A thought for today" || b.Values()["sent"] != "2026-12-12" {
		t.Fatalf("at 09:30: %+v %v", n, b.Values())
	}
	run(ist(12, 11, 0))
	if len(b.Notices()) != 1 {
		t.Fatalf("one a day: %+v", b.Notices())
	}
	run(ist(14, 9, 30))
	if n = b.Notices(); len(n) != 2 || n[1].Body == n[0].Body || n[1].Key != "quote-2026-12-14.0" {
		t.Fatalf("the next day: %+v", n)
	}
	// Not now (night): done for the day, not sent late.
	run(ist(15, 21, 30))
	if len(b.Notices()) != 2 || b.Values()["sent"] != "2026-12-15" {
		t.Fatalf("not today: %+v %v", b.Notices(), b.Values())
	}

	// A big team: 200 at a time (the most one notification may go to), each batch its own key.
	b = app(&now)
	for i := range 250 {
		b.Team = append(b.Team, connect.Person{ID: "p" + strconv.Itoa(1000+i), CanNotify: true})
	}
	run(ist(12, 9, 30))
	if n = b.Notices(); len(n) != 2 || len(n[0].To) != 200 || len(n[1].To) != 50 || n[1].Key != "quote-2026-12-12.1" {
		t.Errorf("250 people: %d notices", len(n))
	}
}

func TestCheck(t *testing.T) {
	now := ist(12, 7, 0)
	ok, msg := morningQuote{}.Check(app(&now).Ctx())
	if !ok || msg != "Ready: a quote at 09:30, Monday to Saturday. Today's: "+quoteOf(now) {
		t.Errorf("Test connection: %v %q", ok, msg)
	}
}

func TestPanel(t *testing.T) {
	now := ist(12, 8, 0)
	b := app(&now)
	stat := func(v connect.View) string { return v.Pieces[0].Stats[0].Value + " | " + v.Pieces[0].Stats[0].Hint }
	v := morningQuote{}.Render(b.Ctx())
	if stat(v) != "At 09:30 | India time" || v.Pieces[0].Stats[1].Value != "2 people" || v.Pieces[1].Text != quoteOf(now) ||
		len(v.Pieces) != 3 || v.Pieces[2].Button == nil || v.Pieces[2].Button.Action != "send" {
		t.Fatalf("before its time: %+v", v)
	}
	if err := v.Validate(""); err != nil {
		t.Fatal(err)
	}
	// Sent by hand: everyone it reaches, with the schedule's key; then the 09:30 one doesn't go.
	if r := (morningQuote{}).Act(b.Ctx(), "send", nil); !r.OK || r.Message != "Sent to 2 people." {
		t.Fatalf("send: %+v", r)
	}
	if r := (morningQuote{}).Act(b.Ctx(), "send", nil); !r.OK || r.Message != "Today's quote went already." {
		t.Fatalf("again: %+v", r)
	}
	now = ist(12, 9, 30)
	if err := (morningQuote{}).Scheduled(b.Ctx(), quoteSchedule); err != nil || len(b.Notices()) != 1 || b.Notices()[0].Key != "quote-2026-12-12.0" {
		t.Fatalf("after by hand: %v %+v", err, b.Notices())
	}
	if v = (morningQuote{}).Render(b.Ctx()); stat(v) != "Sent | " || len(v.Pieces) != 2 {
		t.Fatalf("sent: %+v", v)
	}
	// Sunday (not one of its days): it says so, and still sends at a press; not at night.
	now = ist(13, 10, 0)
	if v = (morningQuote{}).Render(b.Ctx()); stat(v) != "Not today | next: Mon 14 Dec, 09:30" || len(v.Pieces) != 3 {
		t.Fatalf("Sunday: %+v", v)
	}
	now = ist(13, 22, 0)
	if r := (morningQuote{}).Act(b.Ctx(), "send", nil); r.OK || !strings.HasPrefix(r.Message, "Not now: ") {
		t.Fatalf("at night: %+v", r)
	}
	// After its time, not sent (it failed): the next one.
	now = ist(14, 10, 0)
	if v = (morningQuote{}).Render(b.Ctx()); stat(v) != "Not sent | next: Tue 15 Dec, 09:30" {
		t.Fatalf("missed: %+v", v)
	}
	// Nobody it may reach: no button, and a press says nobody got it.
	b = app(&now)
	b.Team = []connect.Person{{ID: "u1", Name: "Asha"}}
	if v = (morningQuote{}).Render(b.Ctx()); len(v.Pieces) != 2 || v.Pieces[0].Stats[1].Value != "0 people" {
		t.Fatalf("nobody: %+v", v)
	}
	if r := (morningQuote{}).Act(b.Ctx(), "send", nil); r.OK || !strings.HasPrefix(r.Message, "Nobody got it") {
		t.Fatalf("nobody: %+v", r)
	}
	if r := (morningQuote{}).Act(b.Ctx(), "other", nil); r.OK {
		t.Fatalf("an action it hasn't: %+v", r)
	}
}

// Every quote fits a notification, none twice, and a run of days goes through them all.
func TestQuotes(t *testing.T) {
	if len(quotes) < 30 {
		t.Errorf("%d quotes", len(quotes))
	}
	seen := map[string]bool{}
	for i := range quotes {
		line := quoteOf(ist(1, 10, 0).AddDate(0, 0, i))
		if seen[line] || utf8.RuneCountInString(line) > 160 || line == "" {
			t.Errorf("%q: twice, or too long for a notification", line)
		}
		seen[line] = true
	}
}
