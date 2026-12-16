package connect

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// Panels (server 0.1.59): a connector's own corner of its card on the CRM's Integrations page, for
// admins only. The code says what to show as pieces (stat tiles, text, short lists, buttons, small
// forms, a link to its own address) and Ringtrail draws them in the card's look: never HTML, so a
// panel can't run anything in the CRM or look like anything but the card. Render draws it
// (Renderer); Act takes its buttons and forms (Actor).

// View is what a panel shows: its pieces, in order. Err: it can't be drawn now (storage didn't
// answer): the card shows the last good one.
type View struct {
	Pieces []Piece `json:"pieces"`
	Err    error   `json:"-"`
}

// Piece is one thing on the panel: exactly one of its kinds. More: folded under the panel's "More
// options" (what's rarely needed), not on show.
type Piece struct {
	Stats  []Stat  `json:"stats,omitempty"` // a row of tiles
	Text   string  `json:"text,omitempty"`  // a short paragraph (its line breaks kept)
	List   *List   `json:"list,omitempty"`
	Button *Button `json:"button,omitempty"`
	Form   *Form   `json:"form,omitempty"`
	Link   *Link   `json:"link,omitempty"`
	More   bool    `json:"more,omitempty"`
}

// Stat is a tile: "Calls today", "42", "12 yesterday".
type Stat struct {
	Label string `json:"label"`
	Value string `json:"value"`
	Hint  string `json:"hint,omitempty"`
}

// List is a short list: a title and up to 10 lines, each with a value at its end if need be.
type List struct {
	Title string     `json:"title,omitempty"`
	Items []ListItem `json:"items"`
}

type ListItem struct {
	Text  string `json:"text"`
	Value string `json:"value,omitempty"`
}

// Button runs Act(action) when pressed. Confirm: asked inline first. Only for what costs something
// and can't be taken back (everyone's phones told), never for the everyday.
type Button struct {
	Action  string `json:"action"`
	Label   string `json:"label"`
	Confirm string `json:"confirm,omitempty"`
}

// Form is a few fields and its button: Act(action, inputs), each input checked against its field
// before the code sees it.
type Form struct {
	Action  string  `json:"action"`
	Title   string  `json:"title,omitempty"`
	Submit  string  `json:"submit"`
	Confirm string  `json:"confirm,omitempty"` // as for a Button
	Fields  []Field `json:"fields"`
}

// Field is one of a form's inputs, of a setting's type: text (one line, Pattern), number (Min,
// Max), choice (Options, which Render may fill live), toggle ("true" or "false"), person or team
// (a CRM id: the card offers the CRM's people and teams; whether one may be told anything is the
// platform's check when the code tells them).
type Field struct {
	Key      string   `json:"key"`
	Label    string   `json:"label"`
	Type     string   `json:"type"`
	Help     string   `json:"help,omitempty"`
	Default  string   `json:"default,omitempty"`
	Required bool     `json:"required,omitempty"`
	Options  []string `json:"options,omitempty"`
	Pattern  string   `json:"pattern,omitempty"`
	Min      *int     `json:"min,omitempty"`
	Max      *int     `json:"max,omitempty"`
}

// Link opens the connection's own address (its Receiver) in a new tab: how a sign-in starts. URL is
// c.Address(), alone or with a query ("?start=1"); never anywhere else.
type Link struct {
	Label string `json:"label"`
	URL   string `json:"url"`
}

// Result is what came of an action: a short line on the card, good news or bad.
type Result struct {
	OK      bool   `json:"ok"`
	Message string `json:"message"`
}

// A panel's limits.
const (
	MaxPieces     = 12
	MaxStats      = 6
	MaxItems      = 10
	MaxFields     = 8
	MaxOptions    = 50
	MaxViewBytes  = 24 << 10
	MaxResultText = 200
)

