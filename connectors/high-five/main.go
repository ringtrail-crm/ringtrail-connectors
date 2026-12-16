package main

import (
	"encoding/json"
	"slices"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// Day's-end high five, by Chai Break Labs (connector.yml beside it; apps.go): counts each
// person's calls from call.created, and at 18:30 (India time; More options › At) tells everyone who
// made calls today how many, with what's good about it: more than yesterday, a personal best, the
// team's top 3. Never less: nobody hears they're behind, and nobody who made no calls hears anything.
//
// A call counts for whoever it's assigned to (call.user_id) on the day it started, when it was
// dialled out or answered (a missed incoming call isn't one they made). Ringtrail sends a connector
// at most 5 events about one lead a day, so a sixth call to the same lead that day isn't counted.
//
// Storage: day.<date> (today's and yesterday's counts, and the last calls counted, so a call that
// comes twice counts once), best (each person's best day before today, and the last day folded into
// it), told (the day it last told everyone).
type highFive struct{}

func main() { connect.Serve(highFive{}) }

const (
	highFiveSeen = 200 // calls remembered a day, so one that comes twice counts once
	highFiveTop  = 3
)

// highFiveMu: the timer and the events of a connection run side by side, and both write its days.
var highFiveMu sync.Mutex

type highFiveDay struct {
	N    map[string]int `json:"n"`    // person id -> calls
	Seen []string       `json:"seen"` // the last calls counted
}

type highFiveBest struct {
	Through string         `json:"through"` // the last day folded in
	N       map[string]int `json:"n"`
}

// highFiveCounts: a call they made: dialled out (answered or not), or an incoming one they answered.
func highFiveCounts(call map[string]any) bool {
	dir, _ := call["direction"].(string)
	st, _ := call["status"].(string)
	return strings.EqualFold(dir, "outbound") || strings.EqualFold(st, "held") || strings.EqualFold(st, "answered")
}

func highFiveLoadDay(vals map[string]string, day string) highFiveDay {
	var d highFiveDay
	_ = json.Unmarshal([]byte(vals["day."+day]), &d)
	if d.N == nil {
		d.N = map[string]int{}
	}
	return d
}

func highFiveSaveDay(c *connect.Ctx, day string, d highFiveDay) error {
	for {
		b, err := json.Marshal(d)
		if err != nil {
			return err
		}
		if len(b) <= connect.MaxStoreValue || len(d.Seen) == 0 {
			return c.Save("day."+day, string(b))
		}
		d.Seen = d.Seen[len(d.Seen)/2:] // a very big team: remember fewer calls
	}
}

func (highFive) Event(c *connect.Ctx, e *connect.OutEvent) error {
	if e.Type != "call.created" || !highFiveCounts(e.Call) {
		return nil
	}
	id, _ := e.Call["id"].(string)
	who, _ := e.Call["user_id"].(string)
	if id == "" || who == "" {
		return nil // not assigned to anyone on the team
	}
	started := e.At
	if s, _ := e.Call["started_at"].(string); s != "" {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			started = t
		}
	}
	day := appDay(c.Now())
	if !started.IsZero() && appDay(started) != day {
		return nil // an earlier day's, filed late: its day was told already
	}
	highFiveMu.Lock()
	defer highFiveMu.Unlock()
	vals, err := c.LoadAll()
	if err != nil {
		return err
	}
	d := highFiveLoadDay(vals, day)
	if slices.Contains(d.Seen, id) {
		return nil
	}
	d.N[who]++
	if d.Seen = append(d.Seen, id); len(d.Seen) > highFiveSeen {
		d.Seen = d.Seen[len(d.Seen)-highFiveSeen:]
	}
	return highFiveSaveDay(c, day, d)
}

