package connect

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

// Program is an extension's program as the connect service runs it (and ringtrail-connect test):
// started with nothing of the connect service's environment, it says which steps it takes, then
// takes them one call at a time (many at once), each for one connection. Its blocks are answered
// by that call's Ctx (its Backend) while the call runs, and only then. It implements every step;
// Takes says which it really takes.
type Program struct {
	steps []string
	every time.Duration
	sdk   string
	grace time.Duration

	cmd *exec.Cmd
	in  io.WriteCloser
	wmu sync.Mutex
	w   *bufio.Writer

	onStep func(c *Ctx, step string, took time.Duration, err error)

	mu    sync.Mutex
	next  int64
	dones map[int64]chan *message // step id -> its answer
	calls map[int64]*Ctx          // running step id -> the Ctx answering its blocks
	done  chan struct{}
	err   error // why it stopped
	stuck bool  // it was killed for a step that didn't stop in time
}

// ProgramOptions: how a program runs.
type ProgramOptions struct {
	Env    []string          // its whole environment
	Dir    string            // its working directory
	Stderr func(line string) // each line it writes to stderr, at most 1 KB of it
	Hello  time.Duration     // how long it may take to say which steps it takes (default 10 s)
	Grace  time.Duration     // past a step's deadline, how long before it is stopped (default 2 s)
	// Blocks: what the host offers, said after the program's hello (nil: HostBlocks).
	Blocks []string
	// Launcher: a command the program's path is added to, which becomes the program (the connect
	// service's `ringtrail connect launch`); nil: the program itself.
	Launcher []string
	// OnStep: told of each step when it ends, with how long it took and its error (the connect
	// service's supervision: step times, and a step that didn't stop charged to its connection).
	OnStep func(c *Ctx, step string, took time.Duration, err error)
}

// ErrProgramStopped: the program stopped (or was stopped) while a step ran; another try starts it
// again.
var ErrProgramStopped = errors.New("the extension's program stopped")

// ErrStuck: a step that didn't stop past its deadline and the grace after it: the program was
// killed (its other steps then end with ErrProgramStopped). It is also context.DeadlineExceeded.
var ErrStuck = errors.New("a step didn't stop in time")

type stuckError struct{ step string }

func (e *stuckError) Error() string   { return "its " + e.step + " step didn't stop in time" }
func (e *stuckError) Is(t error) bool { return t == ErrStuck || t == context.DeadlineExceeded }

// StartProgram starts the program at path and waits for its hello.
func StartProgram(path string, o ProgramOptions) (*Program, error) {
	if o.Hello <= 0 {
		o.Hello = 10 * time.Second
	}
	if o.Grace <= 0 {
		o.Grace = 2 * time.Second
	}
	cmd := exec.Command(path)
	if len(o.Launcher) > 0 {
		cmd = exec.Command(o.Launcher[0], append(o.Launcher[1:], path)...)
	}
	cmd.Env = o.Env
	if cmd.Env == nil {
		cmd.Env = []string{}
	}
	cmd.Dir = o.Dir
	cmd.SysProcAttr = sysProcAttr()
	in, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	out, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	errp, err := cmd.StderrPipe()
	if err != nil {
		return nil, err
	}
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	p := &Program{grace: o.Grace, onStep: o.OnStep, cmd: cmd, in: in, w: bufio.NewWriter(in), dones: map[int64]chan *message{}, calls: map[int64]*Ctx{}, done: make(chan struct{})}
	go p.stderr(errp, o.Stderr)
	r := bufio.NewReaderSize(out, 64<<10)
	hello := make(chan error, 1)
	go func() {
		line, err := readLine(r)
		if err == nil {
			err = p.hello(line)
		}
		if err == nil { // before any step: the pipe keeps the order
			blocks := o.Blocks
			if blocks == nil {
				blocks = HostBlocks
			}
			err = p.write(&message{T: "blocks", Blocks: blocks})
		}
		hello <- err
		if err == nil {
			p.read(r)
		}
	}()
	go func() {
		werr := cmd.Wait()
		p.stopped(werr)
	}()
	select {
	case err := <-hello:
		if err != nil {
			p.Kill()
			return nil, err
		}
	case <-time.After(o.Hello):
		p.Kill()
		return nil, errors.New("the program didn't say which steps it takes in time (is it built with connect.Serve?)")
	case <-p.done:
		return nil, fmt.Errorf("the program stopped as it started: %v", p.Err())
	}
	return p, nil
}

