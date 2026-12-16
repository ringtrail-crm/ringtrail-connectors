// Morning quote, as an extension: the example program for makers (connector.yml beside it).
//
// An extension is a program of its own, built with the SDK (github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect) and nothing
// else of Ringtrail's. The connect service starts it, sends it steps (here: scheduled, check,
// render and act) and does what its steps ask for (a notification, a value kept) with the
// connection's scopes and limits. Build it as a static Linux program:
//
//	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -o program .
//
// Its own log is what it writes to stderr (or prints): `ringtrail connect log example-quote`.
package main

import (
	"errors"
	"slices"
	"strconv"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// schedule is its one schedule's name (connector.yml's schedules:).
const schedule = "morning"

// india: the day changes at midnight India time. A fixed zone: the program carries no time zone
// files, and India has no summer time.
var india = time.FixedZone("IST", 5*3600+1800)

// quotes: the saying and who said it ("" for our own lines); each fits a notification.
var quotes = [][2]string{
	{"Well begun is half done.", "Aristotle"},
	{"Arise, awake, and stop not till the goal is reached.", "Swami Vivekananda"},
	{"Every call is a fresh start. Make the next one your best.", ""},
	{"Well done is better than well said.", "Benjamin Franklin"},
	{"Fall seven times, stand up eight.", "Japanese proverb"},
	{"A 'no' today is often a 'yes' next month. Follow up kindly.", ""},
	{"Do what you can, with what you have, where you are.", "Theodore Roosevelt"},
	{"The journey of a thousand miles begins with a single step.", "Lao Tzu"},
	{"Smile when you dial: people can hear it.", ""},
	{"Little by little, one travels far.", "Spanish proverb"},
	{"The fortune is in the follow-up.", ""},
	{"Chai first, then the calls. Have a lovely day!", ""},
}

type morningQuote struct{}

func main() { connect.Serve(morningQuote{}) }

func day(t time.Time) string { return t.In(india).Format(time.DateOnly) }

// quoteOf: the day's quote as a notification's line, a new one each day in turn.
func quoteOf(t time.Time) string {
	d := t.In(india)
	n := int(time.Date(d.Year(), d.Month(), d.Day(), 0, 0, 0, 0, time.UTC).Unix() / 86400)
	q := quotes[n%len(quotes)]
	if q[1] == "" {
		return q[0]
	}
	return "“" + q[0] + "” — " + q[1]
}

// tellEveryone sends today's quote to everyone it may tell, 200 at a time (the most one
// notification goes to), each batch with its own key so a run tried again tells nobody twice.
func tellEveryone(c *connect.Ctx, now time.Time) (int, error) {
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
	sent := 0
	for i := 0; i < len(ids); i += 200 {
		r, err := c.Notify(connect.Notice{
			To:    connect.To{People: ids[i:min(i+200, len(ids))]},
			Title: "Good morning! A thought for today",
			Body:  quoteOf(now),
			Key:   "quote-" + day(now) + "." + strconv.Itoa(i/200),
		})
		if err != nil {
			return sent, err
		}
		sent += len(r.Sent)
	}
	return sent, nil
}

// Scheduled: today's quote, unless one went today. Not now (night, today's notifications used
// up) means not today: the next day's will do.
func (morningQuote) Scheduled(c *connect.Ctx, _ string) error {
	now := c.Now()
	if sent, err := c.Load("sent"); err != nil || sent == day(now) {
		return err
	}
	_, err := tellEveryone(c, now)
	var later *connect.LaterError
	if err != nil && !errors.As(err, &later) {
		return err // tried again at its next time
	}
	return c.Save("sent", day(now))
}

// Check (Test connection): today's quote and when it goes, sending nothing.
func (morningQuote) Check(c *connect.Ctx) (bool, string) {
	return true, "Ready: a quote at " + c.When(schedule) + ". Today's: " + quoteOf(c.Now())
}

// Render: its card. Today's quote, whether it went, and a button until it has.
func (morningQuote) Render(c *connect.Ctx) connect.View {
	now := c.Now()
	sent, err := c.Load("sent")
	if err != nil {
		return connect.View{Err: err}
	}
	today := connect.Stat{Label: "Today's quote", Value: "Sent"}
	if sent != day(now) {
		today.Value, today.Hint = "Not sent yet", "next: "+c.NextRun(schedule).In(india).Format("Mon 2 Jan, 15:04")
	}
	v := connect.View{Pieces: []connect.Piece{{Stats: []connect.Stat{today}}, {Text: quoteOf(now)}}}
	if sent != day(now) {
		v.Pieces = append(v.Pieces, connect.Piece{Button: &connect.Button{Action: "send", Label: "Send a quote now",
			Confirm: "Send today's quote to everyone now? No other quote goes today."}})
	}
	return v
}

// Act: "send", today's quote now, unless it went.
func (morningQuote) Act(c *connect.Ctx, action string, _ map[string]string) connect.Result {
	if action != "send" {
		return connect.Result{Message: "Morning quote can't do that."}
	}
	now := c.Now()
	if sent, err := c.Load("sent"); err != nil {
		return connect.Result{Message: "Couldn't check today's quote. Try again."}
	} else if sent == day(now) {
		return connect.Result{Message: "Today's quote already went."}
	}
	n, err := tellEveryone(c, now)
	var later *connect.LaterError
	switch {
	case errors.As(err, &later):
		return connect.Result{Message: "Not now: " + later.Error()}
	case err != nil:
		return connect.Result{Message: "It didn't go. Try again."}
	}
	if err := c.Save("sent", day(now)); err != nil {
		c.Log("couldn't keep that today's went", "err", err)
	}
	return connect.Result{OK: true, Message: "Sent to " + strconv.Itoa(n) + " people."}
}
