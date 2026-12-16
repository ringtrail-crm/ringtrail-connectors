package main

import (
	"slices"
	"strings"
	"testing"
	"time"
	"unicode/utf8"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connecttest"
)

// 12 December 2026 is a Saturday.
func ist(day, h, m int) time.Time { return time.Date(2026, 12, day, h, m, 0, 0, appIST) }

var people = []connect.Person{{ID: "p1", Name: "Asha", CanNotify: true}, {ID: "p2", Name: "Ravi", CanNotify: true},
	{ID: "p3", Name: "Meena", CanNotify: true}, {ID: "p4", Name: "Kiran", CanNotify: true}, {ID: "p5", Name: "Boss"}}

// day ticks every 5 minutes from 08:00 to 21:00 and says when compliments went.
func day(t *testing.T, b *connecttest.Backend, now *time.Time, d int) []time.Time {
	t.Helper()
	var at []time.Time
	for m := 8 * 60; m < 21*60; m += 5 {
		before := len(b.Notices())
		*now = ist(d, m/60, m%60)
		if err := (secretCompliments{}).Tick(b.Ctx()); err != nil {
			t.Fatal(err)
		}
		if len(b.Notices()) > before {
			at = append(at, *now)
		}
	}
	return at
}

func TestCompliments(t *testing.T) {
	var now time.Time
	b := &connecttest.Backend{Clock: func() time.Time { return now }, Team: slices.Clone(people)}
	who := map[string]bool{}
	for _, d := range []int{12, 13, 14, 15, 16} { // Saturday to Wednesday: Sunday off
		at := day(t, b, &now, d)
		want := 1
		if d == 13 {
			want = 0
		}
		if len(at) != want {
			t.Fatalf("%d December: %d compliments", d, len(at))
		}
		if want == 0 {
			continue
		}
		nt := b.Notices()[len(b.Notices())-1]
		if h := at[0].Hour()*60 + at[0].Minute(); h < 11*60 || h > 17*60 || len(nt.To) != 1 || nt.Title != complimentTitle ||
			nt.Key != "compliment-"+appDay(at[0])+"-0" || !slices.Contains(compliments, nt.Body) {
			t.Errorf("%d December: %s %+v", d, at[0].Format("15:04"), nt)
		}
		who[nt.To[0]] = true
	}
	if len(who) != 4 || who["p5"] {
		t.Errorf("everyone in the audience gets their turn before anyone has two: %v", who)
	}

	// Five a day, but only four people may have one: one each, never two to one person.
	b.Settings = map[string]string{"per_day": "5"}
	before := len(b.Notices())
	day(t, b, &now, 17)
	got := map[string]int{}
	for _, nt := range b.Notices()[before:] {
		got[nt.To[0]]++
	}
	if len(b.Notices())-before != 4 || len(got) != 4 {
		t.Errorf("five a day for four people: %v", got)
	}
}

// Someone who has had today's notifications from it is passed over for someone else.
func TestPassedOver(t *testing.T) {
	var now time.Time
	b := &connecttest.Backend{Clock: func() time.Time { return now }, Team: slices.Clone(people[:2])}
	for i := range connecttest.NotifyPerPerson {
		now = ist(12, 8, i)
		if _, err := b.Ctx().Notify(connect.Notice{To: connect.To{People: []string{"p1", "p2"}}, Title: "x"}); err != nil {
			t.Fatal(err)
		}
	}
	before := len(b.Notices())
	// Both have had today's: nobody gets one (and it doesn't keep trying); the next workday one does.
	day(t, b, &now, 12)
	if len(b.Notices()) != before {
		t.Errorf("everyone's had today's: %+v", b.Notices()[before:])
	}
	if at := day(t, b, &now, 14); len(at) != 1 {
		t.Errorf("the next workday: %v", at)
	}
}

func TestCheck(t *testing.T) {
	b := &connecttest.Backend{Settings: map[string]string{"per_day": "2"}}
	if ok, msg := (secretCompliments{}).Check(b.Ctx()); !ok || !strings.Contains(msg, "2 secret compliments a day, each to someone different") {
		t.Errorf("Test connection: %q", msg)
	}
}

func TestLines(t *testing.T) {
	seen := map[string]bool{}
	for _, l := range compliments {
		if utf8.RuneCountInString(l) > 160 || seen[l] {
			t.Errorf("%q: too long, or twice", l)
		}
		seen[l] = true
	}
}
