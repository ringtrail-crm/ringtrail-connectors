package main

import (
	"errors"
	"fmt"
	"hash/fnv"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// What the team apps by Chai Break Labs share (morning-quote, desk-buddy, high-five and
// secret-compliments, each its own extension with its own copy of the helpers it uses): the clock
// (India time), the time and day settings, picking a line of the day, and telling the audience.
// The apps cheer the team up. They reach nothing outside Ringtrail and need no key, so they connect
// in one click; their cards read "Chai Break Labs · reviewed by Ringtrail". Each acts at its time
// of day (India time), on the days the admin picked; Ringtrail keeps them to their audience, their
// daily budget, 10 notifications a person a day, and no notifications at night. Their words are
// lists in their own code: public-domain sayings and lines of their own, never fetched, never
// written by anyone at run time.

// appIST: India time, which the apps' settings are in (no summer time; no zone files needed).
var appIST = time.FixedZone("IST", 5*3600+1800)

// appDays: the "On" setting's options.
const (
	daysMonSat = "Monday to Saturday"
	daysMonFri = "Monday to Friday"
	daysAll    = "Every day"
)

// appNow is the time now in India.
func appNow(c *connect.Ctx) time.Time { return c.Now().In(appIST) }

// appOnDay says whether t falls on one of the days the setting names (default Monday to Saturday).
func appOnDay(t time.Time, days string) bool {
	switch days {
	case daysAll:
		return true
	case daysMonFri:
		return t.Weekday() != time.Saturday && t.Weekday() != time.Sunday
	}
	return t.Weekday() != time.Sunday
}

// appAt is that time of day on t's day (India time).
func appAt(t time.Time, minutes int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, appIST).Add(time.Duration(minutes) * time.Minute)
}

// appClock writes minutes after midnight as "09:30".
func appClock(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }

// appDay is t's date in India ("2026-12-12"): the day storage and keys are by.
func appDay(t time.Time) string { return t.In(appIST).Format(time.DateOnly) }

// appDayNumber counts days (India time) since 1 January 2026: a line of the day is the list's
// line at that number, so the whole list comes round before any line comes again.
func appDayNumber(t time.Time) int {
	t = t.In(appIST)
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return int(d.Sub(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) / (24 * time.Hour))
}

// appPick is the line at n, going round the list.
func appPick(list []string, n int) string {
	n %= len(list)
	if n < 0 {
		n += len(list)
	}
	return list[n]
}

// appSeed is a number made from the words given, the same each time (a day's random choices).
func appSeed(parts ...string) uint64 {
	h := fnv.New64a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

// appLater: the platform said "not now" (night, or today's notifications or tasks are used up).
func appLater(err error) bool {
	var later *connect.LaterError
	return errors.As(err, &later)
}

// appRefused: the platform said no about one person (outside the audience, not on the team):
// another try won't change it.
func appRefused(err error) bool { return errors.Is(err, connect.ErrRefused) }

// appDaysWords: "Monday to Saturday", as the setting says, for Test connection.
func appDaysWords(days string) string {
	switch days {
	case daysAll, daysMonFri:
		return days
	}
	return daysMonSat
}
