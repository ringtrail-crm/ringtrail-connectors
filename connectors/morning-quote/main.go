package main

import (
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// Its panel: today's quote, whether it went, how many people it reaches, and "Send a
// quote now" until today's has gone (then its schedule sends nothing more that day).

// Morning quote, by Chai Break Labs (connector.yml beside it; apps.go): a short quote on the
// phones of the people the admin chose, on its schedule: 09:30 Monday to Saturday, India time
// ("When" under More options). The quotes are the list below, one a day in turn: public-domain
// sayings and a few lines of our own. One quote a day at most: a day's that didn't go (Ringtrail
// was down, the day's notifications were used up) isn't sent late; the next day's will do.
type morningQuote struct{}

func main() { connect.Serve(morningQuote{}) }

// quoteSchedule: its one schedule's name (the manifest's).
const quoteSchedule = "morning"

// quotes: the saying, and who said it ("" for our own lines). Each fits a notification (at most
// 160 characters with its name; a test checks).
var quotes = [][2]string{
	{"Well begun is half done.", "Aristotle"},
	{"Arise, awake, and stop not till the goal is reached.", "Swami Vivekananda"},
	{"Every call is a fresh start. Make the next one your best.", ""},
	{"Strength does not come from physical capacity. It comes from an indomitable will.", "Mahatma Gandhi"},
	{"Well done is better than well said.", "Benjamin Franklin"},
	{"Knowing is not enough; we must apply. Willing is not enough; we must do.", "Johann Wolfgang von Goethe"},
	{"Nothing great was ever achieved without enthusiasm.", "Ralph Waldo Emerson"},
	{"Fall seven times, stand up eight.", "Japanese proverb"},
	{"Our greatest glory consists not in never falling, but in rising every time we fall.", "Oliver Goldsmith"},
	{"A 'no' today is often a 'yes' next month. Follow up kindly.", ""},
	{"Great things are done by a series of small things brought together.", "Vincent van Gogh"},
	{"Begin, be bold, and venture to be wise.", "Horace"},
	{"If you want to go fast, go alone. If you want to go far, go together.", "African proverb"},
	{"Diligence is the mother of good luck.", "Benjamin Franklin"},
	{"Do what you can, with what you have, where you are.", "Theodore Roosevelt"},
	{"Listen more than you talk, and people will tell you what they need.", ""},
	{"We know what we are, but know not what we may be.", "William Shakespeare"},
	{"Take up one idea. Make that one idea your life.", "Swami Vivekananda"},
	{"The journey of a thousand miles begins with a single step.", "Lao Tzu"},
	{"Write it on your heart that every day is the best day in the year.", "Ralph Waldo Emerson"},
	{"No act of kindness, no matter how small, is ever wasted.", "Aesop"},
	{"Smile when you dial: people can hear it.", ""},
	{"Let your life lightly dance on the edges of Time like dew on the tip of a leaf.", "Rabindranath Tagore"},
	{"Nothing is impossible to a willing heart.", "John Heywood"},
	{"Little by little, one travels far.", "Spanish proverb"},
	{"Genius is one per cent inspiration and ninety-nine per cent perspiration.", "Thomas Edison"},
	{"Act well your part; there all the honour lies.", "Alexander Pope"},
	{"A smooth sea never made a skilled sailor.", "English proverb"},
	{"The fortune is in the follow-up.", ""},
	{"It is not enough to be industrious; so are the ants. What are you industrious about?", "Henry David Thoreau"},
	{"Be not afraid of growing slowly; be afraid only of standing still.", "Chinese proverb"},
	{"The secret of success is constancy to purpose.", "Benjamin Disraeli"},
	{"Courage is resistance to fear, mastery of fear, not absence of fear.", "Mark Twain"},
	{"Many hands make light work.", "English proverb"},
	{"Every day, in every way, I am getting better and better.", "Émile Coué"},
	{"Hope is the thing with feathers that perches in the soul.", "Emily Dickinson"},
	{"Perseverance is not a long race; it is many short races one after another.", "Walter Elliott"},
	{"Patience and perseverance have a magical effect before which difficulties disappear and obstacles vanish.", "John Quincy Adams"},
	{"Determine never to be idle.", "Thomas Jefferson"},
	{"Slow and steady wins the race.", "Aesop"},
	{"The only way to have a friend is to be one.", "Ralph Waldo Emerson"},
	{"Where there is a will, there is a way.", "English proverb"},
	{"Chai first, then the calls. Have a lovely day!", ""},
}

// quoteOf is the day's quote as a notification's line.
func quoteOf(t time.Time) string {
	q := quotes[appDayNumber(t)%len(quotes)]
	if q[1] == "" {
		return q[0]
	}
	return "“" + q[0] + "” — " + q[1]
}

// Scheduled: today's quote, unless one went today (by hand, or at an earlier time of the day).
func (morningQuote) Scheduled(c *connect.Ctx, _ string) error {
	now := appNow(c)
	day := appDay(now)
	if sent, err := c.Load("sent"); err != nil || sent == day {
		return err
	}
	err := appTellAll(c, connect.Notice{Title: "Good morning! A thought for today", Body: quoteOf(now), Key: "quote-" + day})
	if err != nil && !appLater(err) {
		return err // not today, then (the card's Send a quote now still can; the key keeps it from going twice)
	}
	// Sent, or not today (night, today's notifications used up): either way, done for the day.
	return c.Save("sent", day)
}

// Check (Test connection) shows the day's quote and when it goes, without sending anything.
func (morningQuote) Check(c *connect.Ctx) (bool, string) {
	return true, "Ready: a quote at " + c.When(quoteSchedule) + ". Today's: " + quoteOf(appNow(c))
}

// Render: today's quote and whether it went; the button until it has.
func (morningQuote) Render(c *connect.Ctx) connect.View {
	now := appNow(c)
	day := appDay(now)
	sent, err := c.Load("sent")
	if err != nil {
		return connect.View{Err: err}
	}
	team, err := c.Team()
	if err != nil {
		return connect.View{Err: err}
	}
	reach := 0
	for _, p := range team {
		if p.CanNotify {
			reach++
		}
	}
	today := connect.Stat{Label: "Today's quote", Value: "Sent"}
	if nextRun := c.NextRun(quoteSchedule); sent != day && !nextRun.IsZero() {
		first := c.NextRunAfter(quoteSchedule, appAt(now, 0).Add(-time.Minute)) // today's first time, if it has one
		next := "next: " + nextRun.In(appIST).Format("Mon 2 Jan, 15:04")
		switch {
		case appDay(first) != day:
			today.Value, today.Hint = "Not today", next
		case first.After(now):
			today.Value, today.Hint = "At "+first.In(appIST).Format("15:04"), "India time"
		default:
			today.Value, today.Hint = "Not sent", next
		}
	}
	v := connect.View{Pieces: []connect.Piece{
		{Stats: []connect.Stat{today, {Label: "Reaches", Value: appCount(reach, "person", "people")}}},
		{Text: quoteOf(now)},
	}}
	if sent != day && reach > 0 {
		v.Pieces = append(v.Pieces, connect.Piece{Button: &connect.Button{Action: "send", Label: "Send a quote now",
			Confirm: "Send today's quote to " + appCount(reach, "person", "people") + " now? It can't be taken back, and no other quote goes today."}})
	}
	return v
}

// Act: "send", today's quote now, unless it went. The same key as the schedule's, so it never goes
// twice in a day.
func (morningQuote) Act(c *connect.Ctx, action string, _ map[string]string) connect.Result {
	if action != "send" {
		return connect.Result{Message: "Morning quote can't do that."}
	}
	now := appNow(c)
	day := appDay(now)
	sent, err := c.Load("sent")
	if err != nil {
		return connect.Result{Message: "Not sent: try again in a minute."}
	}
	if sent == day {
		return connect.Result{OK: true, Message: "Today's quote went already."}
	}
	n, err := appTellCount(c, connect.Notice{Title: "Good morning! A thought for today", Body: quoteOf(now), Key: "quote-" + day})
	switch {
	case appLater(err):
		return connect.Result{Message: "Not now: " + err.Error() + "."}
	case err != nil && n > 0:
		return connect.Result{Message: "Sent to " + appCount(n, "person", "people") + ", not yet to the rest: press it again in a minute."}
	case err != nil:
		return connect.Result{Message: "Not sent: try again in a minute."}
	case n == 0:
		return connect.Result{Message: "Nobody got it: everyone it reaches turned it off or has had today's notifications."}
	}
	if err := c.Save("sent", day); err != nil {
		c.Log("morning quote: sent by hand, not noted", "err", err)
	}
	return connect.Result{OK: true, Message: "Sent to " + appCount(n, "person", "people") + "."}
}