func (p *Program) hello(line []byte) error {
	var m message
	if err := json.Unmarshal(line, &m); err != nil || m.T != "hello" {
		return errors.New("the program didn't start with a hello (is it built with connect.Serve?)")
	}
	switch {
	case m.Protocol > Protocol:
		return fmt.Errorf("%w: its SDK speaks protocol %d", ErrNeedsNewer, m.Protocol)
	case m.Protocol < Protocol:
		return fmt.Errorf("its SDK (%s) is too old: rebuild it with a newer one", m.SDK)
	}
	for _, s := range m.Steps {
		if !slices.Contains(StepNames, s) {
			return fmt.Errorf("%w: it takes a step %q", ErrNeedsNewer, s)
		}
	}
	p.steps, p.sdk = m.Steps, m.SDK
	if slices.Contains(m.Steps, StepTick) {
		d, err := time.ParseDuration(m.Every)
		if err != nil || d < MinTick {
			return errors.New("it ticks more often than every 5 minutes")
		}
		p.every = d
	}
	if slices.Contains(m.Steps, StepAct) && !slices.Contains(m.Steps, StepRender) {
		return errors.New("it acts with no panel to act from")
	}
	if len(m.Steps) == 0 {
		return errors.New("it takes none of the steps")
	}
	return nil
}

// ErrNeedsNewer: something this Ringtrail doesn't know yet (a manifest's, a program's).
var ErrNeedsNewer = errors.New("needs a newer Ringtrail")

// Steps: the steps it takes; Takes: whether it takes one; Every: its timer's (a tick's); SDK: the
// SDK it was built with.
func (p *Program) Steps() []string        { return slices.Clone(p.steps) }
func (p *Program) Takes(step string) bool { return slices.Contains(p.steps, step) }
func (p *Program) Every() time.Duration   { return p.every }
func (p *Program) SDK() string            { return p.sdk }
func (p *Program) Done() <-chan struct{}  { return p.done }
func (p *Program) Pid() int               { return p.cmd.Process.Pid }

// Err: why it stopped (nil while it runs).
func (p *Program) Err() error {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.err
}

// Stuck: whether it was killed for a step that didn't stop in time (that step's fault, which
// its connection answers for, rather than the program's).
func (p *Program) Stuck() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.stuck
}

// Stop asks it to stop (its stdin closes) and kills it if it hasn't within 3 seconds.
func (p *Program) Stop() {
	_ = p.in.Close()
	select {
	case <-p.done:
	case <-time.After(3 * time.Second):
		p.Kill()
	}
}

// Kill stops it at once.
func (p *Program) Kill() {
	if p.cmd.Process != nil {
		_ = p.cmd.Process.Kill()
	}
}

func (p *Program) stopped(err error) {
	p.mu.Lock()
	if err == nil {
		err = errors.New("it exited")
	}
	p.err = err
	dones := p.dones
	p.dones = map[int64]chan *message{}
	p.calls = map[int64]*Ctx{}
	p.mu.Unlock()
	for id, ch := range dones {
		ch <- &message{T: "done", ID: id, stopped: fmt.Errorf("%w: %v", ErrProgramStopped, err)}
	}
	close(p.done)
}

func (p *Program) write(m *message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	if len(b) > maxLine {
		return errors.New("a message over 32 MB")
	}
	p.wmu.Lock()
	defer p.wmu.Unlock()
	if _, err := p.w.Write(append(b, '\n')); err != nil {
		return err
	}
	return p.w.Flush()
}

func (p *Program) stderr(r io.Reader, f func(string)) {
	sc := bufio.NewScanner(r)
	sc.Buffer(make([]byte, 64<<10), 1<<20)
	for sc.Scan() {
		if f != nil {
			f(cutLine(sc.Text(), 1024))
		}
	}
	_, _ = io.Copy(io.Discard, r)
}

func cutLine(s string, n int) string {
	s = strings.ToValidUTF8(s, "?")
	if len(s) <= n {
		return s
	}
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n] + "…"
}

// read takes the program's messages until it stops: steps' answers, blocks, log lines.
func (p *Program) read(r *bufio.Reader) {
	for {
		line, err := readLine(r)
		if err != nil || !p.handle(line, func(m *message) { go p.answer(m) }) {
			p.Kill() // a message too long or not one, or it closed its stdout: either way it is done
			return
		}
	}
}

