package main

import (
	"strings"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// Desk buddy, by Chai Break Labs (connector.yml beside it; apps.go): a drink-water or stretch
// reminder every 2 hours from 10:00 to 18:00 (India time), Monday to Saturday, to the people the
// admin chose: a notification, or (More options › As) a task due now. Water and stretching take
// turns through the day. A reminder more than half an hour late (Ringtrail was down) is skipped;
// the platform sends nothing at night whatever the settings say.
//
// As a task, each person has one at a time: while their last reminder is still open, they get that
// one back, not another (its key), so an unticked list never piles up.
type deskBuddy struct{}

func main() { connect.Serve(deskBuddy{}) }

const (
	buddyLate   = 30 * time.Minute
	buddyAsTask = "A task due now"
)

// buddyEvery: the "How often" setting's options.
var buddyEvery = map[string]int{"Every hour": 60, "Every 2 hours": 120, "Every 3 hours": 180}

// buddyLine is one reminder: a notification's title and line, and a task's name.
type buddyLine struct{ title, body, task string }

var (
	buddyWater = []buddyLine{
		{"Water break", "Time for a glass of water. Your voice works hard all day: keep it happy.", "Drink a glass of water"},
		{"Sip, sip, hooray", "A glass of water now keeps the 4 pm slump away.", "Drink a glass of water"},
		{"Hydration check", "When did you last drink water? Now is a great time.", "Drink a glass of water"},
		{"Water break", "Fill your bottle and take a few sips before the next call.", "Fill your bottle and drink some water"},
	}
	buddyStretch = []buddyLine{
		{"Stretch break", "Stand up, roll your shoulders and look away from the screen for 20 seconds.", "Stand up and stretch"},
		{"Time to move", "A short walk to the window and back. Your back will thank you.", "Take a short walk"},
		{"Stretch break", "Reach up high, then touch your toes (or try to). Two minutes, then back to it!", "Stand up and stretch"},
		{"Neck and shoulders", "Tilt your head side to side and shrug your shoulders five times. Feels better already.", "Stretch your neck and shoulders"},
	}
)

// buddySlot is the reminder due at now, and its number in the day (0 the first); ok is false when
// none is (outside the hours, or the last one more than half an hour ago).
func buddySlot(now time.Time, from, until, every int) (time.Time, int, bool) {
	if every <= 0 || until < from {
		return time.Time{}, 0, false
	}
	mins := now.Hour()*60 + now.Minute()
	if mins < from {
		return time.Time{}, 0, false
	}
	n := (min(mins, until) - from) / every
	slot := appAt(now, from+n*every)
	if now.Sub(slot) >= buddyLate {
		return time.Time{}, 0, false
	}
	return slot, n, true
}

// buddyLineFor is the reminder at slot n on t's day: water and stretching take turns, and each
// day starts the lists one further on.
func buddyLineFor(t time.Time, n int) buddyLine {
	list := buddyWater
	if n%2 == 1 {
		list = buddyStretch
	}
	return list[(appDayNumber(t)+n/2)%len(list)]
}

func buddySettings(c *connect.Ctx) (from, until, every int) {
	every = buddyEvery[c.Setting("every")]
	if every == 0 {
		every = 120
	}
	return appMinutes(c.Setting("from"), "10:00"), appMinutes(c.Setting("until"), "18:00"), every
}

func (deskBuddy) Every() time.Duration { return connect.MinTick }

func (deskBuddy) Tick(c *connect.Ctx) error {
	now := appNow(c)
	if !appOnDay(now, c.Setting("days")) {
		return nil
	}
	from, until, every := buddySettings(c)
	slot, n, ok := buddySlot(now, from, until, every)
	if !ok {
		return nil
	}
	key := slot.Format("200601021504")
	if last, err := c.Load("last"); err != nil || last >= key {
		return err
	}
	line := buddyLineFor(now, n)
	var err error
	if c.Setting("as") == buddyAsTask {
		err = buddyTasks(c, line, now)
	} else {
		err = appTellAll(c, connect.Notice{Title: line.title, Body: line.body, Key: "buddy-" + key})
	}
	if err != nil && !appLater(err) {
		return err // the next run tries again (the keys keep anyone from getting it twice)
	}
	return c.Save("last", key)
}

// buddyTasks gives everyone in the audience the reminder as a task due now.
func buddyTasks(c *connect.Ctx, line buddyLine, now time.Time) error {
	team, err := c.Team()
	if err != nil {
		return err
	}
	var failed error
	for _, p := range team {
		if !p.CanNotify {
			continue
		}
		_, err := c.AddTask(connect.TaskIn{To: p.ID, Name: line.task, Details: line.body, Due: now.Add(time.Minute),
			Key: "buddy." + appKey(p.ID)})
		switch {
		case appLater(err):
			return err // today's tasks are used up
		case err != nil && !appRefused(err):
			failed = err
		}
	}
	return failed
}

// Check (Test connection) says when the reminders come, and the next one.
func (deskBuddy) Check(c *connect.Ctx) (bool, string) {
	from, until, every := buddySettings(c)
	if until < from {
		return false, "\"Until\" is before \"From\": no reminders would come."
	}
	var times []string
	for m := from; m <= until; m += every {
		times = append(times, appClock(m))
	}
	how := "notifications"
	if c.Setting("as") == buddyAsTask {
		how = "tasks due now"
	}
	line := buddyLineFor(appNow(c), 0)
	return true, "Ready: reminders at " + strings.Join(times, ", ") + ", " + appDaysWords(c.Setting("days")) + ", as " + how +
		". The first today: " + line.title + ": " + line.body
}
