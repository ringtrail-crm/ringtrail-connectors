// Package connect is Ringtrail's connector SDK: the steps a connector's Go code may take (steps.go)
// and the building blocks it may use (act.go and the files beside it). Ringtrail's own Go
// connectors use it inside the server; a customer's extension uses the same package in its own
// program (Serve), which the connect service runs. Either way the blocks reach only what the
// connection's manifest allows: its own hosts, its own storage and, with the scopes for them, the
// CRM's people, leads, records and the rest, each checked by Ringtrail before anything happens.
//
// It needs nothing but Go's standard library.
package connect

import (
	"context"
	"slices"
	"time"
)

// Ctx is what a step may use: its context (a step has a time limit), and the blocks, for its own
// connection only.
type Ctx struct {
	context.Context
	b Backend
}

// Backend is where a Ctx's blocks go: inside the server, the connection itself; in an
// extension's program, the connect service that runs it (Serve). Connectors never implement it;
// tests may (connecttest).
type Backend interface {
	// Call is one request to Ringtrail's routes for this connection (/v1/connect/<it><sub>) with a
	// body of type ct: the status and at most max bytes of the answer.
	Call(ctx context.Context, method, sub, ct string, body []byte, max int64) (int, []byte, error)
	// Do is one request to a host the manifest lists, through the connection's own client: its
	// hosts only, each credential added only on its own hosts, its requests_per_min.
	Do(ctx context.Context, o Out) (*Resp, error)
	// Connection is the connection's id; Setting one of its settings; Address its own address (""
	// when it has none).
	Connection() string
	Setting(key string) string
	Address() string
	Now() time.Time
	Log(msg string, args ...any)
	// Schedule is one of the manifest's schedules: when it runs next after now, and its time in
	// words ("" and zero: none by that name).
	Schedule(name string, now time.Time) (next time.Time, when string)
	// AttachRecording fetches a call's recording onto the call record id (records.go).
	AttachRecording(ctx context.Context, id, rec string) error
}

// NewCtx is a step's Ctx: ctx's deadline and values, b's blocks.
func NewCtx(ctx context.Context, b Backend) *Ctx { return &Ctx{Context: ctx, b: b} }

// Backend is where its blocks go (the server's own code reads its connection from it).
func (c *Ctx) Backend() Backend { return c.b }

// Connection is the connection's id ("" during Test connection): the same while it exists, for
// what the code keeps in memory for each of its connections (a sign-in's token, a seed).
func (c *Ctx) Connection() string { return c.b.Connection() }

// NextRun: when one of its schedules runs next (zero: it has none by that name).
func (c *Ctx) NextRun(name string) time.Time { return c.NextRunAfter(name, c.Now()) }

// NextRunAfter: when one of its schedules runs next after t (zero: it has none by that name).
func (c *Ctx) NextRunAfter(name string, t time.Time) time.Time {
	next, _ := c.b.Schedule(name, t)
	return next
}

// Can: the Ringtrail running the step offers block (BlockCall and the rest): ask before using a
// block newer than the oldest Ringtrail the connector supports. One it doesn't offer fails at once
// with ErrNeedsNewer. Code run in the server, or by a test's Backend without a Can of its own, has
// every block this SDK names.
func (c *Ctx) Can(block string) bool {
	if b, ok := c.b.(interface{ Can(string) bool }); ok {
		return b.Can(block)
	}
	return slices.Contains(HostBlocks, block)
}

// When: one of its schedules' times in words ("09:30, Monday to Saturday"), or as cron when words
// can't say it ("0 9 1 * *"); "" for none by that name.
func (c *Ctx) When(name string) string {
	_, w := c.b.Schedule(name, c.Now())
	return w
}