// handle takes one line from the program (false: it isn't a message, and the program is done);
// block answers a block (in its own goroutine, while reading goes on). A line names a running step
// by its id: an answer or a log for one that isn't running is dropped, and a block for one is
// refused (answer).
func (p *Program) handle(line []byte, block func(*message)) bool {
	var m message
	if err := json.Unmarshal(line, &m); err != nil {
		return false
	}
	switch m.T {
	case "done":
		p.mu.Lock()
		ch := p.dones[m.ID]
		delete(p.dones, m.ID)
		delete(p.calls, m.ID)
		p.mu.Unlock()
		if ch != nil {
			ch <- &m
		}
	case "block":
		block(&m)
	case "log":
		p.mu.Lock()
		c := p.calls[m.Call]
		p.mu.Unlock()
		if c != nil {
			var args []any
			_ = json.Unmarshal(m.Args, &args)
			if len(args) > 20 {
				args = args[:20]
			}
			if len(args)%2 == 1 {
				args = args[:len(args)-1]
			}
			c.Backend().Log(cutLine(m.Msg, 1024), args...)
		}
	}
	return true
}

// Step takes one step for c's connection: c's deadline is the step's, and c's Backend answers
// the blocks it uses meanwhile. Past the deadline it is told to stop, and past the grace the
// program is killed (a step that won't stop has the program stuck): ErrStuck.
func (p *Program) Step(c *Ctx, step string, args, out any) error {
	start := time.Now()
	err := p.step(c, step, args, out)
	if p.onStep != nil {
		p.onStep(c, step, time.Since(start), err)
	}
	return err
}

func (p *Program) step(c *Ctx, step string, args, out any) error {
	var raw json.RawMessage
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			return err
		}
		raw = b
	}
	b := c.Backend()
	conn := &stepConn{ID: b.Connection(), Address: b.Address()}
	if s, ok := b.(interface{ Settings() map[string]string }); ok {
		conn.Settings = s.Settings()
	}
	now := b.Now()
	m := &message{T: "step", Step: step, Conn: conn, Now: &now, Args: raw}
	if d, ok := c.Deadline(); ok {
		m.Deadline = &d
	}
	ch := make(chan *message, 1)
	p.mu.Lock()
	if p.err != nil {
		p.mu.Unlock()
		return fmt.Errorf("%w: %v", ErrProgramStopped, p.err)
	}
	p.next++
	m.ID = p.next
	p.dones[m.ID] = ch
	p.calls[m.ID] = c
	p.mu.Unlock()
	forget := func() {
		p.mu.Lock()
		delete(p.dones, m.ID)
		delete(p.calls, m.ID)
		p.mu.Unlock()
	}
	if err := p.write(m); err != nil {
		forget()
		return fmt.Errorf("%w: %v", ErrProgramStopped, err)
	}
	var a *message
	told := false
	select {
	case a = <-ch:
	case <-c.Done():
		_ = p.write(&message{T: "cancel", ID: m.ID})
		told = true
		select {
		case a = <-ch:
		case <-time.After(p.grace):
			forget()
			p.mu.Lock()
			p.stuck = true
			p.mu.Unlock()
			p.Kill()
			return &stuckError{step: step}
		}
	}
	if a.stopped != nil {
		return a.stopped
	}
	if a.Err != nil {
		err := decodeErr(a.Err)
		if told && errors.Is(err, context.Canceled) && c.Err() != nil {
			return c.Err() // told to stop: the host's own reason (its deadline)
		}
		return err
	}
	if out != nil && len(a.Result) > 0 {
		return json.Unmarshal(a.Result, out)
	}
	return nil
}

// answer does one block for the call it names, if that call still runs.
func (p *Program) answer(m *message) {
	p.mu.Lock()
	c := p.calls[m.Call]
	p.mu.Unlock()
	res, err := any(nil), error(nil)
	if c == nil {
		err = fmt.Errorf("%w: its step is over", ErrNotAllowed)
	} else {
		res, err = doBlock(c, m)
	}
	a := &message{T: "answer", ID: m.ID, Err: encodeErr(err)}
	if err == nil && res != nil {
		raw, merr := json.Marshal(res)
		if merr != nil {
			a.Err = encodeErr(merr)
		} else {
			a.Result = raw
		}
	}
	_ = p.write(a)
}

