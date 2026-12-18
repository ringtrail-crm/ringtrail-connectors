package main

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connecttest"
)

// asked is one request to the records block, as Ringtrail got it.
type asked struct {
	Method, Sub string
	Body        map[string]any
}

// records: the pretend Ringtrail of connecttest, answering the records block's routes too (which it
// leaves to a server) with answer, and keeping what was asked.
type records struct {
	*connecttest.Backend
	answer func() (int, any)
	asked  []asked
}

func (r *records) Call(ctx context.Context, method, sub, ct string, body []byte, max int64) (int, []byte, error) {
	if !strings.HasPrefix(sub, "/records/") {
		return r.Backend.Call(ctx, method, sub, ct, body, max)
	}
	a := asked{Method: method, Sub: sub}
	_ = json.Unmarshal(body, &a.Body)
	r.asked = append(r.asked, a)
	status, v := r.answer()
	b, _ := json.Marshal(v)
	return status, b, nil
}

func TestReceive(t *testing.T) {
	r := &records{Backend: &connecttest.Backend{Settings: map[string]string{"signing_secret": "s3cret"}}}
	c := connect.NewCtx(context.Background(), r)
	in := func(body string) connect.Page {
		return recordsInbox{}.Receive(c, &connect.Incoming{Method: http.MethodPost, ContentType: "application/json", Body: []byte(body)})
	}
	r.answer = func() (int, any) { return 200, map[string]any{"id": "L9", "status": "created"} }
	p := in(`{"lead": {"name": "Priya Sen", "phone": "+91 98765 43210", "key": "web-77"}}`)
	if p.Status != 200 || p.Text != `{"id":"L9","ok":true,"status":"created"}` {
		t.Errorf("lead: %+v", p)
	}
	if got := r.asked[0]; got.Method != http.MethodPost || got.Sub != "/records/lead" || got.Body["key"] != "web-77" || got.Body["name"] != "Priya Sen" {
		t.Errorf("lead asked: %+v", got)
	}

	// With an id: a change to that record, the id not among its fields.
	r.answer = func() (int, any) { return 200, map[string]any{"id": "L9", "status": "updated"} }
	if p := in(`{"lead": {"id": "L9", "status": "In Process"}}`); p.Status != 200 || !strings.Contains(p.Text, `"status":"updated"`) {
		t.Errorf("a change: %+v", p)
	}
	if got := r.asked[1]; got.Method != http.MethodPatch || got.Sub != "/records/lead/L9" || got.Body["id"] != nil || got.Body["status"] != "In Process" {
		t.Errorf("change asked: %+v", got)
	}
	r.answer = func() (int, any) { return 200, map[string]any{"id": "C4", "status": "created"} }
	if p := in(`{"call": {"key": "c-1", "number": "+91 98765 43210", "direction": "inbound"}}`); p.Status != 200 || r.asked[2].Sub != "/records/call" {
		t.Errorf("a call: %+v %+v", p, r.asked[2])
	}
	r.answer = func() (int, any) { return 200, map[string]any{"id": "N1", "status": "created"} }
	if p := in(`{"note": {"lead_id": "L9", "text": "Called back"}}`); p.Status != 200 || r.asked[3].Sub != "/records/note" {
		t.Errorf("a note: %+v %+v", p, r.asked[3])
	}
	// A blocked number: filed as rejected, not ok.
	r.answer = func() (int, any) { return 200, map[string]any{"id": "", "status": "rejected"} }
	if p := in(`{"lead": {"name": "x", "phone": "+919876543210"}}`); p.Status != 200 || !strings.Contains(p.Text, `"ok":false`) {
		t.Errorf("rejected: %+v", p)
	}

	// Not one record of a type it takes: refused before anything is asked.
	n := len(r.asked)
	for _, body := range []string{`{"deal": {"name": "x"}}`, `{"lead": {}, "call": {}}`, `{"lead": "x"}`, `{"lead": null}`, `[]`, `not json`} {
		if p := in(body); p.Status != 400 || !strings.Contains(p.Text, `"ok":false`) {
			t.Errorf("%s: %+v", body, p)
		}
	}
	if len(r.asked) != n {
		t.Errorf("asked for a message it refused: %+v", r.asked[n:])
	}

	// What Ringtrail says, said back: refused (and a chain stopped) 422, not now 429, else 503.
	for _, c := range []struct {
		status int
		answer map[string]any
		want   int
		says   string
	}{
		{422, map[string]any{"error": "a lead needs a phone number or an email"}, 422, "phone number"},
		{403, map[string]any{"error": "this connector didn't ask for deals.write"}, 422, "deals.write"},
		{422, map[string]any{"error": connect.ErrChain.Error() + ": hop 4; at most 3"}, 422, "chain"},
		{429, map[string]any{"error": "today's 1000 changes under leads.write are used", "paused_until": "2026-12-13T00:00:00+05:30"}, 429, "1000 changes"},
		{500, map[string]any{"error": "the CRM is down"}, 503, "try again in a minute"},
	} {
		r.answer = func() (int, any) { return c.status, c.answer }
		if p := in(`{"lead": {"name": "x", "phone": "+919876543210"}}`); p.Status != c.want || !strings.Contains(p.Text, c.says) {
			t.Errorf("Ringtrail answered %d: %+v", c.status, p)
		}
	}
}

