package connect

import (
	"net/http"
	"net/url"
	"time"
)

// The calendar (server 0.1.60, docs/connectors.md "Calendar"): a Go connector's code reads
// people's calendars (calendar.read) and puts meetings and scheduled calls on them through the
// records block (meetings.write, calls.write: Records(RecordMeeting).Create with "start", "end",
// "user_ids", "lead_ids", "contact_ids", "reminders"; a call with "status": "Planned" is scheduled,
// not logged). Invitations go out only through the CRM's own invitation emails (Outbound Emails).

// Calendar items' types.
const (
	CalMeeting = "meeting"
	CalCall    = "call"  // a scheduled call (status Planned)
	CalTask    = "task"  // a task with a due time
	CalVisit   = "visit" // a planned site visit (a task)
)

// Calendar limits: how far one Calendar reaches, and how many items a page holds.
const (
	CalendarMaxDays = 62
	CalendarPageMax = 200
)

// CalendarItem is one item on someone's calendar.
type CalendarItem struct {
	Type  string    `json:"type"` // CalMeeting, CalCall, CalTask, CalVisit
	ID    string    `json:"id"`   // the record's, in its type (Records(RecordMeeting).Get(id); a visit's is a task's)
	Title string    `json:"title"`
	Start time.Time `json:"start"`
	End   time.Time `json:"end"` // a task's due time is both Start and End
	// AllDay: Start is midnight IST on its first day and End midnight after its last.
	AllDay    bool       `json:"all_day,omitempty"`
	Status    string     `json:"status"` // Planned, Held, Not Held; a task's: Not Started, Started, Completed…
	Assigned  *Ref       `json:"assigned,omitempty"`
	Attendees []Attendee `json:"attendees,omitempty"` // meetings and calls
	Linked    *Linked    `json:"linked,omitempty"`    // the record it's about
}

// Attendee is someone in a meeting or a call.
type Attendee struct {
	Type   string `json:"type"` // user, lead, contact
	ID     string `json:"id"`
	Name   string `json:"name"`
	Status string `json:"status,omitempty"` // Accepted, Tentative, Declined, None
}

// Linked is the record an item is about.
type Linked struct {
	Type string `json:"type"` // lead, contact, account, deal
	ID   string `json:"id"`
	Name string `json:"name"`
}

// CalendarPage is one page of a Calendar; Next is the cursor of the next ("" when this was the last).
type CalendarPage struct {
	Items []CalendarItem `json:"items"`
	Next  string         `json:"next,omitempty"`
}

// Calendar is what is on the calendar of who, between from and to (at most CalendarMaxDays),
// soonest first, a page of at most CalendarPageMax at a time: meetings and scheduled calls they
// own or are in, and their tasks with a due time (planned site visits among them). who: "user:<id>",
// "team:<id>" (its members) or "everyone"; only people in the connection's audience. Needs
// calendar.read. A next page: the same who, from and to, with the last page's Next as cursor.
func (c *Ctx) Calendar(who string, from, to time.Time, cursor ...string) (*CalendarPage, error) {
	if who == "" {
		return nil, NoRetry("who: user:<id>, team:<id> or everyone")
	}
	if !to.After(from) || to.Sub(from) > CalendarMaxDays*24*time.Hour {
		return nil, NoRetry("from before to, at most %d days apart", CalendarMaxDays)
	}
	q := url.Values{"who": {who}, "from": {from.UTC().Format(time.RFC3339)}, "to": {to.UTC().Format(time.RFC3339)}}
	if len(cursor) > 0 && cursor[0] != "" {
		q.Set("cursor", cursor[0])
	}
	var out CalendarPage
	if err := c.api(http.MethodGet, "/calendar?"+q.Encode(), nil, &out); err != nil {
		return nil, err
	}
	if out.Items == nil {
		out.Items = []CalendarItem{}
	}
	return &out, nil
}

// Invited: whom the CRM emailed (users', leads' and contacts' ids), and the change on the card.
type Invited struct {
	Sent   []string `json:"sent"`
	Change int64    `json:"change,omitempty"`
}

// SendInvitations emails a meeting's or a scheduled call's attendees the CRM's own invitation
// (with its calendar file), through Outbound Emails (meetings.write or calls.write). Not set up:
// ErrRefused, "Set up Outbound Emails first". An email can't be taken back, so the card has no
// Undo for it; each call sends again, so send once (a key in the store).
func (c *Ctx) SendInvitations(typ, id string) (*Invited, error) { return c.invite(typ, id, false) }

// SendCancellations emails them the CRM's cancellation, for a meeting or call whose status is
// Not Held (as the CRM's own Send Cancellation).
func (c *Ctx) SendCancellations(typ, id string) (*Invited, error) { return c.invite(typ, id, true) }

func (c *Ctx) invite(typ, id string, cancel bool) (*Invited, error) {
	if typ != RecordMeeting && typ != RecordCall {
		return nil, NoRetry("invitations are for a meeting or a call")
	}
	if !recordIDOK(id) {
		return nil, NoRetry("%q isn't a record's id", id)
	}
	var out Invited
	err := recAPI(c, http.MethodPost, "/records/"+typ+"/"+id+"/invite", map[string]any{"cancel": cancel}, &out)
	if err != nil {
		return nil, err
	}
	if out.Sent == nil {
		out.Sent = []string{}
	}
	return &out, nil
}

// MeetingStartsIn: meeting.starting comes this long before a planned meeting starts.
const MeetingStartsIn = 15 * time.Minute
