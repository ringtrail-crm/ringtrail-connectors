package connect

import (
	"archive/zip"
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"path"
	"strings"
	"time"
	"unicode/utf8"
)

// Documents and files for Go connectors (server 0.1.60, docs/connectors.md "Documents"): the
// CRM's Document records (a file, in a folder, linked to leads, accounts, contacts and deals) and
// the files on records (an asset's photos and documents, files posted on a record's history).
// Reading needs documents.read, writing documents.write; File fetches any file the connection may
// read, an email's attachment included (emails.read). Like the other blocks they are routes of the
// Ringtrail service: every change goes through the CRM's own flow, a deleted
// Document goes to the CRM's bin, and each change is on the record's history and on the
// connection's card, with Undo for 30 days.
//
//	docs, next, err := c.Documents(connect.DocumentQuery{Folder: folderID}, cur)
//	…
//	b, err := c.File(docs[0].File.ID)
//	…
//	_, err = c.AddDocument(connect.DocumentNew{FileName: "quote.pdf", Data: pdf,
//		Links: []connect.RecordRef{{Type: "lead", ID: leadID}}, Key: "quote." + leadID})

// File limits.
const (
	MaxFile         = 10 << 20 // a file File fetches, or one put in (as sent)
	DocumentsAtOnce = 100      // the most one Documents call gives
)

// FileInfo is a file in the CRM: File fetches it.
type FileInfo struct {
	ID   string    `json:"id"`
	Name string    `json:"name"`
	Type string    `json:"type,omitempty"`
	Size int64     `json:"size"`
	At   time.Time `json:"at,omitzero"`  // when it was added (not given for an email's)
	By   string    `json:"by,omitempty"` // who added it: a CRM user's name ("" when the CRM's own)
	// Where it is (not given for an email's): "document" (a Document's file: DocumentID, Folder),
	// "photos" or "documents" (an asset's), "history" (posted on the record's history).
	Kind       string  `json:"kind,omitempty"`
	DocumentID string  `json:"document_id,omitempty"`
	Folder     *Folder `json:"folder,omitempty"`
}

// Folder is a folder of Documents (Folders lists them).
type Folder struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	ParentID string `json:"parent_id,omitempty"`
}

// RecordRef is a record: Type lead, account, contact, deal or asset, and its id in the CRM.
type RecordRef struct {
	Type string `json:"type"`
	ID   string `json:"id"`
}

// Document is a Document record in the CRM.
type Document struct {
	ID          string      `json:"id"`
	Name        string      `json:"name"`
	File        *FileInfo   `json:"file,omitempty"`
	Folder      *Folder     `json:"folder,omitempty"`
	Status      string      `json:"status,omitempty"` // the CRM's: Active, Draft, Expired, Canceled
	Type        string      `json:"type,omitempty"`   // the CRM's: Contract, NDA, …
	Description string      `json:"description,omitempty"`
	Links       []RecordRef `json:"links"` // the leads, accounts, contacts and deals it is linked to
	CreatedAt   time.Time   `json:"created_at"`
	ModifiedAt  time.Time   `json:"modified_at"`
	By          string      `json:"by,omitempty"` // who added it
}

// DocumentQuery picks Documents: those in a folder, linked to a record, or (neither) all.
type DocumentQuery struct {
	Folder string    // a folder's id: the Documents right in it
	On     RecordRef // a lead, account, contact or deal: the Documents linked to it
}

// DocumentNew is a file to keep as a Document (AddDocument).
type DocumentNew struct {
	Name        string      `json:"name,omitempty"` // the Document's name (default: the file's)
	FileName    string      `json:"file_name"`      // the file's name, with its extension
	Data        []byte      `json:"-"`              // the file: at most 10 MB, of an allowed type (CheckFile)
	Folder      string      `json:"folder,omitempty"`
	Description string      `json:"description,omitempty"`
	Links       []RecordRef `json:"links,omitempty"` // leads, accounts, contacts, deals to link it to
	Key         string      `json:"key"`             // required: the same key within 7 days adds nothing
}

