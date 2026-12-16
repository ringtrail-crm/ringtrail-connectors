package connecttest

import (
	"errors"
	"net/http"
	"testing"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

func TestConformance(t *testing.T) {
	Conformance(t, func(_ *testing.T, clock func() time.Time) connect.Backend { return ConformanceWorld(clock) })
}

// The defaults: two people, both in the audience; what was sent and given is there to read.
func TestDefaults(t *testing.T) {
	var b Backend
	b.Clock = func() time.Time { return ConformanceStart }
	c := b.Ctx()
	if n, err := c.NotifyAll(connect.Notice{Title: "Hi"}); err != nil || n != 2 {
		t.Fatalf("everyone: %d %v", n, err)
	}
	if s := b.Notices(); len(s) != 1 || len(s[0].To) != 2 || s[0].Title != "Hi" {
		t.Errorf("notices: %+v", s)
	}
	r, err := c.AddTask(connect.TaskIn{To: "u2", Name: "Look", Key: "k"})
	if err != nil {
		t.Fatal(err)
	}
	b.Done(r.ID)
	if r2, _ := c.AddTask(connect.TaskIn{To: "u2", Name: "Look", Key: "k"}); r2.ID == r.ID || r2.Existing {
		t.Errorf("its task done: a new one: %+v", r2)
	}
	if len(b.Tasks()) != 2 || b.Connection() != "c_test" {
		t.Errorf("tasks: %+v", b.Tasks())
	}
	if _, _, err := c.Get("https://example.in/", 1<<10); err == nil {
		t.Error("nothing goes out unless Hosts says")
	}
	b.Hosts = func(o connect.Out) (*connect.Resp, error) { return &connect.Resp{Status: 200, Body: []byte("ok")}, nil }
	if st, body, err := c.Get("https://example.in/", 1<<10); err != nil || st != 200 || string(body) != "ok" {
		t.Errorf("Hosts: %d %s %v", st, body, err)
	}
	b.Scopes = []string{"notify.send"}
	if _, err := c.Team(); !errors.Is(err, connect.ErrRefused) {
		t.Errorf("a scope it didn't ask for: %v", err)
	}
	c.Log("done", "n", 2)
	if l := b.Logs(); len(l) != 1 || l[0] != "done n 2" {
		t.Errorf("logs: %q", l)
	}
	b.Blocks = []string{connect.BlockCall}
	if c.Can(connect.BlockDo) {
		t.Error("Blocks: what it offers")
	}
}

// A secret is a reference in what the code sees, and its value in what reaches Hosts.
func TestSecrets(t *testing.T) {
	var got connect.Out
	b := &Backend{Settings: map[string]string{"key": "k y", "name": "acme"}, Secrets: []string{"key"},
		Hosts: func(o connect.Out) (*connect.Resp, error) { got = o; return &connect.Resp{Status: 200}, nil }}
	c := b.Ctx()
	if c.Setting("key") != "{{secret:key}}" || c.Setting("name") != "acme" {
		t.Errorf("seen: %q %q", c.Setting("key"), c.Setting("name"))
	}
	if _, err := c.Do(connect.Out{URL: "https://api.example.in/x?k=" + c.Setting("key"),
		Header: http.Header{"Authorization": {"Bearer " + c.Setting("key")}}, Body: []byte(c.Setting("key"))}); err != nil {
		t.Fatal(err)
	}
	if got.URL != "https://api.example.in/x?k=k%20y" || got.Header.Get("Authorization") != "Bearer k y" || string(got.Body) != "k y" {
		t.Errorf("reached Hosts: %+v", got)
	}
}
