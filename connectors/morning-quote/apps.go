package main

import (
	"errors"
	"slices"
	"strconv"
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

// appNow is the time now in India.
func appNow(c *connect.Ctx) time.Time { return c.Now().In(appIST) }

// appAt is that time of day on t's day (India time).
func appAt(t time.Time, minutes int) time.Time {
	return time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, appIST).Add(time.Duration(minutes) * time.Minute)
}

// appDay is t's date in India ("2026-12-12"): the day storage and keys are by.
func appDay(t time.Time) string { return t.In(appIST).Format(time.DateOnly) }

// appDayNumber counts days (India time) since 1 January 2026: a line of the day is the list's
// line at that number, so the whole list comes round before any line comes again.
func appDayNumber(t time.Time) int {
	t = t.In(appIST)
	d := time.Date(t.Year(), t.Month(), t.Day(), 0, 0, 0, 0, time.UTC)
	return int(d.Sub(time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)) / (24 * time.Hour))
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

// appCount: "1 person", "12 people".
func appCount(n int, one, many string) string {
	if n == 1 {
		return "1 " + one
	}
	return strconv.Itoa(n) + " " + many
}
