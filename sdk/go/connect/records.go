package connect

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// The records block (server 0.1.60, docs/connectors.md "Records"): a Go connector's code finds,
// reads, creates, changes and deletes the CRM's business records, each type and verb with a scope
// of its own (leads.read, leads.write, deals.delete…) and a daily budget per write scope. The code
// only asks: Ringtrail makes every change through the flow a person's or a phone's change takes
// (lead intake, call intake, the task path, the visit and asset flows, else the CRM's own API), so
// assignment, duplicates, the AI's analysis, the CRM's checks, hooks and history all still run.
// Ringtrail also holds the guardrails: what is deleted goes to a bin for 30 days; evidence (a
// phone-verified visit, a call a phone or phone system logged, the AI's analysis) can't be changed,
// only noted; users, roles and settings are out of reach; every change is on the connection's card
// with Undo; and a change made while handling an event carries the event's hop count plus one, so a
// chain of connections reacting to each other stops at three.

// Record types (c.Records(type)). User and team are read only.
const (
	RecordLead    = "lead"
	RecordContact = "contact"
	RecordAccount = "account"
	RecordDeal    = "deal" // the CRM's opportunity
	RecordTask    = "task"
	RecordCall    = "call"
	RecordMeeting = "meeting"
	RecordVisit   = "visit"
	RecordAsset   = "asset"
	RecordNote    = "note" // a line on a record's history
	RecordUser    = "user"
	RecordTeam    = "team"
)

// recordScopes: each record type's scope prefix (leads.read, leads.write, leads.delete). Users and
// teams are read with users.read.
var recordScopes = map[string]string{
	RecordLead: "leads", RecordContact: "contacts", RecordAccount: "accounts", RecordDeal: "deals",
	RecordTask: "tasks", RecordCall: "calls", RecordMeeting: "meetings", RecordVisit: "visits",
	RecordAsset: "assets", RecordNote: "notes", RecordUser: "users", RecordTeam: "users",
}

// RecordTypes are the types the block knows, in order.
func RecordTypes() []string {
	return []string{RecordLead, RecordContact, RecordAccount, RecordDeal, RecordTask, RecordCall, RecordMeeting,
		RecordVisit, RecordAsset, RecordNote, RecordUser, RecordTeam}
}

// RecordScope is the scope a verb (read, write, delete) on a record type needs ("" when the type
// doesn't take that verb: users and teams are only read).
func RecordScope(typ, verb string) string {
	p, ok := recordScopes[typ]
	if !ok {
		return ""
	}
	if (typ == RecordUser || typ == RecordTeam) && verb != "read" {
		return ""
	}
	return p + "." + verb
}

// MaxHops: a change made while handling an event carries the event's hop plus one; past this,
// Ringtrail refuses it (a chain of connections reacting to each other's changes).
const MaxHops = 3

// ErrChain: a change refused because it would go past MaxHops.
var ErrChain = errors.New("a chain of changes stopped")

// Record is one record by its fields' names (the type's own words: "name", "phone", "owner_id",
// "stage"…), always with "id".
type Record map[string]any

// ID is the record's id.
func (r Record) ID() string { return r.Text("id") }

// Text is a field as text ("" when it is empty or not text).
func (r Record) Text(key string) string {
	s, _ := r[key].(string)
	return s
}

// Fields are what a Create or an Update sets, by the type's own field names.
type Fields map[string]any

// Filter narrows a Find: fields equal to values (only the fields the type lets one find by), the
// CRM's text search, changed since a time, and how many at a time (default 50, at most 100).
type Filter struct {
	Where map[string]string `json:"where,omitempty"`
	Text  string            `json:"text,omitempty"`
	Since time.Time         `json:"since,omitempty"`
	Limit int               `json:"limit,omitempty"`
}

// RecordPage is one page of a Find; Next is the cursor of the next ("" when this was the last).
type RecordPage struct {
	Records []Record `json:"records"`
	Next    string   `json:"next,omitempty"`
}

// Written is what came of a Create, an Update or a Delete.
type Written struct {
	ID string `json:"id"`
	// Status: the flow's word: created, updated, deleted, duplicate (a lead with the number was
	// already there: the enquiry went on it), merged (the phone's visit or call was the same one),
	// rejected (a blocked or spamming number), unchanged.
	Status string `json:"status"`
	// Existing: the change went to a record that was already there (duplicate, merged): it isn't
	// this connection's to undo or delete.
	Existing bool `json:"existing,omitempty"`
	// Change: the change's id on the connection's card, where an admin can Undo it.
	Change int64 `json:"change,omitempty"`
	// Recording: a call's recording, when Fields named one: "saved", or why not.
	Recording string `json:"recording,omitempty"`
	// Mentioned: a post's people who were @mentioned; NotMentioned: those who weren't, and why
	// (notes.go).
	Mentioned    []string          `json:"mentioned,omitempty"`
	NotMentioned map[string]string `json:"not_mentioned,omitempty"`
}

// Records is one record type's block.
type Records struct {
	c   *Ctx
	typ string
}

// Records is the block for one type (RecordLead…). An unknown type answers ErrNotAllowed on use.
func (c *Ctx) Records(typ string) *Records { return &Records{c: c, typ: typ} }

func (r *Records) path(id string) (string, error) {
	if _, ok := recordScopes[r.typ]; !ok {
		return "", fmt.Errorf("%w: no record type %q", ErrNotAllowed, r.typ)
	}
	p := "/records/" + r.typ
	if id != "" {
		if !recordIDOK(id) {
			return "", NoRetry("%q isn't a record's id", id)
		}
		p += "/" + id
	}
	return p, nil
}

// recordIDOK: a CRM id is letters and digits, up to 24.
func recordIDOK(id string) bool {
	if id == "" || len(id) > 24 {
		return false
	}
	for _, r := range id {
		if !(r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9') {
			return false
		}
	}
	return true
}

