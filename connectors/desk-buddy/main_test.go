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

func TestReminders(t *testing.T) {
	now := ist(12, 9, 55)
	b := &connecttest.Backend{Clock: func() time.Time { return now }}
	for _, at := range []time.Time{ist(12, 9, 55), ist(12, 10, 2), ist(12, 10, 7), ist(12, 12, 0), ist(12, 14, 40), ist(12, 18, 10),
		ist(12, 19, 0), ist(13, 10, 0)} {
		now = at
		if err := (deskBuddy{}).Tick(b.Ctx()); err != nil {
			t.Fatal(err)
		}
	}
	// 10:00 and 12:00, 14:00 missed by 40 minutes (skipped), 18:00; not on Sunday.
	n := b.Notices()
	if len(n) != 3 || n[0].Key != "buddy-202612121000.0" || n[1].Key != "buddy-202612121200.0" ||
		n[2].Key != "buddy-202612121800.0" || len(n[0].To) != 2 {
		t.Fatalf("reminders: %+v", n)
	}
	water := func(body string) bool {
		return slices.ContainsFunc(buddyWater, func(l buddyLine) bool { return l.body == body })
	}
	if !water(n[0].Body) || water(n[1].Body) || !water(n[2].Body) {
		t.Errorf("water and stretching take turns: %+v", n)
	}
}

// As tasks: everyone in the audience, due now, one open at a time (its key).
func TestAsTasks(t *testing.T) {
	now := ist(14, 11, 0)
	b := &connecttest.Backend{Clock: func() time.Time { return now },
		Team:     []connect.Person{{ID: "U1", Name: "Asha", CanNotify: true}, {ID: "u2", Name: "Ravi"}, {ID: "u3", Name: "Meena", CanNotify: true}},
		Settings: map[string]string{"as": "A task due now", "every": "Every hour", "from": "09:00", "until": "11:00"}}
	if err := (deskBuddy{}).Tick(b.Ctx()); err != nil {
		t.Fatal(err)
	}
	tasks := b.Tasks()
	if len(b.Notices()) != 0 || len(tasks) != 2 || tasks[0].To != "U1" || tasks[0].Key != "buddy.u1" || tasks[1].To != "u3" ||
		!tasks[0].Due.Equal(now.Add(time.Minute)) || tasks[0].Name == "" || b.Values()["last"] != "202612141100" {
		t.Fatalf("tasks: %+v %+v", tasks, b.Notices())
	}
	now = ist(14, 11, 20)
	if err := (deskBuddy{}).Tick(b.Ctx()); err != nil || len(b.Tasks()) != 2 {
		t.Errorf("after its last hour: %v %+v", err, b.Tasks())
	}
}

func TestSlot(t *testing.T) {
	for _, c := range []struct {
		at                 time.Time
		from, until, every int
		want               string
		n                  int
	}{
		{ist(12, 10, 0), 600, 1080, 120, "10:00", 0},
		{ist(12, 12, 29), 600, 1080, 120, "12:00", 1},
		{ist(12, 12, 30), 600, 1080, 120, "", 0},
		{ist(12, 18, 29), 600, 1080, 60, "18:00", 8},
		{ist(12, 18, 31), 600, 1080, 60, "", 0},
		{ist(12, 9, 59), 600, 1080, 60, "", 0},
		{ist(12, 12, 0), 1080, 600, 60, "", 0},
	} {
		slot, n, ok := buddySlot(c.at, c.from, c.until, c.every)
		if got := map[bool]string{true: slot.Format("15:04")}[ok]; got != c.want || ok && n != c.n {
			t.Errorf("%s: %q %d, want %q %d", c.at.Format("15:04"), got, n, c.want, c.n)
		}
	}
}

func TestCheck(t *testing.T) {
	b := &connecttest.Backend{}
	if ok, msg := (deskBuddy{}).Check(b.Ctx()); !ok || !strings.Contains(msg, "10:00, 12:00, 14:00, 16:00, 18:00, Monday to Saturday, as notifications") {
		t.Errorf("Test connection: %q", msg)
	}
	b = &connecttest.Backend{Settings: map[string]string{"from": "18:00", "until": "10:00"}}
	if ok, msg := (deskBuddy{}).Check(b.Ctx()); ok || !strings.Contains(msg, "before") {
		t.Errorf("Test connection, hours the wrong way round: %v %q", ok, msg)
	}
}

func TestLines(t *testing.T) {
	for _, l := range append(append([]buddyLine{}, buddyWater...), buddyStretch...) {
		if utf8.RuneCountInString(l.body) > 160 || utf8.RuneCountInString(l.title) > 90 || l.task == "" {
			t.Errorf("%+v", l)
		}
	}
}
