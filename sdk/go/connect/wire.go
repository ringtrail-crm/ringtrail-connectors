package connect

import (
	"context"
	"encoding/json"
	"errors"
	"time"
)

// The protocol between the connect service and an extension's program (Serve, Program): one JSON
// message a line on the program's stdin and stdout, both ways at once, each call with an id.
//
//	program → host  hello   {protocol, sdk, steps, every}            once, first
//	host → program  blocks  {blocks}                                 once, at once after hello
//	host → program  step    {id, step, conn, now, deadline, args}    a step to take
//	program → host  done    {id, result | error}                     the step's answer
//	program → host  block   {id, call, block, args}                  a block a running step uses
//	host → program  answer  {id, result | error}                     the block's answer
//	program → host  log     {call, msg, args}                        no answer
//	host → program  cancel  {id}                                     the step's time is up
//
// A block names the step call it is for; the host answers it only while that call runs, and only
// for that call's connection. The host says which blocks it offers (blocks, server 0.1.77): a new
// block needs no new protocol, a program asks first (Ctx.Can), and one the host doesn't offer fails
// at once. A host before 0.1.77 says nothing: it offers the 0.1.76 blocks (Blocks076). What the program prints goes to stderr (Serve sees to it), which
// the connect service keeps as its log.

// Protocol is this SDK's protocol version: the connect service runs programs that speak one it
// knows.
const Protocol = 1

// SDKVersion: this SDK's version, told to the connect service (its log, the card).
const SDKVersion = "0.2.0"

// maxLine: no message is longer (a 10 MB file or a 20 MB answer, as base64, fits).
const maxLine = 32 << 20

type message struct {
	T  string `json:"t"`
	ID int64  `json:"id,omitempty"`
	// hello
	Protocol int      `json:"protocol,omitempty"`
	SDK      string   `json:"sdk,omitempty"`
	Steps    []string `json:"steps,omitempty"`
	Every    string   `json:"every,omitempty"`
	// blocks
	Blocks []string `json:"blocks,omitempty"`
	// step
	Step     string     `json:"step,omitempty"`
	Conn     *stepConn  `json:"conn,omitempty"`
	Now      *time.Time `json:"now,omitempty"`
	Deadline *time.Time `json:"deadline,omitempty"`
	// block, log
	Call  int64  `json:"call,omitempty"`
	Block string `json:"block,omitempty"`
	Msg   string `json:"msg,omitempty"`
	// all
	Args   json.RawMessage `json:"args,omitempty"`
	Result json.RawMessage `json:"result,omitempty"`
	Err    *wireError      `json:"error,omitempty"`
	// stopped: the host's own answer to a step whose program stopped under it (never sent).
	stopped error
}

// stepConn is the connection a step is for: its id, settings (as entered, secrets too: Setting)
// and address.
type stepConn struct {
	ID       string            `json:"id"`
	Settings map[string]string `json:"settings,omitempty"`
	Address  string            `json:"address,omitempty"`
}

// The steps by their names in the protocol (and a program's manifest: program.steps).
const (
	StepLink      = "link"
	StepCheck     = "check"
	StepReceive   = "receive"
	StepTick      = "tick"
	StepScheduled = "scheduled"
	StepEvent     = "event"
	StepPoll      = "poll"
	StepRender    = "render"
	StepAct       = "act"
)

// StepNames: every step, in the order a program lists them.
var StepNames = []string{StepLink, StepCheck, StepReceive, StepTick, StepScheduled, StepEvent, StepPoll, StepRender, StepAct}

// StepsOf: the steps code takes, by name.
func StepsOf(code any) []string {
	var out []string
	add := func(ok bool, name string) {
		if ok {
			out = append(out, name)
		}
	}
	_, link := code.(RecordingLinker)
	_, check := code.(Checker)
	_, receive := code.(Receiver)
	_, tick := code.(Ticker)
	_, scheduled := code.(Scheduler)
	_, event := code.(Listener)
	_, poll := code.(Poller)
	_, render := code.(Renderer)
	_, act := code.(Actor)
	add(link, StepLink)
	add(check, StepCheck)
	add(receive, StepReceive)
	add(tick, StepTick)
	add(scheduled, StepScheduled)
	add(event, StepEvent)
	add(poll, StepPoll)
	add(render, StepRender)
	add(act, StepAct)
	return out
}