// Find lists records (<type>.read), oldest first: from the start with cursor "", then with the
// last RecordPage's Next.
func (r *Records) Find(f Filter, cursor string) (*RecordPage, error) {
	p, err := r.path("")
	if err != nil {
		return nil, err
	}
	q := url.Values{}
	for k, v := range f.Where {
		q.Set("where."+k, v)
	}
	if f.Text != "" {
		q.Set("text", f.Text)
	}
	if !f.Since.IsZero() {
		q.Set("since", f.Since.UTC().Format(time.RFC3339))
	}
	if f.Limit > 0 {
		q.Set("limit", strconv.Itoa(f.Limit))
	}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	var out RecordPage
	if err := recAPI(r.c, http.MethodGet, p+"?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	if out.Records == nil {
		out.Records = []Record{}
	}
	return &out, nil
}

// Get is one record (<type>.read); nil when there is none, or it was deleted.
func (r *Records) Get(id string) (Record, error) {
	p, err := r.path(id)
	if err != nil {
		return nil, err
	}
	var out struct {
		Record Record `json:"record"`
	}
	err = recAPI(r.c, http.MethodGet, p, nil, &out)
	return out.Record, err
}

// Create makes a record (<type>.write) through its flow. A "key" field makes it safe to try
// again: the same key from this connection gives the same record back, not a second one.
// A call's "recording" (an address on the manifest's hosts) is fetched as a phone system's is.
func (r *Records) Create(f Fields) (*Written, error) {
	p, err := r.path("")
	if err != nil {
		return nil, err
	}
	rec, body := splitRecording(r.typ, f)
	var out Written
	if err := recAPI(r.c, http.MethodPost, p, body, &out); err != nil {
		return nil, err
	}
	r.attachRecording(&out, rec)
	return &out, nil
}

// Update changes some of a record's fields (<type>.write); the card keeps the old values for Undo.
// A call of this connection's may be given its "recording" later.
func (r *Records) Update(id string, f Fields) (*Written, error) {
	p, err := r.path(id)
	if err != nil {
		return nil, err
	}
	rec, body := splitRecording(r.typ, f)
	var out Written
	if len(body) > 0 || rec == "" {
		if err := recAPI(r.c, http.MethodPatch, p, body, &out); err != nil {
			return nil, err
		}
	} else {
		out = Written{ID: id, Status: "unchanged"}
	}
	r.attachRecording(&out, rec)
	return &out, nil
}

// Delete moves a record to the bin (<type>.delete): restorable for 30 days, from the card's Undo.
func (r *Records) Delete(id string) error {
	p, err := r.path(id)
	if err != nil {
		return err
	}
	return recAPI(r.c, http.MethodDelete, p, nil, nil)
}

// recAPI is c.api with a change refused for its hop count as ErrChain (errors.Is), not ErrRefused.
func recAPI(c *Ctx, method, path string, body, out any) error {
	err := c.api(method, path, body, out)
	if err != nil && strings.HasPrefix(err.Error(), ErrChain.Error()) {
		return &stepError{ErrChain, err.Error()}
	}
	return err
}

// splitRecording takes a call's "recording" out of what goes to Ringtrail: the connect service
// fetches it itself, through the connection's client.
func splitRecording(typ string, f Fields) (string, Fields) {
	rec, _ := f["recording"].(string)
	if typ != RecordCall || rec == "" {
		return "", f
	}
	out := make(Fields, len(f))
	for k, v := range f {
		if k != "recording" {
			out[k] = v
		}
	}
	return strings.TrimSpace(rec), out
}

func (r *Records) attachRecording(w *Written, rec string) {
	if rec == "" || w == nil || w.ID == "" {
		return
	}
	if w.Existing || w.Status == "rejected" {
		w.Recording = "not fetched: the call is one that was already there"
		return
	}
	if err := r.c.b.AttachRecording(r.c, w.ID, rec); err != nil {
		w.Recording = "not fetched: " + err.Error()
		return
	}
	w.Recording = "saved"
}

// --- a lead's conversion, and teams ---

// ConvertIn says what a lead becomes: a contact, an account, a deal, or any of them. Each is made
// from the lead's own details (as the CRM's Convert does), with these fields over them; nil leaves
// it out.
type ConvertIn struct {
	Contact Fields `json:"contact,omitempty"`
	Account Fields `json:"account,omitempty"`
	Deal    Fields `json:"deal,omitempty"`
}

// Converted are the records the lead became.
type Converted struct {
	LeadID    string `json:"lead_id"`
	ContactID string `json:"contact_id,omitempty"`
	AccountID string `json:"account_id,omitempty"`
	DealID    string `json:"deal_id,omitempty"`
	Change    int64  `json:"change,omitempty"`
}

// ConvertLead converts a lead through the CRM's own Convert (leads.convert, and the write scope of
// each record it makes): the lead is marked converted and linked to what it became. Undo on the card
// moves what it made to the bin and gives the lead its status back.
func (c *Ctx) ConvertLead(id string, in ConvertIn) (*Converted, error) {
	if !recordIDOK(id) {
		return nil, NoRetry("%q isn't a record's id", id)
	}
	var out Converted
	if err := recAPI(c, http.MethodPost, "/records/lead/"+id+"/convert", in, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// TeamInfo is a team and the people in it who can take work.
type TeamInfo struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Members []Ref  `json:"members"`
}

// Teams are the CRM's teams with their members (users.read).
func (c *Ctx) Teams() ([]TeamInfo, error) {
	var out struct {
		Teams []TeamInfo `json:"teams"`
	}
	err := c.api(http.MethodGet, "/teams", nil, &out)
	return out.Teams, err
}
