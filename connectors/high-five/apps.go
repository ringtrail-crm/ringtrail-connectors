package main

import (
	"errors"
	"fmt"
	"hash/fnv"
	"strconv"
	"strings"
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

// The earliest and latest time of day an app may pick: the platform sends nothing from 21:00 to
// 08:00, and an app's time leaves a little room before 21:00.
const (
	appEarliest = 8 * 60
	appLatest   = 20*60 + 30
)

// appNow is the time now in India.
func appNow(c *connect.Ctx) time.Time { return c.Now().In(appIST) }

// appMinutes reads a time of day ("09:30") as minutes after midnight, kept between 08:00 and 20:30;
// one that doesn't read is def.
func appMinutes(v, def string) int {
	read := func(s string) (int, bool) {
		h, m, ok := strings.Cut(strings.TrimSpace(s), ":")
		hh, err1 := strconv.Atoi(h)
		mm, err2 := strconv.Atoi(m)
		return hh*60 + mm, ok && err1 == nil && err2 == nil && hh >= 0 && hh <= 23 && mm >= 0 && mm <= 59
	}
	n, ok := read(v)
	if !ok {
		n, _ = read(def)
	}
	return min(max(n, appEarliest), appLatest)
}

// appAt is that time of day on t's day (India time).
func appAt(t time.Time, minutes int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, appIST).Add(time.Duration(minutes) * time.Minute)
}

// appClock writes minutes after midnight as "09:30".
func appClock(minutes int) string { return fmt.Sprintf("%02d:%02d", minutes/60, minutes%60) }

// appDay is t's date in India ("2026-12-12"): the day storage and keys are by.
func appDay(t time.Time) string { return t.In(appIST).Format(time.DateOnly) }

// appSeed is a number made from the words given, the same each time (a day's random choices).
func appSeed(parts ...string) uint64 {
	h := fnv.New64a()
	for _, p := range parts {
		h.Write([]byte(p))
		h.Write([]byte{0})
	}
	return h.Sum64()
}

// appKey makes a person's id fit a storage or notice key (lower-case letters, digits, . _ -).
func appKey(id string) string {
	id = strings.ToLower(id)
	if connect.StoreKeyOK(id) && len(id) <= 32 {
		return id
	}
	return strconv.FormatUint(appSeed(id), 36)
}

// appLater: the platform said "not now" (night, or today's notifications or tasks are used up).
func appLater(err error) bool {
	var later *connect.LaterError
	return errors.As(err, &later)
}

// appRefused: the platform said no about one person (outside the audience, not on the team):
// another try won't change it.
func appRefused(err error) bool { return errors.Is(err, connect.ErrRefused) }

// appFirstName is the first word of a name ("Asha" of "Asha Rao"), for a friendly title.
func appFirstName(name string) string {
	if f := strings.Fields(name); len(f) > 0 {
		return f[0]
	}
	return ""
}

// appCount: "1 person", "12 people".
func appCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
