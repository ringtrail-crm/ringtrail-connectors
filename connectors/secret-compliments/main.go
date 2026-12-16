package main

import (
	"encoding/json"
	"slices"
	"strconv"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// Secret compliments, by Chai Break Labs (connector.yml beside it; apps.go): the
// harmless prank. Once a day (More options: up to 5), sometime between 11:00 and 17:00 (India time),
// someone in the audience gets a kind word out of the blue, from nobody in particular. Never two to
// one person in a day; whoever had one longest ago (or never) goes first, so everyone gets their
// turn. Its times and picks are a day's random, the same on every run that day, so a run tried
// again after a failure picks the same person (and its key keeps it from going twice).
//
// Storage: given (the day, how many went that day, and when each person last had one).
type secretCompliments struct{}

func main() { connect.Serve(secretCompliments{}) }

const (
	complimentFrom  = 11 * 60
	complimentUntil = 17 * 60
	complimentLate  = 19 * 60 // one not sent by then (Ringtrail was down) waits for another day
	complimentTitle = "Psst… a secret compliment"
)

// compliments: kind words about how someone works, never how they look. Each fits a notification.
var compliments = []string{
	"You make hard conversations sound easy. That's a real skill.",
	"Your patience on the phone turns \"not now\" into \"call me next week\".",
	"The team is better with you on it. Just so you know.",
	"You bring good energy to work, and it carries down the phone line.",
	"Your follow-ups are the kind people remember. Keep it up!",
	"You listen like you mean it, and people can tell.",
	"Somewhere today, someone felt helped because of you.",
	"You keep going when it's tough. That counts for a lot.",
	"Your notes make life easier for everyone who picks up after you.",
	"You've got a great phone voice: warm and clear.",
	"You turn small talk into trust. Not everyone can.",
	"Your calm is contagious, in the best way.",
	"When you say \"I'll call you back\", you do. People notice that.",
	"You handle a \"no\" with grace, and that's why you hear so many yeses.",
	"Your teammates are lucky to have you around.",
	"You ask the questions that get to what people really need.",
	"You're the kind of colleague people are glad to sit next to.",
	"Today's a good day to be proud of yourself. You've earned it.",
	"Your effort shows, in every call and every follow-up.",
	"You remember the little things customers tell you. They notice.",
	"You make work feel lighter for the people around you.",
	"Your smile comes through on the phone. Keep it on!",
	"You've helped more people this month than you probably realise.",
	"You're getting better at this every week. It shows.",
	"You make the CRM look tidy. That's rarer than you'd think.",
}

type complimentsGiven struct {
	Day  string            `json:"day"`
	N    int               `json:"n"`    // how many went that day
	Last map[string]string `json:"last"` // person id -> the last day they had one (or were passed over)
}

// complimentTimes are the day's times for n compliments: one in each of n equal parts of 11:00 to
// 17:00, at a minute picked from seed.
func complimentTimes(day time.Time, n int, seed string) []time.Time {
	part := (complimentUntil - complimentFrom) / n
	out := make([]time.Time, n)
	for i := range out {
		off := int(appSeed(seed, appDay(day), "time", strconv.Itoa(i)) % uint64(part))
		out[i] = appAt(day, complimentFrom+i*part+off)
	}
	return out
}

// complimentPick is who gets the next one: someone in the audience who hasn't had one today, of
// those who had one longest ago (never first), picked at random from seed.
func complimentPick(team []connect.Person, last map[string]string, day, seed string) *connect.Person {
	var pool []*connect.Person
	oldest := day
	for i := range team {
		p := &team[i]
		l := last[p.ID]
		switch {
		case !p.CanNotify || l >= day:
			continue
		case l < oldest:
			pool, oldest = []*connect.Person{p}, l
		case l == oldest:
			pool = append(pool, p)
		}
	}
	if len(pool) == 0 {
		return nil
	}
	slices.SortFunc(pool, func(a, b *connect.Person) int {
		switch {
		case a.ID < b.ID:
			return -1
		case a.ID > b.ID:
			return 1
		}
		return 0
	})
	return pool[appSeed(seed, day, "who")%uint64(len(pool))]
}

func complimentsPerDay(c *connect.Ctx) int {
	n, _ := strconv.Atoi(c.Setting("per_day"))
	return min(max(n, 1), 5)
}

func (secretCompliments) Every() time.Duration { return connect.MinTick }

func (secretCompliments) Tick(c *connect.Ctx) error {
	now := appNow(c)
	if !appOnDay(now, c.Setting("days")) || now.Hour()*60+now.Minute() >= complimentLate {
		return nil
	}
	day, per := appDay(now), complimentsPerDay(c)
	seed := c.Connection() // each connection its own times and picks
	due := 0
	for _, t := range complimentTimes(now, per, seed) {
		if !now.Before(t) {
			due++
		}
	}
	if due == 0 {
		return nil
	}
	raw, err := c.Load("given")
	if err != nil {
		return err
	}
	var g complimentsGiven
	_ = json.Unmarshal([]byte(raw), &g)
	if g.Day != day {
		g.Day, g.N = day, 0
	}
	if g.Last == nil {
		g.Last = map[string]string{}
	}
	if g.N >= due {
		return nil
	}
	team, err := c.Team()
	if err != nil {
		return err
	}
	switch p := complimentPick(team, g.Last, day, seed+"#"+strconv.Itoa(g.N)); {
	case p == nil:
		g.N = per // nobody left to tell today
	default:
		line := appPick(compliments, appDayNumber(now)*5+g.N)
		res, err := c.Notify(connect.Notice{To: connect.To{People: []string{p.ID}}, Title: complimentTitle, Body: line,
			Key: "compliment-" + day + "-" + strconv.Itoa(g.N)})
		switch {
		case appLater(err):
			g.N = per // night, or today's notifications are used up: not today
		case appRefused(err) || err == nil && len(res.Sent) == 0 && !res.Already:
			g.Last[p.ID] = day // they can't have it (turned it off, outside the audience): someone else next run
		case err != nil:
			return err // the same person next run (the key keeps it from going twice)
		default:
			g.N++
			g.Last[p.ID] = day
		}
	}
	for id := range g.Last { // only the team: someone who left is forgotten
		if !slices.ContainsFunc(team, func(p connect.Person) bool { return p.ID == id }) {
			delete(g.Last, id)
		}
	}
	b, err := json.Marshal(g)
	if err != nil {
		return err
	}
	return c.Save("given", string(b))
}

// Check (Test connection) says how many and when, and shows one.
func (secretCompliments) Check(c *connect.Ctx) (bool, string) {
	per := complimentsPerDay(c)
	how := "one secret compliment a day"
	if per > 1 {
		how = strconv.Itoa(per) + " secret compliments a day, each to someone different,"
	}
	return true, "Ready: " + how + " sometime between " + appClock(complimentFrom) + " and " + appClock(complimentUntil) + ", " +
		appDaysWords(c.Setting("days")) + ". For example: " + appPick(compliments, appDayNumber(appNow(c)))
}
