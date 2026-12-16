package connect

import (
	"errors"
	"fmt"
	"net/url"
	"time"
)

// The steps a connector's Go code may take: it takes one or more of them, and the engine does the
// rest as for any connector (its manifest's settings, scopes, limits, map and copy). Ringtrail's own
// Go connectors are compiled into the server; an extension is its own program (Serve) that the
// connect service runs. Both take the same steps with the same blocks (act.go and the files beside it).

// RecordingLinker: the message names its recording (a file name, an id) and a request to the
// provider gives its address, on a host the provider may not name in advance. The recording is
// then fetched like any other (HTTPS, never an inside address, at most limits.recording_mb, no
// redirect to another host), but without the connection's credentials: they go only to the
// manifest's own hosts.
type RecordingLinker interface {
	RecordingLink(c *Ctx, ref string) (string, error)
}

// Checker: Test connection, when a request and its HTTP status can't tell (a provider that
// answers 200 to a wrong key). ok, and what to show or why not. It runs in the Ringtrail service,
// not the connect service: only requests (Get, Do), never the blocks that need the connection
// running (storage, team, leads, notify, tasks), which answer ErrNotRunning.
type Checker interface {
	Check(c *Ctx) (bool, string)
}

// Receiver (kind app): the code answers its own address itself: a sign-in coming back to it, a
// provider's callback, a link in a task. The address, the sender's ranges and the manifest's
// inbound checks come first, as for any connector; then Receive runs at once (20 seconds at most)
// and what it answers goes back. Nothing is kept for later: what it needs to keep, it stores.
// A method inbound.after holds is different: the sender gets inbound.reply (200 OK) at once, and
// Receive runs that much later with in.Delayed, answering nobody (receiveLater says what its Page
// may carry).
type Receiver interface {
	Receive(c *Ctx, in *Incoming) Page
}

// Ticker: the code runs every Every() (at least 5 minutes) while its connection is on: refreshing
// a token, fetching, telling people. The time of the last run outlives restarts.
type Ticker interface {
	Every() time.Duration
	Tick(c *Ctx) error
}

// Scheduler: the code runs at the times its manifest's schedules say (cron, India time; an admin
// may change one through a schedule setting), name saying which: at 09:30 Monday to Saturday, on
// the 1st of each month. One run at a time per schedule, 2 minutes at most, only while its
// connection is on. A failed run waits for its next time, as a Tick does; a time missed while the
// service was down runs once when it's back if that's within the hour, and is skipped otherwise.
type Scheduler interface {
	Scheduled(c *Ctx, name string) error
}

// Listener (kind app): the code is told of Ringtrail's events its manifest's `on:` names (each
// needing its read scope): a new lead, a call, an open task past its due time. They are queued
// and limited as for events out (at most 5 about one lead a day); one that fails (an error not
// ErrNoRetry) is tried again 5 more times over about 12 hours.
type Listener interface {
	Event(c *Ctx, e *OutEvent) error
}

// Poller: catch-up the code fetches itself, where one templated GET can't (a sign-in first,
// several pages, fields put together). Every catch_up.every while its connection is on, the items
// from since (the cursor, a little overlap already taken off) to until (now), each put through the
// spool like an arrival and read by catch_up.map (default: map). ErrNoCredentials: not set up for
// catch-up (an optional key left out), quietly; any other error: tried again next time, from the
// same cursor.
type Poller interface {
	Poll(c *Ctx, since, until time.Time) ([]map[string]any, error)
}

// Renderer: the code draws a panel on its connection's card in the CRM (panel.go): pieces, never
// HTML. It runs when an admin opens the card or presses Refresh, and gets about 3 seconds: read
// what it shows from storage (kept up to date by the timer or events), never ask a provider on
// every open. A timeout, a panic, View.Err or a View that doesn't pass Validate shows the last
// good panel instead, with a quiet note.
type Renderer interface {
	Render(c *Ctx) View
}

