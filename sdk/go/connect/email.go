package connect

import (
	"fmt"
	"net/http"
	"net/url"
	"time"
)

// Email for Go connectors (server 0.1.60, docs/connectors.md "Email"): reading what came into
// the CRM's shared inboxes (emails.read) and sending through the customer's own Outbound Email
// account (emails.send). Like the other blocks they are routes of the Ringtrail service
// held to the manifest's scopes and budgets.
//
// Reading pulls: there is no event for new mail. A connector calls Emails from its timer and
// keeps the cursor it gets in its storage:
//
//	cur, _ := c.Load("mail.cursor")
//	mails, next, err := c.Emails(cur)
//	if err != nil {
//		return err // ErrNotSetUp: no shared inbox; the card says so
//	}
//	for _, m := range mails {
//		// … read m.Text, make a lead …
//	}
//	return c.Save("mail.cursor", next)

// ErrNotSetUp: the CRM lacks what the block needs: no shared inbox (Emails), no Outbound Email
// (SendEmail). A refusal (errors.Is(err, ErrRefused)): another try won't change it until an
// admin sets it up, and the connection's card says what to set up.
var ErrNotSetUp = fmt.Errorf("%w: not set up in the CRM", ErrRefused)

// Email limits.
const (
	EmailsAtOnce    = 50        // the most one Emails call gives
	MaxEmailText    = 64 << 10  // an email's Text (bytes), HTML turned into text
	MaxEmailTo      = 20        // To and Cc together, of one email sent
	MaxEmailBody    = 256 << 10 // Text and HTML together, of one email sent
	MaxEmailSubject = 250       // characters
)

// EmailAddr is a sender or recipient: the address, and the name it came with ("" when none).
type EmailAddr struct {
	Name    string `json:"name,omitempty"`
	Address string `json:"address"`
}

// Inbox is a shared inbox (a group email account in the CRM).
type Inbox struct {
	ID      string `json:"id"`
	Name    string `json:"name"`
	Address string `json:"address,omitempty"`
}

// EmailIn is an email that came into one of the CRM's shared inboxes (emails.read). Never one
// from a person's own mailbox connected to the CRM, and never one the CRM sent.
type EmailIn struct {
	ID         string      `json:"id"`    // the email in the CRM
	Inbox      Inbox       `json:"inbox"` // the shared inbox it came in through (the first, if several)
	From       EmailAddr   `json:"from"`
	To         []EmailAddr `json:"to"`
	Cc         []EmailAddr `json:"cc"`
	Subject    string      `json:"subject"`
	Text       string      `json:"text"`          // plain text (HTML turned into text), at most 64 KB
	Cut        bool        `json:"cut,omitempty"` // the text was longer: Text is its start
	ReceivedAt time.Time   `json:"received_at"`
	LeadID     string      `json:"lead_id,omitempty"`    // the lead the CRM linked it to
	ContactID  string      `json:"contact_id,omitempty"` // or the contact
	Files      []FileInfo  `json:"files"`                // its attachments: File fetches one
}

// Emails are the emails that came into the CRM's shared inboxes after cursor, oldest first, at
// most 50 (fewer when they are long), and the cursor to ask from next: the same one when there
// were none. "" starts with what came in during the last day. The cursor is opaque: keep it in
// storage. No shared inbox connected (Administration › Group Email Accounts) is ErrNotSetUp, not
// an empty list.
func (c *Ctx) Emails(cursor string) (emails []EmailIn, next string, err error) {
	var out struct {
		Emails []EmailIn `json:"emails"`
		Next   string    `json:"next"`
	}
	err = c.api(http.MethodGet, "/emails?"+url.Values{"cursor": {cursor}}.Encode(), nil, &out)
	if err != nil {
		return nil, cursor, err
	}
	return out.Emails, out.Next, nil
}

// EmailOut is an email to send (emails.send): To (and Cc) addresses, 20 at most together; a
// Subject; Text, HTML or both (256 KB together). LeadID: the lead it is about, on whose history
// it is kept. Key: an email with the same key from this connection within 7 days isn't sent
// again, so a step tried again never sends it twice.
type EmailOut struct {
	To      []string `json:"to"`
	Cc      []string `json:"cc,omitempty"`
	Subject string   `json:"subject"`
	Text    string   `json:"text,omitempty"`
	HTML    string   `json:"html,omitempty"`
	LeadID  string   `json:"lead_id,omitempty"`
	Key     string   `json:"key,omitempty"`
}

// EmailSent: the email in the CRM. Already: its key was sent before; nothing now.
type EmailSent struct {
	ID      string `json:"id"`
	Already bool   `json:"already,omitempty"`
}

// SendEmail sends e through the customer's Outbound Email account (Administration › Outbound
// Emails), from its From name and address, and keeps it in the CRM as a sent email (on the
// lead's history). No Outbound Email set up is ErrNotSetUp; a used-up daily budget
// (budgets.emails.send) a LaterError until midnight. Give it a Key when the step may run again.
func (c *Ctx) SendEmail(e EmailOut) (*EmailSent, error) {
	if n := len(e.To) + len(e.Cc); len(e.To) == 0 || n > MaxEmailTo {
		return nil, fmt.Errorf("%w: 1 to %d addresses (To and Cc), at least one in To", ErrNotAllowed, MaxEmailTo)
	}
	if e.Key != "" && !StoreKeyOK(e.Key) {
		return nil, fmt.Errorf("%w: key %q", ErrNotAllowed, e.Key)
	}
	if len(e.Text)+len(e.HTML) > MaxEmailBody {
		return nil, fmt.Errorf("%w: over %d KB", ErrNotAllowed, MaxEmailBody>>10)
	}
	var out EmailSent
	if err := c.api(http.MethodPost, "/email", e, &out); err != nil {
		return nil, err
	}
	return &out, nil
}
