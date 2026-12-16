package connect

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"sync"
	"time"
)

// Serve runs code as an extension's program: its main is
//
//	func main() { connect.Serve(myConnector{}) }
//
// It takes the steps the connect service asks for, each in its own goroutine with its time limit,
// and sends its blocks back to the connect service, which does them for the step's connection with
// that connection's manifest and limits. It returns when the connect service closes its stdin (the
// program should then exit) and never returns otherwise; code that doesn't pass CheckCode stops
// it at once with the reason on stderr.
func Serve(code any) {
	if err := CheckCode(code); err != nil {
		fmt.Fprintln(os.Stderr, "connect: this code can't run:", err)
		os.Exit(2)
	}
	out := os.Stdout
	os.Stdout = os.Stderr // what the code prints goes to the log, never into the protocol
	if err := serve(code, os.Stdin, out); err != nil && !errors.Is(err, io.EOF) {
		fmt.Fprintln(os.Stderr, "connect:", err)
		os.Exit(1)
	}
}

// server is a program's side of the protocol.
type server struct {
	code any
	wmu  sync.Mutex
	w    *bufio.Writer

	mu      sync.Mutex
	next    int64
	waiting map[int64]chan *message // block id -> its answer
	running map[int64]context.CancelFunc
	blocks  map[string]bool // what the host offers (nil: it said nothing, Blocks076)
}

// can: the host offers block.
func (s *server) can(block string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.blocks == nil {
		return slices.Contains(Blocks076, block)
	}
	return s.blocks[block]
}

func serve(code any, in io.Reader, out io.Writer) error {
	s := &server{code: code, w: bufio.NewWriter(out), waiting: map[int64]chan *message{}, running: map[int64]context.CancelFunc{}}
	hello := &message{T: "hello", Protocol: Protocol, SDK: SDKVersion, Steps: StepsOf(code)}
	if t, ok := code.(Ticker); ok {
		hello.Every = t.Every().String()
	}
	if err := s.send(hello); err != nil {
		return err
	}
	r := bufio.NewReaderSize(in, 64<<10)
	for {
		line, err := readLine(r)
		if err != nil {
			s.stopAll()
			return err
		}
		var m message
		if err := json.Unmarshal(line, &m); err != nil {
			return fmt.Errorf("a message that isn't one: %w", err)
		}
		switch m.T {
		case "blocks":
			offered := map[string]bool{}
			for _, b := range m.Blocks {
				offered[b] = true
			}
			s.mu.Lock()
			s.blocks = offered
			s.mu.Unlock()
		case "step":
			s.start(&m)
		case "answer":
			s.mu.Lock()
			ch := s.waiting[m.ID]
			delete(s.waiting, m.ID)
			s.mu.Unlock()
			if ch != nil {
				ch <- &m
			}
		case "cancel":
			s.mu.Lock()
			cancel := s.running[m.ID]
			s.mu.Unlock()
			if cancel != nil {
				cancel()
			}
		}
	}
}

// readLine reads one message, refusing one past maxLine.
func readLine(r *bufio.Reader) ([]byte, error) {
	var line []byte
	for {
		part, isPrefix, err := r.ReadLine()
		if err != nil {
			return nil, err
		}
		line = append(line, part...)
		if len(line) > maxLine {
			return nil, errors.New("a message over 32 MB")
		}
		if !isPrefix {
			return line, nil
		}
	}
}

func (s *server) send(m *message) error {
	b, err := json.Marshal(m)
	if err != nil {
		return err
	}
	s.wmu.Lock()
	defer s.wmu.Unlock()
	if _, err := s.w.Write(append(b, '\n')); err != nil {
		return err
	}
	return s.w.Flush()
}

func (s *server) stopAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, cancel := range s.running {
		cancel()
	}
	for id, ch := range s.waiting {
		ch <- &message{T: "answer", ID: id, Err: &wireError{Msg: "the connect service went away"}}
		delete(s.waiting, id)
	}
}

// start takes one step in its own goroutine.
func (s *server) start(m *message) {
	ctx, cancel := context.Background(), context.CancelFunc(func() {})
	if m.Deadline != nil {
		ctx, cancel = context.WithDeadline(ctx, *m.Deadline)
	} else {
		ctx, cancel = context.WithCancel(ctx)
	}
	s.mu.Lock()
	s.running[m.ID] = cancel
	s.mu.Unlock()
	go func() {
		defer func() {
			s.mu.Lock()
			delete(s.running, m.ID)
			s.mu.Unlock()
			cancel()
		}()
		b := &remote{s: s, call: m.ID, conn: stepConn{}, started: time.Now()}
		if m.Conn != nil {
			b.conn = *m.Conn
		}
		if m.Now != nil {
			b.now = *m.Now
		}
		res, err := s.take(NewCtx(ctx, b), m)
		done := &message{T: "done", ID: m.ID, Err: encodeErr(err)}
		if err == nil && res != nil {
			raw, merr := json.Marshal(res)
			if merr != nil {
				done.Err = encodeErr(merr)
			} else {
				done.Result = raw
			}
		}
		_ = s.send(done)
	}()
}

