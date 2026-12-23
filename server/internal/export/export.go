// Package export builds Export My Data: one zip of a person's own data and the shared records they can
// read right now, in open formats, with a manifest of checksums and an index that opens offline.
//
// Every record is read through the same services the screens use, as the person asking, so the export
// holds nothing the person could not see on screen. Other people's private records, credentials,
// encryption keys and integration secrets are never read. It is not a backup (see backup).
package export

import (
	"archive/zip"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/csv"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"html"
	"io"
	"path"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/albums"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// ErrBad is returned for a request that names no module, an unknown one or a bad date.
var ErrBad = errors.New("Choose at least one thing to export, and use dates like 2026-12-25.")

// Module ids, in the order they are listed.
const (
	ModTasks     = "tasks"
	ModCalendars = "calendars"
	ModContacts  = "contacts"
	ModAlbums    = "albums"
)

type moduleInfo struct{ id, label, formats string }

var modules = []moduleInfo{
	{ModTasks, "Tasks, checklists, chores and routines", "CSV and JSON"},
	{ModCalendars, "Calendars and events", "iCalendar (.ics)"},
	{ModContacts, "Contacts", "vCard (.vcf)"},
	{ModAlbums, "Photo albums", "the original pictures, with a captions list"},
}

// Tasks is what the export reads from the task service.
type Tasks interface {
	List(ctx context.Context, a records.Actor, tab string) ([]tasks.Task, error)
}

// Calendars is what the export reads from the calendar service.
type Calendars interface {
	ListCalendars(ctx context.Context, a records.Actor) ([]calendar.Calendar, error)
	CalendarICS(ctx context.Context, a records.Actor, calendarID string) (string, error)
}

// Contacts is what the export reads from the contact service.
type Contacts interface {
	Contacts(ctx context.Context, a records.Actor) ([]profiles.Contact, error)
	ExportVCard(ctx context.Context, a records.Actor, id string, withNotes bool) (string, error)
}

// Albums is what the export reads from the photo albums.
type Albums interface {
	Albums(ctx context.Context, a records.Actor) ([]albums.Album, error)
	Photos(ctx context.Context, a records.Actor, albumID string) ([]albums.Photo, error)
}

// Files is what the export reads from the file store. It opens a file only if the person may read it.
type Files interface {
	Info(ctx context.Context, a records.Actor, id string) (blobs.Blob, error)
	Open(ctx context.Context, a records.Actor, id string) (blobs.Blob, io.ReadCloser, error)
}

// Service builds exports. A nil source leaves its module out.
type Service struct {
	Tasks     Tasks
	Calendars Calendars
	Contacts  Contacts
	Albums    Albums
	Files     Files
	// Member answers the actor's membership id in their group, so records written by others are marked shared.
	Member func(ctx context.Context, a records.Actor) (string, error)
	Now    func() time.Time
}

// Request names what to export. From and To (2026-12-25) limit tasks by the day they were made; calendars
// and contacts are always whole.
type Request struct {
	Modules  []string
	From, To string
}

// Line is one module in a preview.
type Line struct {
	ID, Label, Formats string
	Count              int
	Bytes              int64 // the size of the files, where the module holds files
	Note               string
}

// Preview says what an export would hold and what it leaves out, before any file is made.
type Preview struct {
	Included []Line
	Excluded []string
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

func (s *Service) available(id string) bool {
	switch id {
	case ModTasks:
		return s.Tasks != nil
	case ModCalendars:
		return s.Calendars != nil
	case ModContacts:
		return s.Contacts != nil
	case ModAlbums:
		return s.Albums != nil && s.Files != nil
	}
	return false
}

func (r Request) check(s *Service) (map[string]bool, error) {
	if len(r.Modules) == 0 {
		return nil, ErrBad
	}
	want := map[string]bool{}
	for _, m := range r.Modules {
		if !s.available(m) {
			return nil, ErrBad
		}
		want[m] = true
	}
	for _, d := range []string{r.From, r.To} {
		if d != "" {
			if _, err := time.Parse("2006-01-02", d); err != nil {
				return nil, ErrBad
			}
		}
	}
	return want, nil
}

func inRange(r Request, t time.Time) bool {
	day := t.UTC().Format("2006-01-02")
	return (r.From == "" || day >= r.From) && (r.To == "" || day <= r.To)
}

func (s *Service) taskList(ctx context.Context, a records.Actor, r Request) ([]tasks.Task, error) {
	var all []tasks.Task
	for _, tab := range tasks.Tabs {
		list, err := s.Tasks.List(ctx, a, tab)
		if err != nil {
			return nil, err
		}
		for _, t := range list {
			if inRange(r, t.CreatedAt) {
				all = append(all, t)
			}
		}
	}
	return all, nil
}

// Excluded is what no export holds, said in the preview.
var excluded = []string{
	"Other people's private records",
	"Passwords, sign-in sessions and device tokens",
	"Encryption keys and integration secrets",
	"Health, money and location (still being built)",
	"Files attached to records other than photo albums (still being built)",
}

// Preview counts what the person's export would hold.
func (s *Service) Preview(ctx context.Context, a records.Actor, r Request) (Preview, error) {
	want, err := r.check(s)
	if err != nil {
		return Preview{}, err
	}
	p := Preview{Excluded: excluded}
	for _, m := range modules {
		if !want[m.id] {
			continue
		}
		l := Line{ID: m.id, Label: m.label, Formats: m.formats}
		switch m.id {
		case ModTasks:
			list, err := s.taskList(ctx, a, r)
			if err != nil {
				return Preview{}, err
			}
			l.Count = len(list)
			if r.From != "" || r.To != "" {
				l.Note = "Limited to what was made in the dates you chose."
			}
		case ModCalendars:
			cs, err := s.Calendars.ListCalendars(ctx, a)
			if err != nil {
				return Preview{}, err
			}
			l.Count = len(cs)
			if r.From != "" || r.To != "" {
				l.Note = "Whole calendars; the dates you chose do not limit them."
			}
		case ModContacts:
			cs, err := s.Contacts.Contacts(ctx, a)
			if err != nil {
				return Preview{}, err
			}
			l.Count = len(cs)
		case ModAlbums:
			ps, err := s.albumPhotos(ctx, a)
			if err != nil {
				return Preview{}, err
			}
			l.Count = len(ps)
			for _, p := range ps {
				l.Bytes += p.info.Size
			}
		}
		p.Included = append(p.Included, l)
	}
	return p, nil
}

type fileEntry struct {
	Path   string `json:"path"`
	Size   int    `json:"size"`
	SHA256 string `json:"sha256"`
	Note   string `json:"note,omitempty"`
}

type bundle struct {
	zw    *zip.Writer
	files []fileEntry
	now   time.Time
}

func (b *bundle) add(path, note string, data []byte) error {
	w, err := b.zw.CreateHeader(&zip.FileHeader{Name: path, Method: zip.Deflate, Modified: b.now})
	if err != nil {
		return err
	}
	if _, err := w.Write(data); err != nil {
		return err
	}
	sum := sha256.Sum256(data)
	b.files = append(b.files, fileEntry{Path: path, Size: len(data), SHA256: hex.EncodeToString(sum[:]), Note: note})
	return nil
}

// safe makes a name that is fine as a file name on any computer.
func safe(name string) string {
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '/' || r == '\\' || r == ':' || r == '*' || r == '?' || r == '"' || r == '<' || r == '>' || r == '|' || r < 32:
			b.WriteRune('-')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.Trim(strings.TrimSpace(b.String()), ".")
	if len(out) > 60 {
		out = strings.TrimSpace(out[:60])
	}
	if out == "" {
		return "untitled"
	}
	return out
}

type taskOut struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	Title      string   `json:"title"`
	Notes      string   `json:"notes,omitempty"`
	Priority   string   `json:"priority,omitempty"`
	Status     string   `json:"status"`
	Start      string   `json:"start,omitempty"`
	Due        string   `json:"due,omitempty"`
	Items      []string `json:"items,omitempty"`
	Made       string   `json:"made"`
	Completed  string   `json:"completed,omitempty"`
	Visibility string   `json:"visibility"` // "yours" or "shared with you"
}

// Write builds the zip for the person and writes it to w.
func (s *Service) Write(ctx context.Context, a records.Actor, r Request, w io.Writer) error {
	want, err := r.check(s)
	if err != nil {
		return err
	}
	mine := ""
	if s.Member != nil {
		if mine, err = s.Member(ctx, a); err != nil {
			return err
		}
	}
	b := &bundle{zw: zip.NewWriter(w), now: s.now()}
	counts := map[string]int{}

	if want[ModTasks] {
		list, err := s.taskList(ctx, a, r)
		if err != nil {
			return err
		}
		counts[ModTasks] = len(list)
		out := make([]taskOut, 0, len(list))
		for _, t := range list {
			o := taskOut{ID: t.ID, Kind: t.Kind, Title: t.Title, Notes: t.Notes, Priority: t.Priority, Status: t.Status, Start: t.Start, Due: t.Due,
				Made: t.CreatedAt.UTC().Format(time.RFC3339), Completed: t.CompletedAt, Visibility: "shared with you"}
			if t.Owner == mine || t.Private {
				o.Visibility = "yours"
			}
			for _, it := range t.Items {
				o.Items = append(o.Items, it.Text)
			}
			out = append(out, o)
		}
		js, _ := json.MarshalIndent(out, "", "  ")
		if err := b.add("tasks/tasks.json", "", append(js, '\n')); err != nil {
			return err
		}
		var cb bytes.Buffer
		cw := csv.NewWriter(&cb)
		_ = cw.Write([]string{"kind", "title", "status", "priority", "start", "due", "made", "completed", "visibility", "items", "notes"})
		for _, o := range out {
			_ = cw.Write([]string{o.Kind, o.Title, o.Status, o.Priority, o.Start, o.Due, o.Made, o.Completed, o.Visibility, strings.Join(o.Items, "; "), o.Notes})
		}
		cw.Flush()
		if err := b.add("tasks/tasks.csv", "", cb.Bytes()); err != nil {
			return err
		}
	}

	if want[ModCalendars] {
		cs, err := s.Calendars.ListCalendars(ctx, a)
		if err != nil {
			return err
		}
		counts[ModCalendars] = len(cs)
		used := map[string]int{}
		for _, c := range cs {
			ics, err := s.Calendars.CalendarICS(ctx, a, c.ID)
			if err != nil {
				return err
			}
			name := safe(c.Name)
			used[name]++
			if used[name] > 1 {
				name = fmt.Sprintf("%s (%d)", name, used[name])
			}
			note := ""
			if c.Owner != mine && !c.Private {
				note = "shared with you"
			}
			if err := b.add("calendars/"+name+".ics", note, []byte(ics)); err != nil {
				return err
			}
		}
	}

	if want[ModContacts] {
		cs, err := s.Contacts.Contacts(ctx, a)
		if err != nil {
			return err
		}
		counts[ModContacts] = len(cs)
		var vb strings.Builder
		for _, c := range cs {
			v, err := s.Contacts.ExportVCard(ctx, a, c.ID, true)
			if err != nil {
				return err
			}
			vb.WriteString(v)
		}
		if err := b.add("contacts/contacts.vcf", "", []byte(vb.String())); err != nil {
			return err
		}
	}

	if want[ModAlbums] {
		ps, err := s.albumPhotos(ctx, a)
		if err != nil {
			return err
		}
		counts[ModAlbums] = len(ps)
		type row struct{ Album, File, Caption, Taken, AddedBy string }
		var list []row
		used := map[string]int{}
		for _, p := range ps {
			rc := func() (io.ReadCloser, error) { _, rc, err := s.Files.Open(ctx, a, p.photo.BlobID); return rc, err }
			dir := safe(p.album.Name)
			name := safe(strings.TrimSuffix(p.info.Name, path.Ext(p.info.Name)))
			if p.photo.Caption != "" {
				name = safe(p.photo.Caption)
			}
			ext := path.Ext(p.info.Name)
			key := dir + "/" + name + ext
			used[key]++
			if used[key] > 1 {
				name = fmt.Sprintf("%s (%d)", name, used[key])
			}
			note := ""
			if p.album.Owner != mine {
				note = "shared with you"
			}
			body, err := rc()
			if err != nil {
				return err
			}
			err = b.addStream("albums/"+dir+"/"+name+ext, note, body)
			body.Close()
			if err != nil {
				return err
			}
			list = append(list, row{Album: p.album.Name, File: dir + "/" + name + ext, Caption: p.photo.Caption, Taken: p.photo.Taken, AddedBy: p.photo.Author})
		}
		js, _ := json.MarshalIndent(list, "", "  ")
		if err := b.add("albums/photos.json", "", append(js, '\n')); err != nil {
			return err
		}
	}

	made := b.now.Format(time.RFC3339)
	mods := make([]string, 0, len(want))
	for _, m := range modules {
		if want[m.id] {
			mods = append(mods, m.id)
		}
	}
	index := indexHTML(made, r, counts)
	if err := b.add("index.html", "", []byte(index)); err != nil {
		return err
	}
	if err := b.add("README.txt", "", []byte(readme(made))); err != nil {
		return err
	}
	sort.Slice(b.files, func(i, j int) bool { return b.files[i].Path < b.files[j].Path })
	man, _ := json.MarshalIndent(map[string]any{
		"format": "famlogic-export", "version": 1, "made": made, "modules": mods, "from": r.From, "to": r.To,
		"counts": counts, "excluded": excluded, "files": b.files, "checksum": "sha256 of each file's bytes, as stored in this archive",
	}, "", "  ")
	mw, err := b.zw.CreateHeader(&zip.FileHeader{Name: "manifest.json", Method: zip.Deflate, Modified: b.now}) // last, so it lists every other file
	if err != nil {
		return err
	}
	if _, err := mw.Write(append(man, '\n')); err != nil {
		return err
	}
	return b.zw.Close()
}

func readme(made string) string {
	return "This folder is an export from FamLogic, made " + made + ".\n\n" +
		"Open index.html in a web browser to see what is here. Nothing needs the internet or FamLogic to be read.\n" +
		"manifest.json lists every file with a SHA-256 checksum so you can tell if one has changed.\n" +
		"It holds your own records and the shared records you could read when it was made. It does not hold other people's private records, passwords, encryption keys or integration secrets.\n" +
		"It is not a backup. To keep a copy of the whole server, use the server's backups.\n"
}

func indexHTML(made string, r Request, counts map[string]int) string {
	var rows strings.Builder
	for _, m := range modules {
		if n, ok := counts[m.id]; ok {
			fmt.Fprintf(&rows, "<li><strong>%s</strong>: %d (%s)</li>\n", html.EscapeString(m.label), n, html.EscapeString(m.formats))
		}
	}
	return "<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>FamLogic export</title></head><body>\n" +
		"<h1>FamLogic export</h1>\n<p>Made " + html.EscapeString(made) + ". It holds your own records and the shared records you could read then.</p>\n<ul>\n" + rows.String() + "</ul>\n" +
		"<p>See <a href=\"README.txt\">README.txt</a> for what is left out, and <a href=\"manifest.json\">manifest.json</a> for the checksum of every file.</p>\n</body></html>\n"
}

type albumPhoto struct {
	album albums.Album
	photo albums.Photo
	info  blobs.Blob
}

// albumPhotos lists every picture in the albums the person can read, with its file details.
func (s *Service) albumPhotos(ctx context.Context, a records.Actor) ([]albumPhoto, error) {
	als, err := s.Albums.Albums(ctx, a)
	if err != nil {
		return nil, err
	}
	var out []albumPhoto
	for _, al := range als {
		ps, err := s.Albums.Photos(ctx, a, al.ID)
		if err != nil {
			return nil, err
		}
		for _, p := range ps {
			info, err := s.Files.Info(ctx, a, p.BlobID)
			if err != nil {
				return nil, err
			}
			out = append(out, albumPhoto{album: al, photo: p, info: info})
		}
	}
	return out, nil
}

// addStream writes a file stored as it is (pictures are already compressed) and records its checksum as it goes.
func (b *bundle) addStream(path, note string, src io.Reader) error {
	w, err := b.zw.CreateHeader(&zip.FileHeader{Name: path, Method: zip.Store, Modified: b.now})
	if err != nil {
		return err
	}
	h := sha256.New()
	n, err := io.Copy(io.MultiWriter(w, h), src)
	if err != nil {
		return err
	}
	b.files = append(b.files, fileEntry{Path: path, Size: int(n), SHA256: hex.EncodeToString(h.Sum(nil)), Note: note})
	return nil
}
