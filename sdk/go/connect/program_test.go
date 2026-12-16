package connect

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"
)

// The test binary is its own extension's program when RT_SDK_TEST_PROGRAM is set (TestMain).
func TestMain(m *testing.M) {
	if os.Getenv("RT_SDK_TEST_PROGRAM") == "1" {
		Serve(testCode{})
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// testCode takes every step, each doing what its test asks.
type testCode struct{}

func (testCode) Every() time.Duration { return 10 * time.Minute }

func (testCode) Tick(c *Ctx) error {
	switch c.Setting("do") {
	case "blocks":
		v, err := c.Load("k")
		if err != nil {
			return fmt.Errorf("load: %w", err)
		}
		if err := c.Save("k", v+"+"); err != nil {
			return fmt.Errorf("save: %w", err)
		}
		r, err := c.Do(Out{URL: "https://api.example.com/x"})
		if err != nil {
			return fmt.Errorf("do: %w", err)
		}
		c.Log("did", "status", r.Status, "body", string(r.Body), "env", os.Getenv("RT_SECRET"),
			"conn", c.Connection(), "address", c.Address(), "when", c.When("daily"), "year", c.Now().Year())
		return nil
	case "later":
		_, err := c.Team()
		return err
	case "events":
		_, _, err := c.Backend().Call(c, http.MethodGet, "/events?n=5", "", nil, 100)
		return err
	case "slow":
		<-c.Done()
		return c.Err()
	case "stuck":
		time.Sleep(time.Hour)
		return nil
	case "panic":
		panic("oops")
	case "late":
		go func() {
			time.Sleep(200 * time.Millisecond)
			_, err := c.Load("k")
			c.Log("late load", "err", err)
		}()
		return nil
	case "print":
		fmt.Println("hello from the program")
		return nil
	case "can":
		_, err := c.Do(Out{URL: "https://api.example.com/x"})
		c.Log("can", "do", c.Can(BlockDo), "call", c.Can(BlockCall), "err", err)
		return nil
	}
	return NoRetry("a key that won't work: %s", c.Setting("do"))
}

func (testCode) RecordingLink(c *Ctx, ref string) (string, error) {
	return "https://rec.example.com/" + ref, nil
}
func (testCode) Check(c *Ctx) (bool, string) { return c.Setting("key") == "good", "Acme" }
func (testCode) Receive(c *Ctx, in *Incoming) Page {
	return Page{Text: in.Method + " " + string(in.Body) + " " + in.Query.Get("q")}
}
func (testCode) Scheduled(c *Ctx, name string) error {
	if name == "bad" {
		return &LaterError{Until: time.Date(2030, 1, 1, 0, 0, 0, 0, time.UTC), Why: "quiet hours"}
	}
	return nil
}
func (testCode) Event(c *Ctx, e *OutEvent) error {
	if e.Type != "lead.created" || e.Lead["name"] != "Asha" {
		return fmt.Errorf("event %s %v", e.Type, e.Lead)
	}
	return nil
}
func (testCode) Poll(c *Ctx, since, until time.Time) ([]map[string]any, error) {
	return []map[string]any{{"since": since.Format(time.RFC3339), "until": until.Format(time.RFC3339)}}, nil
}
func (testCode) Render(c *Ctx) View {
	if c.Setting("broken") != "" {
		return View{Err: ErrRefused}
	}
	return View{Pieces: []Piece{{Text: "hi " + c.Setting("name")}}}
}
func (testCode) Act(c *Ctx, action string, in map[string]string) Result {
	return Result{OK: true, Message: action + ":" + in["n"]}
}

// fakeHost is a step's Backend on the host side: what the program's blocks reach.
type fakeHost struct {
	id       string
	settings map[string]string
	mu       sync.Mutex
	store    map[string]string
	calls    []string
	logs     []string
	team     int // the status /team answers
}

func (h *fakeHost) Call(ctx context.Context, method, sub, ct string, body []byte, max int64) (int, []byte, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.calls = append(h.calls, method+" "+sub)
	switch {
	case method == http.MethodGet && sub == "/store":
		return 200, []byte(`{"values":{"k":"` + h.store["k"] + `"}}`), nil
	case method == http.MethodPut && sub == "/store/k":
		h.store["k"] = strings.TrimSuffix(strings.TrimPrefix(string(body), `{"value":"`), `"}`)
		return 204, nil, nil
	case sub == "/team":
		return h.team, []byte(`{"error":"the day's notifications are used","paused_until":"2030-01-02T03:04:05Z"}`), nil
	}
	return 404, []byte(`{"error":"no such thing"}`), nil
}

func (h *fakeHost) Do(ctx context.Context, o Out) (*Resp, error) {
	if o.URL != "https://api.example.com/x" || o.Method != http.MethodGet {
		return nil, fmt.Errorf("%w: %s", ErrNotAllowed, o.URL)
	}
	return &Resp{Status: 200, Body: []byte("pong")}, nil
}
func (h *fakeHost) Connection() string                                    { return h.id }
func (h *fakeHost) Setting(key string) string                             { return h.settings[key] }
func (h *fakeHost) Settings() map[string]string                           { return h.settings }
func (h *fakeHost) Address() string                                       { return "https://crm.example.com/connect/" + h.id + "/s" }
func (h *fakeHost) Now() time.Time                                        { return time.Date(2031, 5, 1, 9, 0, 0, 0, time.UTC) }
func (h *fakeHost) AttachRecording(context.Context, string, string) error { return nil }
func (h *fakeHost) Schedule(name string, now time.Time) (time.Time, string) {
	if name == "daily" {
		return now.Add(time.Hour), "09:30, every day"
	}
	return time.Time{}, ""
}
func (h *fakeHost) Log(msg string, args ...any) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.logs = append(h.logs, msg+" "+fmt.Sprintf("%v", args))
}

func startTest(t *testing.T) (*Program, func() string) {
	t.Helper()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var stderr []string
	p, err := StartProgram(exe, ProgramOptions{Env: []string{"RT_SDK_TEST_PROGRAM=1"}, Grace: 300 * time.Millisecond,
		Stderr: func(l string) { mu.Lock(); stderr = append(stderr, l); mu.Unlock() }})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Stop)
	return p, func() string { mu.Lock(); defer mu.Unlock(); return strings.Join(stderr, "\n") }
}