// highFiveFold folds the days before today into everyone's best and lets go of those before
// yesterday. It gives today's and yesterday's counts, and the best before today.
func highFiveFold(c *connect.Ctx, now time.Time) (today, yesterday highFiveDay, best highFiveBest, err error) {
	vals, err := c.LoadAll()
	if err != nil {
		return
	}
	day, prev := appDay(now), appDay(now.AddDate(0, 0, -1))
	_ = json.Unmarshal([]byte(vals["best"]), &best)
	if best.N == nil {
		best.N = map[string]int{}
	}
	through := best.Through
	var old []string
	for k := range vals {
		d, ok := strings.CutPrefix(k, "day.")
		if !ok || d >= day {
			continue
		}
		if d > best.Through {
			for who, n := range highFiveLoadDay(vals, d).N {
				best.N[who] = max(best.N[who], n)
			}
			through = max(through, d)
		}
		if d < prev {
			old = append(old, k)
		}
	}
	if through != best.Through { // kept before the days it came from are let go
		best.Through = through
		if err = c.Save("best", highFiveBestText(best)); err != nil {
			return
		}
	}
	for _, k := range old {
		if err = c.Save(k, ""); err != nil {
			return
		}
	}
	return highFiveLoadDay(vals, day), highFiveLoadDay(vals, prev), best, nil
}

// highFiveBestText is best as kept: within a value's 16 KB, the lowest bests let go first (a very
// big team over a long time; someone who comes back starts a new best).
func highFiveBestText(best highFiveBest) string {
	for {
		b, _ := json.Marshal(best)
		if len(b) <= connect.MaxStoreValue || len(best.N) == 0 {
			return string(b)
		}
		ids := make([]string, 0, len(best.N))
		for id := range best.N {
			ids = append(ids, id)
		}
		sort.Slice(ids, func(i, j int) bool {
			return best.N[ids[i]] < best.N[ids[j]] || best.N[ids[i]] == best.N[ids[j]] && ids[i] < ids[j]
		})
		for _, id := range ids[:max(1, len(ids)/10)] {
			delete(best.N, id)
		}
	}
}

// highFiveRanks: each person's place on the team today (1 the most; the same count, the same
// place), when more people made calls than the top places, so being in them means something.
func highFiveRanks(n map[string]int) map[string]int {
	out := map[string]int{}
	if len(n) <= highFiveTop {
		return out
	}
	counts := make([]int, 0, len(n))
	for _, v := range n {
		counts = append(counts, v)
	}
	sort.Sort(sort.Reverse(sort.IntSlice(counts)))
	for who, v := range n {
		out[who] = sort.Search(len(counts), func(i int) bool { return counts[i] <= v }) + 1
	}
	return out
}

// highFiveWords is one person's high five: only what's good about their day.
func highFiveWords(name string, n, yesterday, best, rank int) (string, string) {
	title := "High five!"
	if name != "" {
		title = "High five, " + name + "!"
	}
	calls := "1 call"
	if n != 1 {
		calls = strconv.Itoa(n) + " calls"
	}
	body := "You made " + calls + " today."
	extra := false
	switch {
	case best > 0 && n > best:
		body, extra = body+" A new personal best!", true
	case yesterday > 0 && n > yesterday:
		body, extra = body+" That's "+strconv.Itoa(n-yesterday)+" more than yesterday.", true
	}
	switch {
	case rank == 1:
		body, extra = body+" The most on the team today!", true
	case rank > 1 && rank <= highFiveTop:
		body, extra = body+" Top 3 on the team today.", true
	}
	if !extra {
		return title, body + " Every one of them counts. Rest well!"
	}
	return title, body + " Rest well!"
}

func (highFive) Every() time.Duration { return connect.MinTick }

func (highFive) Tick(c *connect.Ctx) error {
	now := appNow(c)
	day := appDay(now)
	highFiveMu.Lock()
	today, yesterday, best, err := highFiveFold(c, now)
	highFiveMu.Unlock()
	if err != nil || now.Before(appAt(now, appMinutes(c.Setting("at"), "18:30"))) {
		return err
	}
	if told, err := c.Load("told"); err != nil || told == day {
		return err
	}
	if len(today.N) > 0 {
		if err := highFiveTell(c, day, today, yesterday, best); err != nil {
			return err // the next run tries again (each high five's key keeps it from going twice)
		}
	}
	return c.Save("told", day)
}