// Actor: an admin pressed one of the panel's buttons or sent one of its forms (panel.go). action
// is its key; in, a form's inputs, already checked against its fields (a button's: none). 20
// seconds at most, with the usual blocks and limits; the Result shows on the card, which then
// draws the panel again. Only a Renderer may be an Actor: what it may be asked comes from its panel.
type Actor interface {
	Act(c *Ctx, action string, in map[string]string) Result
}

// MinTick: no timer runs more often.
const MinTick = 5 * time.Minute

// Incoming is a request to a Receiver's address: never its headers (they can carry keys), only
// what it says and who sent it.
type Incoming struct {
	Method      string
	Query       url.Values
	ContentType string
	Body        []byte
	IP          string
	// Delayed: held by inbound.after, its sender long answered. Return Page{} when done, a 5xx
	// Status to be tried again, a 4xx to refuse it; text, HTML or a redirect fails it.
	Delayed bool
}

// Page is what a Receiver sends back: Text, or HTML (shown sandboxed: no scripts, no access to
// the CRM on the same site), or a Redirect to one of the manifest's hosts (a sign-in page).
// Status defaults to 200 (303 for a redirect).
type Page struct {
	Status   int
	Text     string
	HTML     string
	Redirect string
}

// ErrNoRetry: a step's error that another try won't change (a refused key, a reference that
// isn't one). Anything else is tried again later, as when a provider is down.
var ErrNoRetry = errors.New("won't change on another try")

// ErrNoCredentials: a key the request needs isn't filled in (an optional setting left out).
var ErrNoCredentials = errors.New("a key it needs isn't filled in")

// stepError is a step's error in the words the card shows, of a kind (ErrNoRetry, ErrNoCredentials).
type stepError struct {
	kind error
	msg  string
}

func (e *stepError) Error() string { return e.msg }
func (e *stepError) Unwrap() error { return e.kind }

// Errorf is an error of a kind (ErrNoRetry, ErrNoCredentials, ErrRefused…) in the card's words:
// errors.Is finds its kind; the card shows only the words.
func Errorf(kind error, format string, a ...any) error {
	return &stepError{kind, fmt.Sprintf(format, a...)}
}

// NoRetry: an error that another try won't change, in the card's words.
func NoRetry(format string, a ...any) error { return &stepError{ErrNoRetry, fmt.Sprintf(format, a...)} }

// ErrNotAllowed: a request to a host the manifest doesn't list, or to an inside address.
var ErrNotAllowed = errors.New("not allowed")

// ErrRateLimited: the connection used its requests for this minute.
var ErrRateLimited = errors.New("too many requests this minute")

// OutEvent is one event for one connection, as the service hands it to the connect service.
type OutEvent struct {
	ID         int64          `json:"id"`
	Connection string         `json:"connection"`
	Type       string         `json:"type"`
	At         time.Time      `json:"at"`
	Lead       map[string]any `json:"lead,omitempty"`
	Call       map[string]any `json:"call,omitempty"`
	Task       map[string]any `json:"task,omitempty"` // task.overdue (Go connectors)
	// Visit and Asset: visit.ended (as c.Visit gives it) and asset.created (server 0.1.60: before,
	// the code didn't get them).
	Visit map[string]any `json:"visit,omitempty"`
	Asset map[string]any `json:"asset,omitempty"`
	// After: the delay of the registration it came for (on: {event, after}); 0: at once.
	After time.Duration `json:"after,omitempty"`
	// Hop (server 0.1.60): the hop count of the change that made the record, when a connection's
	// code made it (1 from a timer, an address or the card); 0 when a person or a phone did. What the
	// code changes while handling it carries Hop + 1, and Ringtrail stops a chain past MaxHops
	// (records.go).
	Hop int `json:"hop,omitempty"`
	// Record and Changed (server 0.1.60, record events): the record by the names
	// Records(type).Get gives its fields. All of it for <type>.created; its id and what changed for
	// <type>.updated and <type>.field.<field>; its id for <type>.deleted. Changed: the fields that
	// changed. For note.created: the note (id, text, by, parent_type, parent_id, lead_id).
	Record  map[string]any `json:"record,omitempty"`
	Changed []string       `json:"changed,omitempty"`
}