// FileNew is a file to put on a record (AttachFile): in an asset's photos or documents, or posted
// on the history of a lead, account, contact, deal or asset.
type FileNew struct {
	On       RecordRef `json:"on"`
	Field    string    `json:"field,omitempty"` // an asset's "photos" or "documents"; "": posted on the history
	Note     string    `json:"note,omitempty"`  // the post's words (default: the file's name)
	FileName string    `json:"file_name"`
	Data     []byte    `json:"-"`
	Key      string    `json:"key"` // required: the same key within 7 days adds nothing
}

// Added is what AddDocument or AttachFile put in: the Document (or the post on the history, or the
// record whose field holds it) and its file. Already: its key was used before; nothing now.
type Added struct {
	ID      string `json:"id"`
	FileID  string `json:"file_id"`
	Already bool   `json:"already,omitempty"`
}

// DocumentChange changes a Document: its name, its folder, and the records it is linked to.
type DocumentChange struct {
	Name   string      `json:"name,omitempty"`
	Folder *string     `json:"folder,omitempty"` // a folder's id; "" takes it out of its folder
	Link   []RecordRef `json:"link,omitempty"`
	Unlink []RecordRef `json:"unlink,omitempty"`
}

// File is a file's content (FileInfo.ID; an email's attachment too), at most 10 MB: a larger one
// is refused. Only a file the connection may read: a Document's, one on a record (documents.read),
// or an attachment of an email in a shared inbox (emails.read).
func (c *Ctx) File(id string) ([]byte, error) {
	status, b, err := c.b.Call(c, http.MethodGet, "/files/"+url.PathEscape(id), "", nil, MaxFile+1)
	if err != nil {
		return nil, err
	}
	if status/100 != 2 {
		return nil, ServiceError(status, b)
	}
	if len(b) > MaxFile {
		return nil, fmt.Errorf("%w: a file over %d MB", ErrNotAllowed, MaxFile>>20)
	}
	return b, nil
}

// Files are a record's files (documents.read), oldest first: the Documents linked to it, an
// asset's photos and documents, and the files posted on its history. At most 500.
func (c *Ctx) Files(on RecordRef) ([]FileInfo, error) {
	var out struct {
		Files []FileInfo `json:"files"`
	}
	err := c.api(http.MethodGet, "/files?"+url.Values{"type": {on.Type}, "id": {on.ID}}.Encode(), nil, &out)
	return out.Files, err
}

// Documents are the Documents added after cursor (documents.read), oldest first, at most 100, and
// the cursor to ask from next (the same one when there were none). "" starts with the oldest.
func (c *Ctx) Documents(q DocumentQuery, cursor string) (docs []Document, next string, err error) {
	var out struct {
		Documents []Document `json:"documents"`
		Next      string     `json:"next"`
	}
	v := url.Values{"cursor": {cursor}}
	if q.Folder != "" {
		v.Set("folder", q.Folder)
	}
	if q.On.ID != "" {
		v.Set("type", q.On.Type)
		v.Set("id", q.On.ID)
	}
	if err = c.api(http.MethodGet, "/documents?"+v.Encode(), nil, &out); err != nil {
		return nil, cursor, err
	}
	return out.Documents, out.Next, nil
}

// Folders are the Documents' folders (documents.read).
func (c *Ctx) Folders() ([]Folder, error) {
	var out struct {
		Folders []Folder `json:"folders"`
	}
	err := c.api(http.MethodGet, "/folders", nil, &out)
	return out.Folders, err
}