// highFiveTell sends each person in the audience who made calls today their high five.
func highFiveTell(c *connect.Ctx, day string, today, yesterday highFiveDay, best highFiveBest) error {
	team, err := c.Team()
	if err != nil {
		return err
	}
	ranks := highFiveRanks(today.N)
	who := make([]string, 0, len(today.N))
	for id := range today.N {
		who = append(who, id)
	}
	sort.Strings(who)
	var failed error
	for _, id := range who {
		i := slices.IndexFunc(team, func(p connect.Person) bool { return p.ID == id })
		if i < 0 || !team[i].CanNotify || today.N[id] <= 0 {
			continue
		}
		title, body := highFiveWords(appFirstName(team[i].Name), today.N[id], yesterday.N[id], best.N[id], ranks[id])
		_, err := c.Notify(connect.Notice{To: connect.To{People: []string{id}}, Title: title, Body: body, Key: "high5-" + day + "-" + appKey(id)})
		switch {
		case appLater(err):
			return nil // night, or today's notifications are used up: not today
		case err != nil && !appRefused(err):
			failed = err
		}
	}
	return failed
}

// highFivePanelTop: the people its panel lists, the most calls first.
const highFivePanelTop = 5

// Render (its panel): today's calls so far, the top callers, and when the high fives go
// out. It only reads (the timer folds the days into everyone's best).
func (highFive) Render(c *connect.Ctx) connect.View {
	now := appNow(c)
	day := appDay(now)
	vals, err := c.LoadAll()
	if err != nil {
		return connect.View{Err: err}
	}
	today, yesterday := highFiveLoadDay(vals, day), highFiveLoadDay(vals, appDay(now.AddDate(0, 0, -1)))
	total, before := 0, 0
	for _, n := range today.N {
		total += n
	}
	for _, n := range yesterday.N {
		before += n
	}
	calls := connect.Stat{Label: "Calls today", Value: strconv.Itoa(total)}
	if before > 0 {
		calls.Hint = strconv.Itoa(before) + " yesterday"
	}
	minutes := appMinutes(c.Setting("at"), "18:30")
	when := connect.Stat{Label: "High fives", Value: "At " + appClock(minutes), Hint: "India time"}
	if vals["told"] == day {
		when.Value, when.Hint = "Sent", "for today"
	}
	v := connect.View{Pieces: []connect.Piece{{Stats: []connect.Stat{calls, {Label: "People calling", Value: strconv.Itoa(len(today.N))}, when}}}}
	if len(today.N) == 0 {
		v.Pieces = append(v.Pieces, connect.Piece{Text: "No calls yet today. Each call made, or answered, counts for whoever it's assigned to."})
		return v
	}
	team, err := c.Team()
	if err != nil {
		return connect.View{Err: err}
	}
	names := map[string]string{}
	for id := range today.N {
		names[id] = "Someone no longer on the team"
	}
	for _, p := range team {
		if _, ok := names[p.ID]; ok && p.Name != "" {
			names[p.ID] = p.Name
		}
	}
	ids := make([]string, 0, len(today.N))
	for id := range today.N {
		ids = append(ids, id)
	}
	sort.Slice(ids, func(i, j int) bool {
		a, b := ids[i], ids[j]
		if today.N[a] != today.N[b] {
			return today.N[a] > today.N[b]
		}
		return names[a] < names[b] || names[a] == names[b] && a < b
	})
	list := &connect.List{Title: "Today so far"}
	if len(ids) > highFivePanelTop {
		list.Title = "Today so far: the top " + strconv.Itoa(highFivePanelTop) + " of " + strconv.Itoa(len(ids))
	}
	for _, id := range ids[:min(len(ids), highFivePanelTop)] {
		name := names[id]
		if r := []rune(name); len(r) > 60 {
			name = string(r[:59]) + "…"
		}
		list.Items = append(list.Items, connect.ListItem{Text: name, Value: appCount(today.N[id], "call", "calls")})
	}
	v.Pieces = append(v.Pieces, connect.Piece{List: list})
	return v
}

// Check (Test connection) says when it tells people, and how one sounds.
func (highFive) Check(c *connect.Ctx) (bool, string) {
	at := appMinutes(c.Setting("at"), "18:30")
	_, body := highFiveWords("", 42, 37, 45, 2)
	return true, "Ready: at " + appClock(at) + " every day, each person who made calls hears how many, and only the good news. For example: " + body
}