// CheckCode: what Ringtrail asks of any connector's code: at least one step, a panel to act from
// (an Actor is a Renderer), a timer no faster than MinTick.
func CheckCode(code any) error {
	steps := StepsOf(code)
	_, renderer := code.(Renderer)
	_, actor := code.(Actor)
	t, ticker := code.(Ticker)
	switch {
	case len(steps) == 0:
		return errors.New("it takes none of the steps")
	case actor && !renderer:
		return errors.New("it acts with no panel to act from (an Actor is a Renderer too)")
	case ticker && t.Every() < MinTick:
		return errors.New("it ticks more often than every 5 minutes")
	}
	return nil
}

// --- the steps' arguments and answers ---

type linkArgs struct {
	Ref string `json:"ref"`
}

type linkResult struct {
	URL string `json:"url"`
}

type checkResult struct {
	OK  bool   `json:"ok"`
	Msg string `json:"msg"`
}

type scheduledArgs struct {
	Name string `json:"name"`
}

type pollArgs struct {
	Since time.Time `json:"since"`
	Until time.Time `json:"until"`
}

type pollResult struct {
	Items []map[string]any `json:"items"`
}

// renderResult: a View as it crosses (its Err too).
type renderResult struct {
	Pieces []Piece    `json:"pieces"`
	Err    *wireError `json:"err,omitempty"`
}

type actArgs struct {
	Action string            `json:"action"`
	In     map[string]string `json:"in,omitempty"`
}

// --- the blocks' ---

// The blocks a step's code uses, by their names in the protocol (Ctx.Can).
const (
	BlockCall      = "call"             // Ringtrail's routes for the connection: the team, values, notifications, tasks…
	BlockDo        = "do"               // a request to one of its hosts
	BlockSchedule  = "schedule"         // a schedule's next run and its time in words
	BlockRecording = "attach_recording" // a call's recording fetched onto its record
)

// Blocks076: what a host before 0.1.77 offers (it says nothing after hello).
var Blocks076 = []string{BlockCall, BlockDo, BlockSchedule, BlockRecording}

// HostBlocks: what this SDK's host offers (the connect service says it after each hello).
var HostBlocks = []string{BlockCall, BlockDo, BlockSchedule, BlockRecording}

const (
	blockCall     = BlockCall
	blockDo       = BlockDo
	blockSchedule = BlockSchedule
	blockRecord   = BlockRecording
)

type callArgs struct {
	Method string `json:"method"`
	Sub    string `json:"sub"`
	CT     string `json:"ct,omitempty"`
	Body   []byte `json:"body,omitempty"`
	Max    int64  `json:"max"`
}

type callResult struct {
	Status int    `json:"status"`
	Body   []byte `json:"body,omitempty"`
}

type scheduleArgs struct {
	Name string    `json:"name"`
	Now  time.Time `json:"now"`
}

type scheduleResult struct {
	Next time.Time `json:"next"`
	When string    `json:"when,omitempty"`
}

type recordArgs struct {
	ID  string `json:"id"`
	Rec string `json:"rec"`
}

// --- errors, by their kinds ---

// wireError is an error as it crosses: its kind (so errors.Is finds it on the other side), its
// words, and a LaterError's time.
type wireError struct {
	Kind  string     `json:"kind,omitempty"`
	Msg   string     `json:"msg"`
	Until *time.Time `json:"until,omitempty"`
}

// errKinds: the kinds that cross, the most particular first (ErrNotSetUp is an ErrRefused).
var errKinds = []struct {
	name string
	err  error
}{
	{"not_set_up", ErrNotSetUp},
	{"refused", ErrRefused},
	{"no_retry", ErrNoRetry},
	{"no_credentials", ErrNoCredentials},
	{"not_allowed", ErrNotAllowed},
	{"rate_limited", ErrRateLimited},
	{"not_running", ErrNotRunning},
	{"chain", ErrChain},
	{"deadline", context.DeadlineExceeded},
	{"canceled", context.Canceled},
}

func encodeErr(err error) *wireError {
	if err == nil {
		return nil
	}
	var later *LaterError
	if errors.As(err, &later) {
		w := &wireError{Kind: "later", Msg: later.Why}
		if !later.Until.IsZero() {
			u := later.Until
			w.Until = &u
		}
		return w
	}
	for _, k := range errKinds {
		if errors.Is(err, k.err) {
			return &wireError{Kind: k.name, Msg: err.Error()}
		}
	}
	return &wireError{Msg: err.Error()}
}

func decodeErr(w *wireError) error {
	if w == nil {
		return nil
	}
	if w.Kind == "later" {
		e := &LaterError{Why: w.Msg}
		if w.Until != nil {
			e.Until = *w.Until
		}
		return e
	}
	for _, k := range errKinds {
		if k.name == w.Kind {
			if w.Msg == k.err.Error() {
				return k.err
			}
			return &stepError{k.err, w.Msg}
		}
	}
	return errors.New(w.Msg)
}