func doBlock(c *Ctx, m *message) (any, error) {
	b := c.Backend()
	switch m.Block {
	case blockCall:
		var a callArgs
		if err := json.Unmarshal(m.Args, &a); err != nil {
			return nil, err
		}
		if err := routeOK(a.Method, a.Sub); err != nil {
			return nil, err
		}
		if a.Max <= 0 || a.Max > MaxFile+1 {
			a.Max = MaxFile + 1
		}
		status, body, err := b.Call(c, a.Method, a.Sub, a.CT, a.Body, a.Max)
		if err != nil {
			return nil, err
		}
		return callResult{Status: status, Body: body}, nil
	case blockDo:
		var o Out
		if err := json.Unmarshal(m.Args, &o); err != nil {
			return nil, err
		}
		return b.Do(c, o)
	case blockSchedule:
		var a scheduleArgs
		if err := json.Unmarshal(m.Args, &a); err != nil {
			return nil, err
		}
		next, when := b.Schedule(a.Name, a.Now)
		return scheduleResult{Next: next, When: when}, nil
	case blockRecord:
		var a recordArgs
		if err := json.Unmarshal(m.Args, &a); err != nil {
			return nil, err
		}
		return nil, b.AttachRecording(c, a.ID, a.Rec)
	}
	return nil, fmt.Errorf("%w: no block %q", ErrNeedsNewer, m.Block)
}

// blockRoutes: the routes of Ringtrail's for a connection that the blocks use (by their first
// part): a program's calls reach those only, never the connect service's own (its events).
var blockRoutes = map[string]bool{"asset": true, "calendar": true, "documents": true, "email": true,
	"emails": true, "files": true, "folders": true, "lead": true, "notify": true, "records": true,
	"store": true, "task": true, "team": true, "teams": true, "visit": true, "visits": true}

func routeOK(method, sub string) error {
	switch method {
	case http.MethodGet, http.MethodPost, http.MethodPut, http.MethodPatch, http.MethodDelete:
	default:
		return fmt.Errorf("%w: method %s", ErrNotAllowed, method)
	}
	path, _, _ := strings.Cut(sub, "?")
	first, _, _ := strings.Cut(strings.TrimPrefix(path, "/"), "/")
	if !strings.HasPrefix(path, "/") || strings.Contains(path, "..") || strings.Contains(path, "//") || encodedStep(path) ||
		strings.ContainsAny(sub, "#\\\r\n") || !blockRoutes[first] {
		return fmt.Errorf("%w: route %s", ErrNotAllowed, cutLine(path, 60))
	}
	return nil
}

// encodedStep: an escaped dot, slash or backslash in a route's path, which no route has (ids are
// escaped, and have none).
func encodedStep(path string) bool {
	l := strings.ToLower(path)
	return strings.Contains(l, "%2e") || strings.Contains(l, "%2f") || strings.Contains(l, "%5c")
}

// --- the steps, for the engine ---

func (p *Program) RecordingLink(c *Ctx, ref string) (string, error) {
	var r linkResult
	err := p.Step(c, StepLink, linkArgs{Ref: ref}, &r)
	return r.URL, err
}

func (p *Program) Check(c *Ctx) (bool, string) {
	var r checkResult
	if err := p.Step(c, StepCheck, nil, &r); err != nil {
		return false, "the extension couldn't test: " + err.Error()
	}
	return r.OK, r.Msg
}

func (p *Program) Receive(c *Ctx, in *Incoming) Page {
	var pg Page
	if err := p.Step(c, StepReceive, in, &pg); err != nil {
		if in.Delayed {
			return Page{Status: http.StatusServiceUnavailable}
		}
		return Page{Status: http.StatusBadGateway, Text: "the extension couldn't answer: try again"}
	}
	return pg
}

func (p *Program) Tick(c *Ctx) error { return p.Step(c, StepTick, nil, nil) }

func (p *Program) Scheduled(c *Ctx, name string) error {
	return p.Step(c, StepScheduled, scheduledArgs{Name: name}, nil)
}

func (p *Program) Event(c *Ctx, e *OutEvent) error { return p.Step(c, StepEvent, e, nil) }

func (p *Program) Poll(c *Ctx, since, until time.Time) ([]map[string]any, error) {
	var r pollResult
	err := p.Step(c, StepPoll, pollArgs{Since: since, Until: until}, &r)
	return r.Items, err
}

func (p *Program) Render(c *Ctx) View {
	var r renderResult
	if err := p.Step(c, StepRender, nil, &r); err != nil {
		return View{Err: err}
	}
	return View{Pieces: r.Pieces, Err: decodeErr(r.Err)}
}

func (p *Program) Act(c *Ctx, action string, in map[string]string) Result {
	var r Result
	if err := p.Step(c, StepAct, actArgs{Action: action, In: in}, &r); err != nil {
		return Result{Message: "the extension couldn't do it: " + err.Error()}
	}
	return r
}
