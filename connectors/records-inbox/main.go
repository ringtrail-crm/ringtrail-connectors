package main

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/ringtrail-crm/ringtrail-connectors/sdk/go/connect"
)

// Records inbox (connector.yml beside it): the customer's own system POSTs one record a message,
// {"lead": {…}}, {"call": {…}} or {"note": {…}}, in the records block's field names, and gets back
// what was filed. With an "id" it changes that record instead (a lead's status in their system, a
// call's outcome). Nothing here decides anything: the records block's flows assign, match and check.
// Two-way: with "Send changes to" set, each lead.updated and lead.deleted goes back to that address,
// signed as messages coming in are; without it they're only counted.
//
// Ringtrail checks a message's signature, its sender's address and its size before Receive runs
// (the manifest's inbound), and keeps the requests to "Send changes to" on that host only.
type recordsInbox struct{}

func main() { connect.Serve(recordsInbox{}) }

// inboxTypes: what a message may carry, by its one key.
var inboxTypes = []string{connect.RecordLead, connect.RecordCall, connect.RecordNote}

// oneOf: what to send, when a message isn't one record.
const oneOf = `send one of {"lead": {…}}, {"call": {…}}, {"note": {…}}`

// Receive files the message's record through the records block and answers what came of it.
func (recordsInbox) Receive(c *connect.Ctx, in *connect.Incoming) connect.Page {
	var msg map[string]json.RawMessage
	if err := json.Unmarshal(in.Body, &msg); err != nil || len(msg) != 1 {
		return inboxAnswer(400, map[string]any{"ok": false, "error": oneOf})
	}
	for _, typ := range inboxTypes {
		raw, ok := msg[typ]
		if !ok {
			continue
		}
		var f connect.Fields
		if err := json.Unmarshal(raw, &f); err != nil || f == nil {
			return inboxAnswer(400, map[string]any{"ok": false, "error": typ + ": an object of its fields"})
		}
		var w *connect.Written
		var err error
		if id, _ := f["id"].(string); id != "" {
			delete(f, "id")
			w, err = c.Records(typ).Update(id, f)
		} else {
			w, err = c.Records(typ).Create(f)
		}
		var later *connect.LaterError
		switch {
		case errors.As(err, &later):
			return inboxAnswer(429, map[string]any{"ok": false, "error": later.Why})
		case errors.Is(err, connect.ErrRefused) || errors.Is(err, connect.ErrChain):
			return inboxAnswer(422, map[string]any{"ok": false, "error": strings.TrimPrefix(err.Error(), "refused: ")})
		case err != nil:
			return inboxAnswer(503, map[string]any{"ok": false, "error": "not filed just now: try again in a minute"})
		}
		return inboxAnswer(200, map[string]any{"ok": w.Status != "rejected", "id": w.ID, "status": w.Status})
	}
	return inboxAnswer(400, map[string]any{"ok": false, "error": oneOf})
}

func inboxAnswer(status int, body map[string]any) connect.Page {
	b, _ := json.Marshal(body)
	return connect.Page{Status: status, Text: string(b)}
}

// Event sends a change to a lead back to the customer's system. An answer of 300 or more, or none,
// is an error: the event is tried again later.
func (recordsInbox) Event(c *connect.Ctx, e *connect.OutEvent) error {
	to := c.Setting("back_url")
	if to == "" {
		return nil
	}
	body, _ := json.Marshal(map[string]any{"v": 1, "event": e.Type, "id": "evt_" + strconv.FormatInt(e.ID, 10),
		"at": e.At.UTC().Format(time.RFC3339), "record": e.Record, "changed": e.Changed})
	ts := strconv.FormatInt(c.Now().Unix(), 10)
	mac := hmac.New(sha256.New, []byte(c.Setting("signing_secret"))) // expose: program, so its value
	mac.Write([]byte(ts + "." + string(body)))
	h := http.Header{"Content-Type": {"application/json"}, "X-Ringtrail-Timestamp": {ts},
		"X-Ringtrail-Signature": {hex.EncodeToString(mac.Sum(nil))}, "Ringtrail-Event": {"evt_" + strconv.FormatInt(e.ID, 10)}}
	r, err := c.Do(connect.Out{Method: http.MethodPost, URL: to, Header: h, Body: body, MaxBytes: 4 << 10})
	if err != nil {
		return err
	}
	if r.Status >= 300 {
		return fmt.Errorf("your system answered %d", r.Status)
	}
	return nil
}
