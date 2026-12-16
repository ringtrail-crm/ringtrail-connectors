package connect

import (
	"net/http"
	"net/url"
	"strconv"
	"time"
)

// Notes and comments (server 0.1.60, docs/connectors.md "Notes and comments"): a Go connector's
// code reads a record's history, posts and the CRM's own change lines (notes.read), and posts on
// it (notes.write) through the CRM's API, so the history, @mentions and notifications are the CRM's
// own, and a task's people see a new comment on their phones. A post reads "From <connection>: …";
// the connection may change or delete only its own. A mention is a notification (notify.send):
// the connection's audience, never 21:00–08:00 IST, 10 a person a day, and each person's Turn off.
// The CRM's history has no threads, so a reply is a post on the same record.

// HistoryItem is one line of a record's history.
type HistoryItem struct {
	ID string `json:"id"`
	// Kind: post (a person's or a connection's words), or the CRM's own line: created, updated,
	// status, assigned, linked, unlinked, added (a record made from it), email.
	Kind string    `json:"kind"`
	At   time.Time `json:"at"`
	By   *Ref      `json:"by,omitempty"` // who wrote or changed it (nil: the CRM itself)
	// Text: a post's words; a CRM line in words ("Changed status (In Process), phone").
	Text        string   `json:"text"`
	Fields      []string `json:"fields,omitempty"`      // updated: the fields that changed, by the type's names
	Attachments []string `json:"attachments,omitempty"` // file names
	Mine        bool     `json:"mine,omitempty"`        // this connection posted it: it may change or delete it
}

// HistoryPage is one page of a History; Next is the cursor of the next ("" when this was the last).
type HistoryPage struct {
	Items []HistoryItem `json:"items"`
	Next  string        `json:"next,omitempty"`
}

// HistoryFilter narrows a History: posts only (no CRM lines), after a time, and how many at a
// time (default 50, at most 100).
type HistoryFilter struct {
	PostsOnly bool
	Since     time.Time
	Limit     int
}

// History is a record's history, oldest first (notes.read): a lead, contact, account, deal, task,
// meeting or asset (a call or a visit has none of its own: its lines are on what it's about).
// From the start with cursor "", then with the last HistoryPage's Next.
func (c *Ctx) History(typ, id string, f HistoryFilter, cursor string) (*HistoryPage, error) {
	if _, ok := recordScopes[typ]; !ok || typ == RecordNote || typ == RecordUser || typ == RecordTeam {
		return nil, NoRetry("no history for %q", typ)
	}
	if !recordIDOK(id) {
		return nil, NoRetry("%q isn't a record's id", id)
	}
	q := url.Values{}
	if f.PostsOnly {
		q.Set("posts", "1")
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
	var out HistoryPage
	if err := c.api(http.MethodGet, "/records/"+typ+"/"+id+"/history?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	if out.Items == nil {
		out.Items = []HistoryItem{}
	}
	return &out, nil
}

// Post is what a connection posts on a record's history.
type Post struct {
	Text string `json:"text"`
	// Mention: people to @mention (their ids; needs notify.send). Each is a notification: one
	// outside the audience, in quiet hours, past their 10 today or who turned the connection off
	// isn't mentioned (Written.NotMentioned says why); the post still goes. An @name in Text never
	// mentions anyone.
	Mention []string `json:"mention,omitempty"`
	Key     string   `json:"key,omitempty"` // the same key again: the same post, not a second
}

// Post posts on a record's history (notes.write): Records(RecordNote).Create on it. On a task,
// its people are told on their phones, as for a comment there. Change it with
// Records(RecordNote).Update(id, Fields{"text": …}); delete it with Records(RecordNote).Delete.
func (c *Ctx) Post(typ, id string, p Post) (*Written, error) {
	if !recordIDOK(id) {
		return nil, NoRetry("%q isn't a record's id", id)
	}
	f := Fields{"text": p.Text, "parent_type": typ, "parent_id": id}
	if len(p.Mention) > 0 {
		f["mention"] = p.Mention
	}
	if p.Key != "" {
		f["key"] = p.Key
	}
	return c.Records(RecordNote).Create(f)
}
