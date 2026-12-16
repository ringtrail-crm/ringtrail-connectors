package main

import (
	"errors"
	"fmt"
	"hash/fnv"
	"slices"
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

// appDayNumber counts days (India time) since 1 January 2026: a line of the day is the list's
// line at that number, so the whole list comes round before any line comes again.
func appDayNumber(t time.Time) int {
	t = t.In(appIST)
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return int(d.Sub(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) / (24 * time.Hour))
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

// appKey makes a person's id fit a storage or notice key (lower-case letters, digits, . _ -).
func appKey(id string) string {
	id = strings.ToLower(id)
	if connect.StoreKeyOK(id) && len(id) <= 32 {
		return id
	}
	return strconv.FormatUint(appSeed(id), 36)
}

// appNotifyMax: the most people one notification may go to (the platform's limit).
const appNotifyMax = 200

// appTellAll sends n to everyone in the audience, appNotifyMax at a time, each batch with its own
// key (n.Key and the batch's number), in the same order every time, so a run tried again tells
// nobody twice.
func appTellAll(c *connect.Ctx, n connect.Notice) error {
	_, err := appTellCount(c, n)
	return err
}

// appTellCount is appTellAll, and how many it reached now (none when each batch's key went before).
func appTellCount(c *connect.Ctx, n connect.Notice) (int, error) {
	sent := 0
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
	for i := 0; i < len(ids); i += appNotifyMax {
		b := n
		b.To = connect.To{People: ids[i:min(i+appNotifyMax, len(ids))]}
		if n.Key != "" {
			b.Key = n.Key + "." + strconv.Itoa(i/appNotifyMax)
		}
		r, err := c.Notify(b)
		if err != nil {
			return sent, err
		}
		sent += len(r.Sent)
	}
	return sent, nil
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
