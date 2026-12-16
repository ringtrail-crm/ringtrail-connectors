package connect

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// syncBuffer: what the host wrote back to the program.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}
func (s *syncBuffer) lines() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return strings.Split(strings.TrimRight(s.b.String(), "\n"), "\n")
}
func (s *syncBuffer) reset() { s.mu.Lock(); s.b.Reset(); s.mu.Unlock() }

// hostSide: a Program as the host keeps one, with no process behind it.
func hostSide() (*Program, *syncBuffer) {
	out := &syncBuffer{}
	return &Program{cmd: &exec.Cmd{}, w: bufio.NewWriter(out), dones: map[int64]chan *message{},
		calls: map[int64]*Ctx{}, done: make(chan struct{})}, out
}

// The host's reading of a program's lines, attacked: whatever a line says, the host doesn't fall
// over, a block gets exactly one answer, and a step's answer reaches it at most once.
func FuzzProgramLine(f *testing.F) {
	for _, s := range []string{
		`{"t":"done","id":1,"result":{"ok":true}}`,
		`{"t":"done","id":1,"error":{"kind":"later","msg":"quiet","until":"2030-01-01T00:00:00Z"}}`,
		`{"t":"done","id":1,"error":{"kind":"refused","msg":"no"}}`,
		`{"t":"block","id":5,"call":1,"block":"call","args":{"method":"GET","sub":"/team"}}`,
		`{"t":"block","id":5,"call":1,"block":"call","args":{"method":"GET","sub":"/store/%2e%2e/x"}}`,
		`{"t":"block","id":6,"call":1,"block":"do","args":{"URL":"https://api.example.com/x"}}`,
		`{"t":"block","id":7,"call":1,"block":"schedule","args":{"name":"daily"}}`,
		`{"t":"block","id":8,"call":1,"block":"recording","args":{}}`,
		`{"t":"block","id":9,"call":2,"block":"call","args":null}`,
		`{"t":"block","id":9,"call":1,"block":"nope"}`,
		`{"t":"log","call":1,"msg":"hi","args":["a",1,"b"]}`,
		`{"t":"log","call":1,"msg":"x","args":{"not":"a list"}}`,
		`{"t":"hello","protocol":1,"steps":["tick"]}`,
		`{"t":"done","id":-1}`, `null`, `[]`, `"done"`, `{}`, `not json`,
	} {
		f.Add([]byte(s))
	}
	f.Fuzz(func(t *testing.T, line []byte) {
		p, out := hostSide()
		h := &fakeHost{id: "c_1", settings: map[string]string{}, store: map[string]string{}}
		ch := make(chan *message, 2)
		p.dones[1], p.calls[1] = ch, NewCtx(context.Background(), h)
		blocks := 0
		var m message
		parses := json.Unmarshal(line, &m) == nil
		if ok := p.handle(line, func(m *message) { blocks++; p.answer(m) }); ok != parses {
			t.Fatalf("handle %v, but it parses %v", ok, parses)
		}
		if blocks > 0 {
			l := out.lines()
			if len(l) != blocks {
				t.Fatalf("%d blocks, %d answers: %q", blocks, len(l), l)
			}
			for _, a := range l {
				var am message
				if err := json.Unmarshal([]byte(a), &am); err != nil || am.T != "answer" || am.ID != m.ID {
					t.Fatalf("an answer that isn't one: %q %v", a, err)
				}
			}
		}
		if len(ch) > 1 {
			t.Fatal("a step's answer came twice")
		}
		if len(ch) == 1 && (p.dones[1] != nil || p.calls[1] != nil) {
			t.Fatal("answered, and still running")
		}
	})
}

// A block acts for the step it names, with that step's connection, and only while it runs: one
// naming a step that isn't running (never was, or ended) is refused, and a route that would leave
// the connection's own is refused before any Backend sees it. Nothing reaches another
// connection's Backend in a step's name.
func TestProgramBlocksActForTheirOwnStep(t *testing.T) {
	p, out := hostSide()
	a := &fakeHost{id: "c_a", settings: map[string]string{}, store: map[string]string{"k": "A"}}
	b := &fakeHost{id: "c_b", settings: map[string]string{}, store: map[string]string{"k": "B"}}
	p.calls[1], p.calls[2] = NewCtx(context.Background(), a), NewCtx(context.Background(), b)
	p.dones[1], p.dones[2] = make(chan *message, 1), make(chan *message, 1)
	send := func(line string) *message {
		t.Helper()
		out.reset()
		if !p.handle([]byte(line), func(m *message) { p.answer(m) }) {
			t.Fatalf("not a message: %s", line)
		}
		var m message
		if err := json.Unmarshal([]byte(out.lines()[0]), &m); err != nil {
			t.Fatal(err)
		}
		return &m
	}
	block := func(call int, sub string) string {
		b, _ := json.Marshal(map[string]any{"t": "block", "id": 10, "call": call, "block": "call", "args": map[string]any{"method": "GET", "sub": sub}})
		return string(b)
	}
	body := func(m *message) string {
		var r callResult
		json.Unmarshal(m.Result, &r)
		return string(r.Body)
	}
	if m := send(block(1, "/store")); m.Err != nil || body(m) != `{"values":{"k":"A"}}` {
		t.Errorf("step 1's store: %+v %s", m.Err, body(m))
	}
	if m := send(block(2, "/store")); m.Err != nil || body(m) != `{"values":{"k":"B"}}` {
		t.Errorf("step 2's store: %+v %s", m.Err, body(m))
	}
	if strings.Join(a.calls, ",") != "GET /store" || strings.Join(b.calls, ",") != "GET /store" {
		t.Fatalf("each step's own connection: a %v, b %v", a.calls, b.calls)
	}
	for _, sub := range []string{"/../c_b/store", "/store/../../c_b/store", "/store/%2e%2e/c_b", "/store%2F..%2Fc_b", "/store/%5C..",
		"//store", "/v1/connect/c_b/store", "/config", "/store\\..\\x", "store", "/store#x"} {
		if m := send(block(1, sub)); m.Err == nil || m.Err.Kind != "not_allowed" {
			t.Errorf("%s: %+v", sub, m.Err)
		}
	}
	if len(a.calls) != 1 || len(b.calls) != 1 {
		t.Errorf("a refused route reached a Backend: a %v, b %v", a.calls, b.calls)
	}
	if m := send(block(9, "/store")); m.Err == nil || m.Err.Kind != "not_allowed" || !strings.Contains(m.Err.Msg, "its step is over") {
		t.Errorf("a step that never ran: %+v", m.Err)
	}
	p.handle([]byte(`{"t":"done","id":1}`), nil)
	if m := send(block(1, "/store")); m.Err == nil || !strings.Contains(m.Err.Msg, "its step is over") {
		t.Errorf("a step that ended: %+v", m.Err)
	}
	// Its answer came once; another for the same step goes nowhere.
	p.handle([]byte(`{"t":"done","id":1,"result":{"again":true}}`), nil)
	if len(p.dones) != 1 || p.dones[2] == nil {
		t.Errorf("running: %v", p.dones)
	}
	// A log line goes to its own step's log, never another's; one for no step, nowhere.
	p.handle([]byte(`{"t":"log","call":2,"msg":"for b","args":["k",1]}`), nil)
	p.handle([]byte(`{"t":"log","call":1,"msg":"for a, ended"}`), nil)
	if len(a.logs) != 0 || len(b.logs) != 1 || !strings.HasPrefix(b.logs[0], "for b") {
		t.Errorf("logs: a %v, b %v", a.logs, b.logs)
	}
}