func stepCtx(t *testing.T, h *fakeHost, d time.Duration) *Ctx {
	ctx, cancel := context.WithTimeout(context.Background(), d)
	t.Cleanup(cancel)
	if h.store == nil {
		h.store = map[string]string{}
	}
	return NewCtx(ctx, h)
}

func TestProgramHello(t *testing.T) {
	p, _ := startTest(t)
	if got := strings.Join(p.Steps(), ","); got != "link,check,receive,tick,scheduled,event,poll,render,act" {
		t.Errorf("steps %s", got)
	}
	if p.Every() != 10*time.Minute || p.SDK() != SDKVersion {
		t.Errorf("every %s, sdk %s", p.Every(), p.SDK())
	}
}

func TestProgramBlocks(t *testing.T) {
	t.Setenv("RT_SECRET", "the connect service's own")
	p, _ := startTest(t)
	h := &fakeHost{id: "c_1", settings: map[string]string{"do": "blocks"}, store: map[string]string{"k": "a"}}
	if err := p.Tick(stepCtx(t, h, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	if h.store["k"] != "a+" {
		t.Errorf("stored %q", h.store["k"])
	}
	want := "did [status 200 body pong env  conn c_1 address https://crm.example.com/connect/c_1/s when 09:30, every day year 2031]"
	if len(h.logs) != 1 || h.logs[0] != want {
		t.Errorf("logs %q", h.logs)
	}
}

func TestProgramErrorsCross(t *testing.T) {
	p, _ := startTest(t)
	// a block's: the service's 429 is a LaterError in the program, and back again
	h := &fakeHost{id: "c_1", settings: map[string]string{"do": "later"}, team: 429}
	var later *LaterError
	if err := p.Tick(stepCtx(t, h, 5*time.Second)); !errors.As(err, &later) || later.Until.Year() != 2030 || later.Why != "the day's notifications are used" {
		t.Errorf("later: %v", err)
	}
	h.team = 403
	if err := p.Tick(stepCtx(t, h, 5*time.Second)); !errors.Is(err, ErrRefused) {
		t.Errorf("refused: %v", err)
	}
	// a step's own
	h.settings["do"] = "nope"
	err := p.Tick(stepCtx(t, h, 5*time.Second))
	if !errors.Is(err, ErrNoRetry) || err.Error() != "a key that won't work: nope" {
		t.Errorf("no retry: %v", err)
	}
	if err := p.Scheduled(stepCtx(t, h, 5*time.Second), "bad"); !errors.As(err, &later) || later.Why != "quiet hours" {
		t.Errorf("scheduled: %v", err)
	}
}

func TestProgramRoutes(t *testing.T) {
	p, _ := startTest(t)
	h := &fakeHost{id: "c_1", settings: map[string]string{"do": "events"}}
	if err := p.Tick(stepCtx(t, h, 5*time.Second)); !errors.Is(err, ErrNotAllowed) {
		t.Errorf("events: %v", err)
	}
	if len(h.calls) != 0 {
		t.Errorf("reached %v", h.calls)
	}
	for _, sub := range []string{"/store", "/store/k", "/records/lead/1?x=1", "/files/F1"} {
		if err := routeOK(http.MethodGet, sub); err != nil {
			t.Errorf("%s: %v", sub, err)
		}
	}
	for _, sub := range []string{"/events", "/events/1", "store", "/store/../events", "//x", "/config", "/x#y", "/"} {
		if err := routeOK(http.MethodGet, sub); err == nil {
			t.Errorf("%s allowed", sub)
		}
	}
	if err := routeOK("TRACE", "/store"); err == nil {
		t.Error("TRACE allowed")
	}
}

func TestProgramDeadlines(t *testing.T) {
	p, _ := startTest(t)
	// told to stop, it stops
	h := &fakeHost{id: "c_1", settings: map[string]string{"do": "slow"}}
	if err := p.Tick(stepCtx(t, h, 200*time.Millisecond)); !errors.Is(err, context.DeadlineExceeded) {
		t.Errorf("slow: %v", err)
	}
	if p.Err() != nil {
		t.Fatalf("stopped: %v", p.Err())
	}
	// a step that won't stop has the program stopped
	h.settings["do"] = "stuck"
	if err := p.Tick(stepCtx(t, h, 200*time.Millisecond)); !errors.Is(err, context.DeadlineExceeded) || !errors.Is(err, ErrStuck) ||
		err.Error() != "its tick step didn't stop in time" {
		t.Errorf("stuck: %v", err)
	}
	select {
	case <-p.Done():
	case <-time.After(3 * time.Second):
		t.Fatal("still running")
	}
	if !p.Stuck() {
		t.Error("killed for a stuck step, it doesn't say so")
	}
	// a step running when it stopped ends with ErrProgramStopped
	p, _ = startTest(t)
	h.settings["do"] = "slow"
	done := make(chan error, 1)
	go func() { done <- p.Tick(stepCtx(t, h, 5*time.Second)) }()
	time.Sleep(200 * time.Millisecond)
	p.Kill()
	if err := <-done; !errors.Is(err, ErrProgramStopped) {
		t.Errorf("cut short: %v", err)
	}
	if err := p.Tick(stepCtx(t, h, time.Second)); !errors.Is(err, ErrProgramStopped) {
		t.Errorf("after: %v", err)
	}
}

// OnStep hears of each step, with its time and error; a program that ran out doesn't say Stuck.
func TestProgramOnStep(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	var mu sync.Mutex
	var got []string
	p, err := StartProgram(exe, ProgramOptions{Env: []string{"RT_SDK_TEST_PROGRAM=1"}, Grace: 300 * time.Millisecond,
		OnStep: func(c *Ctx, step string, took time.Duration, err error) {
			mu.Lock()
			defer mu.Unlock()
			got = append(got, fmt.Sprintf("%s %s %v %v", c.Connection(), step, took > 0 && took < 5*time.Second, err))
		}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(p.Stop)
	h := &fakeHost{id: "c_1", settings: map[string]string{"do": "print"}}
	_ = p.Tick(stepCtx(t, h, 5*time.Second))
	h.settings["do"] = "nope"
	_ = p.Tick(stepCtx(t, h, 5*time.Second))
	_ = p.Render(stepCtx(t, h, 5*time.Second))
	mu.Lock()
	defer mu.Unlock()
	want := []string{"c_1 tick true <nil>", "c_1 tick true a key that won't work: nope", "c_1 render true <nil>"}
	if !slices.Equal(got, want) {
		t.Errorf("OnStep:\n got %q\nwant %q", got, want)
	}
	if p.Stuck() {
		t.Error("stuck, without a stuck step")
	}
}

func TestProgramPanicsAndLateBlocks(t *testing.T) {
	p, stderr := startTest(t)
	h := &fakeHost{id: "c_1", settings: map[string]string{"do": "panic"}}
	if err := p.Tick(stepCtx(t, h, 5*time.Second)); err == nil || err.Error() != "its code stopped unexpectedly" {
		t.Errorf("panic: %v", err)
	}
	h.settings["do"] = "late"
	if err := p.Tick(stepCtx(t, h, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	time.Sleep(500 * time.Millisecond)
	if len(h.calls) != 0 {
		t.Errorf("a block after its step reached the host: %v", h.calls)
	}
	h.settings["do"] = "print"
	if err := p.Tick(stepCtx(t, h, 5*time.Second)); err != nil {
		t.Fatalf("print: %v", err)
	}
	time.Sleep(100 * time.Millisecond)
	if got := stderr(); !strings.Contains(got, "step tick stopped: oops") || !strings.Contains(got, "hello from the program") {
		t.Errorf("stderr %q", got)
	}
}

func TestProgramSteps(t *testing.T) {
	p, _ := startTest(t)
	h := &fakeHost{id: "c_1", settings: map[string]string{"key": "good", "name": "Asha"}}
	c := func() *Ctx { return stepCtx(t, h, 5*time.Second) }
	if u, err := p.RecordingLink(c(), "r1"); err != nil || u != "https://rec.example.com/r1" {
		t.Errorf("link %s %v", u, err)
	}
	if ok, msg := p.Check(c()); !ok || msg != "Acme" {
		t.Errorf("check %v %s", ok, msg)
	}
	in := &Incoming{Method: "POST", Body: []byte("x=1"), Query: map[string][]string{"q": {"y"}}}
	if pg := p.Receive(c(), in); pg.Text != "POST x=1 y" {
		t.Errorf("receive %+v", pg)
	}
	if err := p.Event(c(), &OutEvent{Type: "lead.created", Lead: map[string]any{"name": "Asha"}}); err != nil {
		t.Errorf("event %v", err)
	}
	since := time.Date(2031, 1, 1, 0, 0, 0, 0, time.UTC)
	if items, err := p.Poll(c(), since, since.Add(time.Hour)); err != nil || len(items) != 1 || items[0]["until"] != "2031-01-01T01:00:00Z" {
		t.Errorf("poll %v %v", items, err)
	}
	if v := p.Render(c()); v.Err != nil || len(v.Pieces) != 1 || v.Pieces[0].Text != "hi Asha" {
		t.Errorf("render %+v", v)
	}
	h.settings["broken"] = "1"
	if v := p.Render(c()); !errors.Is(v.Err, ErrRefused) {
		t.Errorf("render err %v", v.Err)
	}
	if r := p.Act(c(), "send", map[string]string{"n": "3"}); !r.OK || r.Message != "send:3" {
		t.Errorf("act %+v", r)
	}
}

func TestProgramNotServe(t *testing.T) {
	// a program that isn't one: no hello
	if _, err := StartProgram("/bin/cat", ProgramOptions{Hello: 300 * time.Millisecond}); err == nil {
		t.Error("cat started")
	}
	if _, err := StartProgram("/bin/true", ProgramOptions{Hello: time.Second}); err == nil {
		t.Error("true started")
	}
}

// The host says the blocks it offers after hello: one it doesn't fails at once, and Can says so
// first. A host before 0.1.77 says nothing: the 0.1.76 blocks.
func TestProgramBlocksOffered(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	p, err := StartProgram(exe, ProgramOptions{Env: []string{"RT_SDK_TEST_PROGRAM=1"}, Blocks: []string{BlockCall, BlockSchedule}})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Stop()
	h := &fakeHost{id: "c_1", settings: map[string]string{"do": "can"}}
	if err := p.Tick(stepCtx(t, h, 5*time.Second)); err != nil {
		t.Fatal(err)
	}
	want := `can [do false call true err needs a newer Ringtrail: this one doesn't offer the block "do"]`
	if len(h.logs) != 1 || h.logs[0] != want {
		t.Errorf("logs %q", h.logs)
	}
	old := &server{}
	if !old.can(BlockDo) || !old.can(BlockRecording) || old.can("files") {
		t.Error("a host that said nothing: the 0.1.76 blocks")
	}
	if c := NewCtx(t.Context(), h); !c.Can(BlockDo) || c.Can("files") {
		t.Error("a Backend without Can: the blocks this SDK names")
	}
}