// take runs one step of the code: a panic fails the step, not the program.
func (s *server) take(c *Ctx, m *message) (res any, err error) {
	defer func() {
		if p := recover(); p != nil {
			fmt.Fprintf(os.Stderr, "connect: step %s stopped: %v\n", m.Step, p)
			res, err = nil, errors.New("its code stopped unexpectedly")
		}
	}()
	no := fmt.Errorf("%w: this program doesn't take the %s step", ErrNoRetry, m.Step)
	switch m.Step {
	case StepLink:
		l, ok := s.code.(RecordingLinker)
		if !ok {
			return nil, no
		}
		var a linkArgs
		if err := json.Unmarshal(m.Args, &a); err != nil {
			return nil, err
		}
		u, err := l.RecordingLink(c, a.Ref)
		return linkResult{URL: u}, err
	case StepCheck:
		ck, ok := s.code.(Checker)
		if !ok {
			return nil, no
		}
		okk, msg := ck.Check(c)
		return checkResult{OK: okk, Msg: msg}, nil
	case StepReceive:
		rc, ok := s.code.(Receiver)
		if !ok {
			return nil, no
		}
		var in Incoming
		if err := json.Unmarshal(m.Args, &in); err != nil {
			return nil, err
		}
		return rc.Receive(c, &in), nil
	case StepTick:
		t, ok := s.code.(Ticker)
		if !ok {
			return nil, no
		}
		return nil, t.Tick(c)
	case StepScheduled:
		sc, ok := s.code.(Scheduler)
		if !ok {
			return nil, no
		}
		var a scheduledArgs
		if err := json.Unmarshal(m.Args, &a); err != nil {
			return nil, err
		}
		return nil, sc.Scheduled(c, a.Name)
	case StepEvent:
		l, ok := s.code.(Listener)
		if !ok {
			return nil, no
		}
		var e OutEvent
		if err := json.Unmarshal(m.Args, &e); err != nil {
			return nil, err
		}
		return nil, l.Event(c, &e)
	case StepPoll:
		p, ok := s.code.(Poller)
		if !ok {
			return nil, no
		}
		var a pollArgs
		if err := json.Unmarshal(m.Args, &a); err != nil {
			return nil, err
		}
		items, err := p.Poll(c, a.Since, a.Until)
		return pollResult{Items: items}, err
	case StepRender:
		r, ok := s.code.(Renderer)
		if !ok {
			return nil, no
		}
		v := r.Render(c)
		return renderResult{Pieces: v.Pieces, Err: encodeErr(v.Err)}, nil
	case StepAct:
		a, ok := s.code.(Actor)
		if !ok {
			return nil, no
		}
		var in actArgs
		if err := json.Unmarshal(m.Args, &in); err != nil {
			return nil, err
		}
		return a.Act(c, in.Action, in.In), nil
	}
	return nil, fmt.Errorf("%w: no step %q (an older SDK: rebuild it)", ErrNoRetry, m.Step)
}

// block sends one block for call and waits for its answer (or the step's end).
func (s *server) block(ctx context.Context, call int64, name string, args, out any) error {
	if !s.can(name) {
		return fmt.Errorf("%w: this one doesn't offer the block %q", ErrNeedsNewer, name)
	}
	raw, err := json.Marshal(args)
	if err != nil {
		return err
	}
	ch := make(chan *message, 1)
	s.mu.Lock()
	s.next++
	id := s.next
	s.waiting[id] = ch
	s.mu.Unlock()
	if err := s.send(&message{T: "block", ID: id, Call: call, Block: name, Args: raw}); err != nil {
		s.mu.Lock()
		delete(s.waiting, id)
		s.mu.Unlock()
		return err
	}
	select {
	case a := <-ch:
		if a.Err != nil {
			return decodeErr(a.Err)
		}
		if out != nil && len(a.Result) > 0 {
			return json.Unmarshal(a.Result, out)
		}
		return nil
	case <-ctx.Done():
		s.mu.Lock()
		delete(s.waiting, id)
		s.mu.Unlock()
		return ctx.Err()
	}
}

// remote is a step's Backend in a program: the connect service, for the step's connection.
type remote struct {
	s       *server
	call    int64
	conn    stepConn
	now     time.Time // the connect service's clock when the step began
	started time.Time
}

func (b *remote) Call(ctx context.Context, method, sub, ct string, body []byte, max int64) (int, []byte, error) {
	var r callResult
	err := b.s.block(ctx, b.call, blockCall, callArgs{Method: method, Sub: sub, CT: ct, Body: body, Max: max}, &r)
	return r.Status, r.Body, err
}

func (b *remote) Do(ctx context.Context, o Out) (*Resp, error) {
	var r Resp
	if err := b.s.block(ctx, b.call, blockDo, o, &r); err != nil {
		return nil, err
	}
	return &r, nil
}

// Can: the connect service offers block.
func (b *remote) Can(block string) bool { return b.s.can(block) }

func (b *remote) Connection() string        { return b.conn.ID }
func (b *remote) Setting(key string) string { return b.conn.Settings[key] }
func (b *remote) Address() string           { return b.conn.Address }

// Now is the connect service's clock (its tests set it), moved on by the time the step has taken.
func (b *remote) Now() time.Time {
	if b.now.IsZero() {
		return time.Now()
	}
	return b.now.Add(time.Since(b.started))
}

func (b *remote) Log(msg string, args ...any) {
	raw, _ := json.Marshal(logArgs(args))
	_ = b.s.send(&message{T: "log", Call: b.call, Msg: msg, Args: raw})
}

// logArgs: a log line's key-value pairs as JSON can carry them (an error as its words).
func logArgs(args []any) []any {
	out := make([]any, len(args))
	for i, a := range args {
		switch v := a.(type) {
		case error:
			out[i] = v.Error()
		case fmt.Stringer:
			out[i] = v.String()
		default:
			out[i] = a
		}
	}
	return out
}

func (b *remote) Schedule(name string, now time.Time) (time.Time, string) {
	var r scheduleResult
	if err := b.s.block(context.Background(), b.call, blockSchedule, scheduleArgs{Name: name, Now: now}, &r); err != nil {
		return time.Time{}, ""
	}
	return r.Next, r.When
}

func (b *remote) AttachRecording(ctx context.Context, id, rec string) error {
	return b.s.block(ctx, b.call, blockRecord, recordArgs{ID: id, Rec: rec}, nil)
}
