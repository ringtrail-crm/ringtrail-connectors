package main

import (
	"errors"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connecttest"
)

// MyOperator's program against a stand-in for its Call APIs that answers as the API reference
// shows (documenter.getpostman.com/view/38426694/2sAXqy3evq, Call Apis): HTTP 200 even for a
// refusal, the status field saying which (made-up tokens and file names).

// standIn answers one request to developers.myoperator.co. The connect service adds the token
// (?token=, the manifest's outbound.auth) before it gets here; with no token set, nothing is sent.
func standIn(t *testing.T, recordingHost string, calls *int) func(connect.Out) (*connect.Resp, error) {
	return func(o connect.Out) (*connect.Resp, error) {
		u, err := url.Parse(o.URL)
		if err != nil || u.Scheme != "https" || u.Host != "developers.myoperator.co" {
			t.Errorf("a request to %s: only MyOperator's API is asked", o.URL)
			return nil, connect.NoRetry("not MyOperator's API")
		}
		if calls != nil {
			*calls++
		}
		q := u.Query()
		body := func(s string) (*connect.Resp, error) {
			return &connect.Resp{Status: http.StatusOK, Header: http.Header{"Content-Type": {"application/json"}}, Body: []byte(s)}, nil
		}
		switch {
		case q.Get("token") != "tok":
			return body(`{"status":"error","code":404,"message":"not authorized request, please verify the token"}`)
		case u.Path == "/filters":
			return body(`{"status":"success","code":200,"filters":[{"id":"1","name":"Source of logs","parent_id":"0"}]}`)
		case u.Path != "/recordings/link":
			return &connect.Resp{Status: http.StatusNotFound}, nil
		case q.Get("file") == "missing.mp3":
			return body(`{"status":"error","code":404,"message":"no voice file found"}`)
		case q.Get("file") == "missing-400.mp3": // as the reference's example labels it
			r, _ := body(`{"status":"error","code":404,"message":"no voice file found"}`)
			r.Status = http.StatusBadRequest
			return r, nil
		}
		return body(`{"status":"success","code":200,"url":"` + recordingHost + `/co1/` + q.Get("file") + `"}`)
	}
}

// backend is the pretend Ringtrail with the connection's API token: the connect service puts it in
// ?token= on MyOperator's host (outbound.auth), and refuses to send without it.
func backend(t *testing.T, apiToken string, calls *int) *connecttest.Backend {
	b := connecttest.New()
	b.Settings = map[string]string{"webhook_key": "wk", "api_token": apiToken}
	answer := standIn(t, "https://rec.example.net", calls)
	b.Hosts = func(o connect.Out) (*connect.Resp, error) {
		if apiToken == "" {
			return nil, connect.ErrNoCredentials
		}
		u, _ := url.Parse(o.URL)
		q := u.Query()
		q.Set("token", apiToken)
		u.RawQuery = q.Encode()
		o.URL = u.String()
		return answer(o)
	}
	return b
}

func TestRecordingLink(t *testing.T) {
	var calls int
	var mo myOperator
	link, err := mo.RecordingLink(backend(t, "tok", &calls).Ctx(), "abc123.mp3")
	if err != nil || link != "https://rec.example.net/co1/abc123.mp3" {
		t.Fatalf("link: %q %v", link, err)
	}
	for _, missing := range []string{"missing.mp3", "missing-400.mp3"} {
		_, err := mo.RecordingLink(backend(t, "tok", &calls).Ctx(), missing)
		if err == nil || errors.Is(err, connect.ErrNoRetry) || !strings.Contains(err.Error(), "no voice file found") {
			t.Fatalf("%s: a recording that isn't there yet is tried again later: %v", missing, err)
		}
	}
	if _, err := mo.RecordingLink(backend(t, "wrong", &calls).Ctx(), "abc123.mp3"); !errors.Is(err, connect.ErrNoRetry) {
		t.Fatalf("a refused token isn't tried again: %v", err)
	}
	calls = 0
	for _, bad := range []string{"../etc/passwd", "a/b.mp3", "", "x?token=1"} {
		if _, err := mo.RecordingLink(backend(t, "tok", &calls).Ctx(), bad); !errors.Is(err, connect.ErrNoRetry) {
			t.Errorf("%q isn't a file name: %v", bad, err)
		}
	}
	if calls != 0 {
		t.Fatalf("asked MyOperator about %d names that aren't file names", calls)
	}
}

func TestWithoutItsToken(t *testing.T) {
	var mo myOperator
	if _, err := mo.RecordingLink(backend(t, "", nil).Ctx(), "abc123.mp3"); !errors.Is(err, connect.ErrNoCredentials) {
		t.Fatalf("no token: %v", err)
	}
	if ok, msg := mo.Check(backend(t, "", nil).Ctx()); !ok || !strings.Contains(msg, "without their recordings") {
		t.Fatalf("Test connection without a token: %v %q", ok, msg)
	}
}

func TestTestConnection(t *testing.T) {
	var mo myOperator
	if ok, msg := mo.Check(backend(t, "tok", nil).Ctx()); !ok || !strings.Contains(msg, "works") {
		t.Fatalf("a good token: %v %q", ok, msg)
	}
	if ok, msg := mo.Check(backend(t, "nope", nil).Ctx()); ok || !strings.Contains(msg, "refused the API token") {
		t.Fatalf("HTTP 200 with a refusal is a refusal: %v %q", ok, msg)
	}
	b := connecttest.New()
	b.Settings = map[string]string{"api_token": "tok"}
	b.Hosts = func(connect.Out) (*connect.Resp, error) { return &connect.Resp{Status: http.StatusBadGateway}, nil }
	if ok, msg := mo.Check(b.Ctx()); ok || !strings.Contains(msg, "HTTP 502") {
		t.Fatalf("MyOperator down: %v %q", ok, msg)
	}
}

// Its manifest lists the steps its code takes, and the token stays the connect service's: the
// program never sees it (no expose:), and it goes to MyOperator's API host only.
func TestManifest(t *testing.T) {
	b, err := os.ReadFile("connector.yml")
	if err != nil {
		t.Fatal(err)
	}
	if got := connect.StepsOf(myOperator{}); !slices.Equal(got, []string{connect.StepLink, connect.StepCheck}) {
		t.Fatalf("its code takes %v", got)
	}
	m := string(b)
	for _, want := range []string{"  steps: [link, check]\n", "{hosts: [developers.myoperator.co], query: {token: \"{api_token}\"}}"} {
		if !strings.Contains(m, want) {
			t.Errorf("connector.yml doesn't say %q", want)
		}
	}
	if strings.Contains(m, "expose:") {
		t.Error("no setting of MyOperator's needs exposing to its program")
	}
}