var (
	actionRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9_.-]{0,39}$`)
	fieldKeyRe = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
	fieldTypes = map[string]bool{"text": true, "number": true, "choice": true, "toggle": true, "person": true, "team": true}
)

// ActionOK: an action's key (a button's or a form's): lower-case letters, digits, . _ -, up to 40.
func ActionOK(k string) bool { return actionRe.MatchString(k) }

// --- checking a view ---

// Validate checks a view against the limits: at most 12 pieces of 24 KB in all, each exactly one
// kind; every string short and on one line (a text may break lines), with no control characters;
// each action once; fields of a known type, whose default would pass; a link only to address, the
// connection's own ("": no link may be).
func (v View) Validate(address string) error {
	if len(v.Pieces) > MaxPieces {
		return fmt.Errorf("more than %d pieces", MaxPieces)
	}
	actions := map[string]bool{}
	for i, p := range v.Pieces {
		if err := p.validate(address, actions); err != nil {
			return fmt.Errorf("piece %d: %w", i+1, err)
		}
	}
	b, err := json.Marshal(v)
	if err != nil {
		return err
	}
	if len(b) > MaxViewBytes {
		return fmt.Errorf("over %d KB", MaxViewBytes>>10)
	}
	return nil
}

func (p Piece) validate(address string, actions map[string]bool) error {
	kinds := 0
	for _, set := range []bool{len(p.Stats) > 0, p.Text != "", p.List != nil, p.Button != nil, p.Form != nil, p.Link != nil} {
		if set {
			kinds++
		}
	}
	if kinds != 1 {
		return errors.New("exactly one of stats, text, list, button, form or link")
	}
	switch {
	case len(p.Stats) > 0:
		if len(p.Stats) > MaxStats {
			return fmt.Errorf("more than %d stats", MaxStats)
		}
		for _, st := range p.Stats {
			if err := errors.Join(line("stat label", st.Label, 40, true), line("stat value", st.Value, 24, true),
				line("stat hint", st.Hint, 80, false)); err != nil {
				return err
			}
		}
	case p.Text != "":
		return text("text", p.Text, 300, true)
	case p.List != nil:
		l := p.List
		if len(l.Items) == 0 || len(l.Items) > MaxItems {
			return fmt.Errorf("a list has 1 to %d items", MaxItems)
		}
		if err := line("list title", l.Title, 60, false); err != nil {
			return err
		}
		for _, it := range l.Items {
			if err := errors.Join(line("list item", it.Text, 120, true), line("list value", it.Value, 40, false)); err != nil {
				return err
			}
		}
	case p.Button != nil:
		b := p.Button
		return errors.Join(newAction(b.Action, actions), line("button label", b.Label, 40, true), text("confirm", b.Confirm, 200, false))
	case p.Form != nil:
		f := p.Form
		if err := errors.Join(newAction(f.Action, actions), line("form title", f.Title, 60, false), line("submit", f.Submit, 40, true),
			text("confirm", f.Confirm, 200, false)); err != nil {
			return err
		}
		if len(f.Fields) == 0 || len(f.Fields) > MaxFields {
			return fmt.Errorf("a form has 1 to %d fields", MaxFields)
		}
		keys := map[string]bool{}
		for _, fd := range f.Fields {
			if err := fd.validate(); err != nil {
				return fmt.Errorf("field %q: %w", fd.Key, err)
			}
			if keys[fd.Key] {
				return fmt.Errorf("field %q twice", fd.Key)
			}
			keys[fd.Key] = true
		}
	case p.Link != nil:
		return errors.Join(line("link label", p.Link.Label, 40, true), linkOK(p.Link.URL, address))
	}
	return nil
}

func newAction(k string, seen map[string]bool) error {
	if !ActionOK(k) {
		return fmt.Errorf("action %q: lower-case letters, digits, . _ -, up to 40", k)
	}
	if seen[k] {
		return fmt.Errorf("action %q twice", k)
	}
	seen[k] = true
	return nil
}

func (f Field) validate() error {
	if !fieldKeyRe.MatchString(f.Key) {
		return errors.New("a key is a lower-case letter, then letters, digits or _, up to 32")
	}
	if !fieldTypes[f.Type] {
		return fmt.Errorf("type %q: text, number, choice, toggle, person or team", f.Type)
	}
	if err := errors.Join(line("label", f.Label, 60, true), line("help", f.Help, 160, false), line("default", f.Default, 200, false)); err != nil {
		return err
	}
	if (f.Type == "choice") != (len(f.Options) > 0) {
		return errors.New("options: a choice's, and only a choice's")
	}
	if len(f.Options) > MaxOptions {
		return fmt.Errorf("more than %d options", MaxOptions)
	}
	for i, o := range f.Options {
		if err := line("option", o, 80, true); err != nil {
			return err
		}
		if slices.Contains(f.Options[:i], o) {
			return fmt.Errorf("option %q twice", o)
		}
	}
	if f.Pattern != "" {
		if f.Type != "text" || len(f.Pattern) > 200 {
			return errors.New("pattern: a text's, up to 200 characters")
		}
		if _, err := regexp.Compile(f.Pattern); err != nil {
			return errors.New("pattern: not a regular expression")
		}
	}
	if (f.Min != nil || f.Max != nil) && f.Type != "number" {
		return errors.New("min and max: a number's")
	}
	if f.Min != nil && f.Max != nil && *f.Min > *f.Max {
		return errors.New("min above max")
	}
	if f.Default != "" {
		if _, err := CheckInput(f, f.Default); err != nil {
			return fmt.Errorf("default: %w", err)
		}
	}
	return nil
}

// line: one line of at most max characters, no control characters; required: not blank.
func line(what, s string, max int, required bool) error {
	if strings.ContainsAny(s, "\n") {
		return fmt.Errorf("%s: one line", what)
	}
	return text(what, s, max, required)
}

// text: like line, but line breaks are kept.
func text(what, s string, max int, required bool) error {
	switch {
	case required && strings.TrimSpace(s) == "":
		return fmt.Errorf("%s: empty", what)
	case !utf8.ValidString(s):
		return fmt.Errorf("%s: not UTF-8", what)
	case utf8.RuneCountInString(s) > max:
		return fmt.Errorf("%s: over %d characters", what, max)
	case strings.IndexFunc(s, func(r rune) bool { return r != '\n' && (unicode.IsControl(r) || r == ' ' || r == ' ') }) >= 0:
		return fmt.Errorf("%s: control characters", what)
	}
	return nil
}

// linkOK: the connection's own address, alone or with a query.
func linkOK(raw, address string) error {
	if address == "" {
		return errors.New("link: this connector answers no address of its own")
	}
	rest, ok := strings.CutPrefix(raw, address)
	if ok && rest != "" {
		q, isQuery := strings.CutPrefix(rest, "?")
		_, err := url.ParseQuery(q)
		ok = isQuery && err == nil && len(raw) <= 2000 && !strings.ContainsAny(q, "# \t\r\n\"'<>\\")
	}
	if !ok {
		return errors.New("link: only to the connection's own address (c.Address(), with a query if need be)")
	}
	return nil
}

// --- checking a form's inputs ---

// crmIDRe: a CRM record's id (a person's, a team's).
var crmIDRe = regexp.MustCompile(`^[A-Za-z0-9]{1,24}$`)

// CheckInput checks one input against its form field and gives it as kept ("on" becomes "true", a
// number its digits).
func CheckInput(f Field, v string) (string, error) {
	v = strings.TrimSpace(v)
	if v == "" {
		if f.Required {
			return "", errors.New("required")
		}
		return "", nil
	}
	if utf8.RuneCountInString(v) > 4000 {
		return "", errors.New("too long")
	}
	switch f.Type {
	case "person", "team":
		if !crmIDRe.MatchString(v) {
			return "", errors.New("pick one from the list")
		}
	case "text":
		if strings.ContainsAny(v, "\r\n") || utf8.RuneCountInString(v) > 200 {
			return "", errors.New("one line, at most 200 characters")
		}
		if f.Pattern != "" {
			re, err := regexp.Compile(f.Pattern)
			if err != nil || !re.MatchString(v) {
				return "", errors.New("not in the expected form")
			}
		}
	case "number":
		n, err := strconv.Atoi(v)
		if err != nil {
			return "", errors.New("a whole number")
		}
		if f.Min != nil && n < *f.Min || f.Max != nil && n > *f.Max {
			return "", fmt.Errorf("between %s and %s", bound(f.Min), bound(f.Max))
		}
		v = strconv.Itoa(n)
	case "choice":
		if !slices.Contains(f.Options, v) {
			return "", fmt.Errorf("one of %s", strings.Join(f.Options, ", "))
		}
	case "toggle":
		switch strings.ToLower(v) {
		case "true", "on", "yes", "1":
			v = "true"
		case "false", "off", "no", "0":
			v = "false"
		default:
			return "", errors.New("on or off")
		}
	default:
		return "", fmt.Errorf("a field of type %q", f.Type)
	}
	return v, nil
}

func bound(p *int) string {
	if p == nil {
		return "any"
	}
	return strconv.Itoa(*p)
}