// AddDocument keeps a file as a Document (documents.write), linked to the records given, through
// the CRM: on their history as from the connection, and on the connection's card with Undo. Its
// bytes count toward the plan's storage and the connection's daily budget (budgets.documents.write,
// in MB): a used-up budget is a LaterError until midnight, full storage a refusal.
func (c *Ctx) AddDocument(d DocumentNew) (*Added, error) {
	if err := checkPut(d.FileName, d.Data, d.Key); err != nil {
		return nil, err
	}
	var out Added
	if err := c.upload("/documents", d, d.FileName, d.Data, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// AttachFile puts a file on a record (documents.write): in an asset's photos (a JPEG of at most
// 3 MB) or documents (a PDF or a JPEG; a PDF over 5 MB is made smaller, or refused when it can't
// be), as a person's upload is; or posted on the record's history. Counted as AddDocument's.
func (c *Ctx) AttachFile(f FileNew) (*Added, error) {
	if err := checkPut(f.FileName, f.Data, f.Key); err != nil {
		return nil, err
	}
	var out Added
	if err := c.upload("/files", f, f.FileName, f.Data, &out); err != nil {
		return nil, err
	}
	return &out, nil
}

// ChangeDocument renames a Document, moves it to a folder, links it to records or unlinks it
// (documents.write). Each change is on the history and on the card, with Undo.
func (c *Ctx) ChangeDocument(id string, ch DocumentChange) error {
	return c.api(http.MethodPatch, "/documents/"+url.PathEscape(id), ch, nil)
}

// DeleteDocument moves a Document to the CRM's bin (documents.write): Undo on the connection's
// card brings it back for 30 days.
func (c *Ctx) DeleteDocument(id string) error {
	return c.api(http.MethodDelete, "/documents/"+url.PathEscape(id), nil, nil)
}

func checkPut(name string, data []byte, key string) error {
	switch {
	case !StoreKeyOK(key):
		return fmt.Errorf("%w: a key is required (lower-case letters, digits and . _ -, up to 64)", ErrNotAllowed)
	case strings.TrimSpace(name) == "":
		return fmt.Errorf("%w: the file's name is required", ErrNotAllowed)
	case len(data) == 0:
		return fmt.Errorf("%w: the file is empty", ErrNotAllowed)
	case len(data) > MaxFile:
		return fmt.Errorf("%w: a file over %d MB", ErrNotAllowed, MaxFile>>20)
	}
	_, _, err := CheckFile(name, data)
	return err
}

// upload sends a file with what to do with it: a form with "meta" (JSON) and "file".
func (c *Ctx) upload(sub string, meta any, name string, data []byte, out any) error {
	var body bytes.Buffer
	mw := multipart.NewWriter(&body)
	mp, err := mw.CreatePart(textproto.MIMEHeader{"Content-Disposition": {`form-data; name="meta"`},
		"Content-Type": {"application/json"}})
	if err != nil {
		return err
	}
	if err := json.NewEncoder(mp).Encode(meta); err != nil {
		return err
	}
	fp, err := mw.CreateFormFile("file", path.Base(strings.ReplaceAll(name, "\\", "/")))
	if err != nil {
		return err
	}
	if _, err := fp.Write(data); err != nil {
		return err
	}
	if err := mw.Close(); err != nil {
		return err
	}
	status, b, err := c.b.Call(c, http.MethodPost, sub, mw.FormDataContentType(), body.Bytes(), 1<<20)
	if err != nil {
		return err
	}
	if status/100 != 2 {
		return ServiceError(status, b)
	}
	if out == nil {
		return nil
	}
	return json.Unmarshal(b, out)
}

// --- what may be put in ---

// fileKinds: the types allowed, and the extensions a file of each may have (the first is given
// to one whose name has none of them).
var fileKinds = map[string][]string{
	"image/jpeg":      {".jpg", ".jpeg"},
	"image/png":       {".png"},
	"image/webp":      {".webp"},
	"image/gif":       {".gif"},
	"application/pdf": {".pdf"},
	"application/vnd.openxmlformats-officedocument.wordprocessingml.document":   {".docx"},
	"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet":         {".xlsx"},
	"application/vnd.openxmlformats-officedocument.presentationml.presentation": {".pptx"},
	"application/vnd.oasis.opendocument.text":                                   {".odt"},
	"application/vnd.oasis.opendocument.spreadsheet":                            {".ods"},
	"application/vnd.oasis.opendocument.presentation":                           {".odp"},
	"application/msword":            {".doc"},
	"application/vnd.ms-excel":      {".xls"},
	"application/vnd.ms-powerpoint": {".ppt"},
	"text/plain":                    {".txt"},
	"text/csv":                      {".csv"},
}

const allowedFiles = "images (JPEG, PNG, WebP, GIF), PDF, office documents (Word, Excel, PowerPoint, OpenDocument), text or CSV"

// CheckFile says what a file is by its content (its name only tells the old Office formats and CSV
// apart), and the name it is kept under: without folders, with an extension of what it is. Only
// the types above: never a program, a script, a web page, an archive or an Office file with macros
// (ErrNotAllowed).
func CheckFile(name string, data []byte) (typ, keptAs string, err error) {
	name = strings.TrimSpace(path.Base(strings.ReplaceAll(name, "\\", "/")))
	if name == "" || name == "." || name == "/" {
		name = "file"
	}
	if r := []rune(name); len(r) > 150 {
		name = string(r[len(r)-150:])
	}
	ext := strings.ToLower(path.Ext(name))
	no := func(why string) (string, string, error) {
		return "", "", fmt.Errorf("%w: %s; a file must be one of %s", ErrNotAllowed, why, allowedFiles)
	}
	switch {
	case len(data) == 0:
		return no("it is empty")
	case bytes.HasPrefix(data, []byte{0xFF, 0xD8, 0xFF}):
		typ = "image/jpeg"
	case bytes.HasPrefix(data, []byte("\x89PNG\r\n\x1a\n")):
		typ = "image/png"
	case bytes.HasPrefix(data, []byte("GIF87a")) || bytes.HasPrefix(data, []byte("GIF89a")):
		typ = "image/gif"
	case len(data) >= 12 && string(data[:4]) == "RIFF" && string(data[8:12]) == "WEBP":
		typ = "image/webp"
	case bytes.HasPrefix(data, []byte("%PDF-")):
		typ = "application/pdf"
	case bytes.HasPrefix(data, []byte("PK\x03\x04")):
		var why string
		if typ, why = officeZip(data); typ == "" {
			return no(why)
		}
	case bytes.HasPrefix(data, []byte{0xD0, 0xCF, 0x11, 0xE0, 0xA1, 0xB1, 0x1A, 0xE1}):
		switch ext {
		case ".doc":
			typ = "application/msword"
		case ".xls":
			typ = "application/vnd.ms-excel"
		case ".ppt":
			typ = "application/vnd.ms-powerpoint"
		default:
			return no("an old Office file must be named .doc, .xls or .ppt")
		}
	default:
		if !plainText(data) {
			return no("that kind of file isn't allowed")
		}
		switch ext {
		case ".csv":
			typ = "text/csv"
		case ".txt", "":
			typ = "text/plain"
		default:
			return no("a text file must be .txt or .csv")
		}
	}
	exts := fileKinds[typ]
	for _, e := range exts {
		if ext == e {
			return typ, name, nil
		}
	}
	return typ, name + exts[0], nil
}

// officeZip tells a Word, Excel or PowerPoint file (or an OpenDocument one) from another ZIP: its
// type, or "" and why not.
func officeZip(data []byte) (string, string) {
	zr, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		return "", "it is a broken ZIP file"
	}
	has := map[string]bool{}
	for _, f := range zr.File {
		n := strings.ToLower(f.Name)
		if strings.HasSuffix(n, "vbaproject.bin") || strings.HasSuffix(n, ".exe") || strings.HasSuffix(n, ".dll") {
			return "", "an Office file with macros or programs isn't allowed"
		}
		has[n] = true
	}
	if has["[content_types].xml"] {
		switch {
		case has["word/document.xml"]:
			return "application/vnd.openxmlformats-officedocument.wordprocessingml.document", ""
		case has["xl/workbook.xml"]:
			return "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet", ""
		case has["ppt/presentation.xml"]:
			return "application/vnd.openxmlformats-officedocument.presentationml.presentation", ""
		}
	}
	if len(zr.File) > 0 && zr.File[0].Name == "mimetype" {
		if rc, err := zr.File[0].Open(); err == nil {
			b, _ := io.ReadAll(io.LimitReader(rc, 100))
			rc.Close()
			if t := string(b); fileKinds[t] != nil && strings.HasPrefix(t, "application/vnd.oasis.opendocument.") {
				return t, ""
			}
		}
	}
	return "", "a ZIP file (other than a Word, Excel or PowerPoint one) isn't allowed"
}

// plainText: UTF-8 text with no control characters but tabs and line ends (a BOM allowed).
func plainText(b []byte) bool {
	b = bytes.TrimPrefix(b, []byte("\xEF\xBB\xBF"))
	if !utf8.Valid(b) {
		return false
	}
	for _, c := range b {
		if c < 0x20 && c != '\t' && c != '\n' && c != '\r' && c != '\f' {
			return false
		}
	}
	return true
}