func TestEvent(t *testing.T) {
	var sent []connect.Out
	status := 200
	b := &connecttest.Backend{Settings: map[string]string{"signing_secret": "s3cret"},
		Clock: func() time.Time { return time.Date(2026, 12, 12, 6, 0, 5, 0, time.UTC) },
		Hosts: func(o connect.Out) (*connect.Resp, error) {
			sent = append(sent, o)
			return &connect.Resp{Status: status}, nil
		}}
	ev := &connect.OutEvent{ID: 41, Type: "lead.updated", At: time.Date(2026, 12, 12, 6, 0, 0, 0, time.UTC),
		Record: map[string]any{"id": "L1", "status": "In Process"}, Changed: []string{"status"}}

	// No address: only counted.
	if err := (recordsInbox{}).Event(b.Ctx(), ev); err != nil || len(sent) != 0 {
		t.Fatalf("no address: %v, sent %+v", err, sent)
	}
	b.Settings["back_url"] = "https://crm.example.in/rt"
	if err := (recordsInbox{}).Event(b.Ctx(), ev); err != nil || len(sent) != 1 {
		t.Fatalf("sent: %v %+v", err, sent)
	}
	o := sent[0]
	var got map[string]any
	if o.Method != http.MethodPost || o.URL != "https://crm.example.in/rt" || o.MaxBytes != 4<<10 || json.Unmarshal(o.Body, &got) != nil ||
		got["v"] != 1.0 || got["event"] != "lead.updated" || got["id"] != "evt_41" || got["at"] != "2026-12-12T06:00:00Z" ||
		got["record"].(map[string]any)["status"] != "In Process" || got["changed"].([]any)[0] != "status" {
		t.Errorf("sent %+v: %s", o, o.Body)
	}
	// Signed as messages coming in are: HMAC-SHA256 of the Unix time, a dot and the body.
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write([]byte("1797055205." + string(o.Body)))
	if o.Header.Get("X-Ringtrail-Timestamp") != "1797055205" || o.Header.Get("X-Ringtrail-Signature") != hex.EncodeToString(mac.Sum(nil)) ||
		o.Header.Get("Ringtrail-Event") != "evt_41" || o.Header.Get("Content-Type") != "application/json" {
		t.Errorf("headers: %v", o.Header)
	}

	// A deleted lead: the record is its id.
	del := &connect.OutEvent{ID: 42, Type: "lead.deleted", At: ev.At, Record: map[string]any{"id": "L1"}}
	if err := (recordsInbox{}).Event(b.Ctx(), del); err != nil || !strings.Contains(string(sent[1].Body), `"event":"lead.deleted"`) {
		t.Errorf("deleted: %v %s", err, sent[1].Body)
	}

	// Their system says no: an error, tried again later.
	status = 502
	if err := (recordsInbox{}).Event(b.Ctx(), ev); err == nil || err.Error() != "your system answered 502" {
		t.Errorf("a 502: %v", err)
	}
}

// Its signing secret is exposed to the program (expose: program): a server gives its value, not a
// reference, so the signature is made with the secret itself.
func TestSigningSecretIsExposed(t *testing.T) {
	var sent []connect.Out
	b := &connecttest.Backend{Settings: map[string]string{"signing_secret": "s3cret", "back_url": "https://crm.example.in/rt"},
		Secrets: nil, // signing_secret says expose: program, so it isn't one of these
		Hosts: func(o connect.Out) (*connect.Resp, error) {
			sent = append(sent, o)
			return &connect.Resp{Status: 204}, nil
		}}
	if err := (recordsInbox{}).Event(b.Ctx(), &connect.OutEvent{ID: 1, Type: "lead.updated"}); err != nil || len(sent) != 1 {
		t.Fatalf("%v %+v", err, sent)
	}
	mac := hmac.New(sha256.New, []byte("s3cret"))
	mac.Write([]byte(sent[0].Header.Get("X-Ringtrail-Timestamp") + "." + string(sent[0].Body)))
	if sent[0].Header.Get("X-Ringtrail-Signature") != hex.EncodeToString(mac.Sum(nil)) {
		t.Error("not signed with the secret's value")
	}
	// Were it a reference (a secret not exposed), the signature would be the reference's: wrong.
	b.Secrets = []string{"signing_secret"}
	if err := (recordsInbox{}).Event(b.Ctx(), &connect.OutEvent{ID: 2, Type: "lead.updated"}); err != nil {
		t.Fatal(err)
	}
	mac = hmac.New(sha256.New, []byte("s3cret"))
	mac.Write([]byte(sent[1].Header.Get("X-Ringtrail-Timestamp") + "." + string(sent[1].Body)))
	if sent[1].Header.Get("X-Ringtrail-Signature") == hex.EncodeToString(mac.Sum(nil)) {
		t.Error("signed with a reference's value: expose: program is what makes it right")
	}
}
