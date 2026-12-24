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
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/albums"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/homelayout"
	"github.com/pretendgineering/famlogic/server/internal/meetings"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/recipes"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/settings"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/trips"
)

// ErrBad is returned for a request that names no module, an unknown one or a bad date.
var ErrBad = errors.New("Choose at least one thing to export, and use dates like 2026-12-25.")

// Module ids, in the order they are listed.
const (
	ModTasks     = "tasks"
	ModCalendars = "calendars"
	ModContacts  = "contacts"
	ModAlbums    = "albums"
	ModMeetings  = "meetings"
	ModRecipes   = "recipes"
	ModTrips     = "trips"
	ModPrefs     = "preferences"
)

type moduleInfo struct{ id, label, formats string }

var modules = []moduleInfo{
	{ModTasks, "Tasks, checklists, chores and routines", "CSV and JSON"},
	{ModCalendars, "Calendars and events", "iCalendar (.ics)"},
	{ModContacts, "Contacts", "vCard (.vcf)"},
	{ModAlbums, "Photo albums", "the original pictures, with a captions list"},
	{ModMeetings, "Family meetings: topics, notes, jobs and minutes", "Markdown"},
	{ModRecipes, "Recipes", "Markdown"},
	{ModTrips, "Trips: itinerary and the bookings you may read", "Markdown"},
	{ModPrefs, "Your preferences and saved Home layouts", "JSON"},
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

// Meetings is what the export reads from Family Meetings.
type Meetings interface {
	List(ctx context.Context, a records.Actor) ([]meetings.Meeting, error)
}

// Recipes is what the export reads from the recipe book. It lists only recipes the person may read.
type Recipes interface {
	List(ctx context.Context, a records.Actor) ([]recipes.Recipe, error)
}

// Trips is what the export reads from trip planning. Each call answers only what the person may read, so a
// booking they may not see (its confirmation number) is never in the export.
type Trips interface {
	Trips(ctx context.Context, a records.Actor) ([]trips.Trip, error)
	Itinerary(ctx context.Context, a records.Actor, tripID string) ([]trips.Stop, error)
	Bookings(ctx context.Context, a records.Actor, tripID string) ([]trips.Booking, error)
}

// Preferences is what the export reads for a person's own choices and saved Homes. It is asked for the
// person's own membership only; a Group Admin's locks and the defaults are not theirs and stay out.
type Preferences interface {
	Mine(ctx context.Context, groupID, membershipID string) ([]settings.Entry, error)
	Saved(ctx context.Context, membershipID string) ([]homelayout.Saved, error)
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
	Meetings  Meetings
	Recipes   Recipes
	Trips     Trips
	Prefs     Preferences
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
	case ModMeetings:
		return s.Meetings != nil
	case ModRecipes:
		return s.Recipes != nil
	case ModTrips:
		return s.Trips != nil
	case ModPrefs:
		return s.Prefs != nil && s.Member != nil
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
			ps, _, err := s.albumPhotos(ctx, a)
			if err != nil {
				return Preview{}, err
			}
			l.Count = len(ps)
			for _, p := range ps {
				l.Bytes += p.info.Size
			}
		case ModMeetings:
			ms, off, err := s.meetingList(ctx, a)
			if err != nil {
				return Preview{}, err
			}
			l.Count = len(ms)
			if off {
				l.Note = "Family meetings are switched off for this group."
			}
		case ModRecipes:
			rs, err := s.Recipes.List(ctx, a)
			if err != nil && !errors.Is(err, recipes.ErrNotAllowed) {
				return Preview{}, err
			}
			l.Count = len(rs)
		case ModTrips:
			ts, err := s.Trips.Trips(ctx, a)
			if err != nil && !errors.Is(err, trips.ErrNotAllowed) {
				return Preview{}, err
			}
			l.Count = len(ts)
		case ModPrefs:
			me, err := s.Member(ctx, a)
			if err != nil {
				return Preview{}, err
			}
			ch, err := s.Prefs.Mine(ctx, a.GroupID, me)
			if err != nil {
				return Preview{}, err
			}
			hs, err := s.Prefs.Saved(ctx, me)
			if err != nil {
				return Preview{}, err
			}
			l.Count = len(ch) + len(hs)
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

// Skipped is a file the export could not include, with the reason. One damaged or missing file never
// stops the rest; it is listed in the manifest and the README, and counted in Result.
type Skipped struct {
	What, Why string
}

// Result is what a finished export tells the caller.
type Result struct{ Skipped []Skipped }

// Write builds the zip for the person and writes it to w.
func (s *Service) Write(ctx context.Context, a records.Actor, r Request, w io.Writer) (Result, error) {
	var res Result
	err := s.write(ctx, a, r, w, &res)
	return res, err
}

func (s *Service) write(ctx context.Context, a records.Actor, r Request, w io.Writer, res *Result) error {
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
		ps, skipped, err := s.albumPhotos(ctx, a)
		if err != nil {
			return err
		}
		res.Skipped = append(res.Skipped, skipped...)
		type row struct{ Album, File, Caption, Taken, AddedBy string }
		var list []row
		used := map[string]int{}
		for _, p := range ps {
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
			full := "albums/" + dir + "/" + name + ext
			note := ""
			if p.album.Owner != mine {
				note = "shared with you"
			}
			if why := s.addPicture(ctx, a, b, full, note, p.photo.BlobID); why != "" {
				res.Skipped = append(res.Skipped, Skipped{What: p.album.Name + ": " + full, Why: why})
				continue
			}
			list = append(list, row{Album: p.album.Name, File: dir + "/" + name + ext, Caption: p.photo.Caption, Taken: p.photo.Taken, AddedBy: p.photo.Author})
		}
		counts[ModAlbums] = len(list)
		js, _ := json.MarshalIndent(list, "", "  ")
		if err := b.add("albums/photos.json", "", append(js, '\n')); err != nil {
			return err
		}
	}

	if want[ModMeetings] {
		ms, _, err := s.meetingList(ctx, a)
		if err != nil {
			return err
		}
		counts[ModMeetings] = len(ms)
		used := map[string]int{}
		for _, m := range ms {
			name := safe(strings.TrimSpace(m.Scheduled + " " + m.Title))
			used[name]++
			if used[name] > 1 {
				name = fmt.Sprintf("%s (%d)", name, used[name])
			}
			note := ""
			if m.Organizer != mine {
				note = "shared with you"
			}
			if err := b.add("meetings/"+name+".md", note, []byte(meetingMarkdown(m))); err != nil {
				return err
			}
		}
	}

	if want[ModRecipes] {
		rs, err := s.Recipes.List(ctx, a)
		if err != nil && !errors.Is(err, recipes.ErrNotAllowed) {
			return err
		}
		counts[ModRecipes] = len(rs)
		used := map[string]int{}
		for _, r := range rs {
			name := safe(r.Title)
			used[name]++
			if used[name] > 1 {
				name = fmt.Sprintf("%s (%d)", name, used[name])
			}
			note := ""
			if r.OwnerID != mine {
				note = "shared with you"
			}
			if err := b.add("recipes/"+name+".md", note, []byte(recipeMarkdown(r))); err != nil {
				return err
			}
		}
	}

	if want[ModTrips] {
		ts, err := s.Trips.Trips(ctx, a)
		if err != nil && !errors.Is(err, trips.ErrNotAllowed) {
			return err
		}
		counts[ModTrips] = len(ts)
		used := map[string]int{}
		for _, t := range ts {
			stops, err := s.Trips.Itinerary(ctx, a, t.ID)
			if err != nil && !errors.Is(err, trips.ErrNotAllowed) {
				return err
			}
			books, err := s.Trips.Bookings(ctx, a, t.ID)
			if err != nil && !errors.Is(err, trips.ErrNotAllowed) {
				return err
			}
			name := safe(strings.TrimSpace(t.Start + " " + t.Name))
			used[name]++
			if used[name] > 1 {
				name = fmt.Sprintf("%s (%d)", name, used[name])
			}
			note := ""
			if t.Owner != mine {
				note = "shared with you"
			}
			if err := b.add("trips/"+name+".md", note, []byte(tripMarkdown(t, stops, books))); err != nil {
				return err
			}
		}
	}

	if want[ModPrefs] {
		ch, err := s.Prefs.Mine(ctx, a.GroupID, mine)
		if err != nil {
			return err
		}
		hs, err := s.Prefs.Saved(ctx, mine)
		if err != nil {
			return err
		}
		counts[ModPrefs] = len(ch) + len(hs)
		data, _ := json.MarshalIndent(map[string]any{"settings": ch}, "", "  ")
		if err := b.add("preferences/settings.json", "", data); err != nil {
			return err
		}
		for _, h := range hs {
			data, _ := json.MarshalIndent(h.Layout, "", "  ")
			if err := b.add("preferences/home-"+h.Surface+"-"+h.Mode+".json", "", data); err != nil {
				return err
			}
		}
	}

	made := b.now.Format(time.RFC3339)
	mods := make([]string, 0, len(want))
	for _, m := range modules {
		if want[m.id] {
			mods = append(mods, m.id)
		}
	}
	index := indexHTML(made, r, counts, res.Skipped)
	if err := b.add("index.html", "", []byte(index)); err != nil {
		return err
	}
	if err := b.add("README.txt", "", []byte(readme(made, res.Skipped))); err != nil {
		return err
	}
	sort.Slice(b.files, func(i, j int) bool { return b.files[i].Path < b.files[j].Path })
	man, _ := json.MarshalIndent(map[string]any{
		"format": "famlogic-export", "version": 1, "made": made, "modules": mods, "from": r.From, "to": r.To,
		"counts": counts, "excluded": excluded, "notIncluded": skippedOrEmpty(res.Skipped), "files": b.files, "checksum": "sha256 of each file's bytes, as stored in this archive",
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

func skippedOrEmpty(sk []Skipped) []map[string]string {
	out := []map[string]string{}
	for _, x := range sk {
		out = append(out, map[string]string{"what": x.What, "why": x.Why})
	}
	return out
}

func readme(made string, sk []Skipped) string {
	missing := ""
	if len(sk) > 0 {
		missing = "\nNOT INCLUDED: these could not be put in this export, and everything else was:\n"
		for _, x := range sk {
			missing += "  - " + x.What + " (" + x.Why + ")\n"
		}
	}
	return "This folder is an export from FamLogic, made " + made + ".\n" + missing + "\n" +
		"Open index.html in a web browser to see what is here. Nothing needs the internet or FamLogic to be read.\n" +
		"manifest.json lists every file with a SHA-256 checksum so you can tell if one has changed.\n" +
		"It holds your own records and the shared records you could read when it was made. It does not hold other people's private records, passwords, encryption keys or integration secrets.\n" +
		"It is not a backup. To keep a copy of the whole server, use the server's backups.\n"
}

func indexHTML(made string, r Request, counts map[string]int, sk []Skipped) string {
	var gone strings.Builder
	if len(sk) > 0 {
		gone.WriteString("<h2>Not included</h2>\n<p>These could not be put in this export. Everything else was.</p>\n<ul>\n")
		for _, x := range sk {
			fmt.Fprintf(&gone, "<li>%s (%s)</li>\n", html.EscapeString(x.What), html.EscapeString(x.Why))
		}
		gone.WriteString("</ul>\n")
	}
	var rows strings.Builder
	for _, m := range modules {
		if n, ok := counts[m.id]; ok {
			fmt.Fprintf(&rows, "<li><strong>%s</strong>: %d (%s)</li>\n", html.EscapeString(m.label), n, html.EscapeString(m.formats))
		}
	}
	return "<!doctype html>\n<html lang=\"en\"><head><meta charset=\"utf-8\"><title>FamLogic export</title></head><body>\n" +
		"<h1>FamLogic export</h1>\n<p>Made " + html.EscapeString(made) + ". It holds your own records and the shared records you could read then.</p>\n<ul>\n" + rows.String() + "</ul>\n" + gone.String() +
		"<p>See <a href=\"README.txt\">README.txt</a> for what is left out, and <a href=\"manifest.json\">manifest.json</a> for the checksum of every file.</p>\n</body></html>\n"
}

type albumPhoto struct {
	album albums.Album
	photo albums.Photo
	info  blobs.Blob
}

// albumPhotos lists every picture in the albums the person can read, with its file details. A picture whose
// file cannot be found is returned in skipped instead.
func (s *Service) albumPhotos(ctx context.Context, a records.Actor) ([]albumPhoto, []Skipped, error) {
	als, err := s.Albums.Albums(ctx, a)
	if err != nil {
		return nil, nil, err
	}
	var out []albumPhoto
	var skipped []Skipped
	for _, al := range als {
		ps, err := s.Albums.Photos(ctx, a, al.ID)
		if err != nil {
			return nil, nil, err
		}
		for _, p := range ps {
			info, err := s.Files.Info(ctx, a, p.BlobID)
			if err != nil {
				skipped = append(skipped, Skipped{What: al.Name + ": " + firstNonEmpty(p.Caption, "a picture"), Why: "its file was not found"})
				continue
			}
			out = append(out, albumPhoto{album: al, photo: p, info: info})
		}
	}
	return out, skipped, nil
}

func firstNonEmpty(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// addPicture copies one file to a temporary file first, which also proves it reads to the end without damage,
// and only then puts it in the zip. It returns why it could not, or "" when it did.
func (s *Service) addPicture(ctx context.Context, a records.Actor, b *bundle, name, note, blobID string) string {
	_, rc, err := s.Files.Open(ctx, a, blobID)
	if err != nil {
		return "its file could not be opened"
	}
	defer rc.Close()
	tmp, err := os.CreateTemp("", "famlogic-export-file-*")
	if err != nil {
		return "no room to prepare it"
	}
	defer os.Remove(tmp.Name())
	defer tmp.Close()
	if _, err := io.Copy(tmp, rc); err != nil {
		return "its file is damaged"
	}
	if _, err := tmp.Seek(0, io.SeekStart); err != nil {
		return "no room to prepare it"
	}
	if err := b.addStream(name, note, tmp); err != nil {
		return "it could not be added" // the zip itself failed; the caller's next write will report it
	}
	return ""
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

// meetingList reads the meetings the person can see; switched off is not an error, the part is just empty.
func (s *Service) meetingList(ctx context.Context, a records.Actor) ([]meetings.Meeting, bool, error) {
	ms, err := s.Meetings.List(ctx, a)
	if errors.Is(err, meetings.ErrOff) {
		return nil, true, nil
	}
	return ms, false, err
}

func recipeMarkdown(r recipes.Recipe) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\nServings: %d\n\n## Ingredients\n\n", r.Title, r.Servings)
	group := ""
	for _, in := range r.Ingredients {
		if in.Group != "" && in.Group != group {
			fmt.Fprintf(&b, "\n**%s**\n\n", in.Group)
		}
		group = in.Group
		line := in.Name
		switch {
		case in.ToTaste:
			line += ", to taste"
		case in.Quantity != nil:
			line = strings.TrimSpace(strconv.FormatFloat(*in.Quantity, 'f', -1, 64)+" "+in.Unit) + " " + line
		}
		if in.Note != "" {
			line += " (" + in.Note + ")"
		}
		fmt.Fprintf(&b, "- %s\n", line)
	}
	b.WriteString("\n## Steps\n\n")
	for i, st := range r.Steps {
		fmt.Fprintf(&b, "%d. %s\n", i+1, st)
	}
	if r.Notes != "" {
		fmt.Fprintf(&b, "\n## Notes\n\n%s\n", r.Notes)
	}
	if r.Source != "" {
		fmt.Fprintf(&b, "\nSource: %s\n", r.Source)
	}
	return b.String()
}

func tripMarkdown(t trips.Trip, stops []trips.Stop, books []trips.Booking) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", t.Name)
	if t.Destination != "" {
		fmt.Fprintf(&b, "Destination: %s\n\n", t.Destination)
	}
	if t.Start != "" {
		fmt.Fprintf(&b, "Dates: %s to %s\n\n", t.Start, t.End)
	}
	if len(t.Guests) > 0 {
		fmt.Fprintf(&b, "Guests: %s\n\n", strings.Join(t.Guests, ", "))
	}
	if t.Notes != "" {
		fmt.Fprintf(&b, "%s\n\n", t.Notes)
	}
	if len(stops) > 0 {
		b.WriteString("## Itinerary\n\n")
		day := "\x00"
		for _, st := range stops {
			if st.Day != day {
				day = st.Day
				h := st.Day
				if h == "" {
					h = "Not yet scheduled"
				}
				fmt.Fprintf(&b, "### %s\n\n", h)
			}
			line := st.Title
			if st.Start != "" {
				line = st.Start + " " + line
			}
			if st.Place != "" {
				line += ", " + st.Place
			}
			fmt.Fprintf(&b, "- %s\n", line)
			if st.Notes != "" {
				fmt.Fprintf(&b, "  %s\n", st.Notes)
			}
		}
		b.WriteString("\n")
	}
	if len(books) > 0 {
		b.WriteString("## Bookings\n\n")
		for _, bk := range books {
			line := bk.Title
			if bk.Provider != "" {
				line += " with " + bk.Provider
			}
			if bk.Reference != "" {
				line += ", reference " + bk.Reference
			}
			if bk.Expires != "" {
				line += ", runs out " + bk.Expires
			}
			fmt.Fprintf(&b, "- %s\n", line)
			if bk.Notes != "" {
				fmt.Fprintf(&b, "  %s\n", bk.Notes)
			}
		}
	}
	return b.String()
}

func meetingMarkdown(m meetings.Meeting) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", m.Title)
	if m.Scheduled != "" {
		fmt.Fprintf(&b, "Date: %s\n\n", m.Scheduled)
	}
	fmt.Fprintf(&b, "State: %s\n\n", m.State)
	for _, it := range m.Items {
		fmt.Fprintf(&b, "## %s\n\n", it.Title)
		if it.Text != "" {
			fmt.Fprintf(&b, "%s\n\n", it.Text)
		}
		if it.Notes != "" {
			fmt.Fprintf(&b, "Notes: %s\n\n", it.Notes)
		}
		for _, j := range it.Jobs {
			due := ""
			if j.Due != "" {
				due = " (due " + j.Due + ")"
			}
			fmt.Fprintf(&b, "- [ ] %s%s\n", j.Text, due)
		}
		if len(it.Jobs) > 0 {
			b.WriteString("\n")
		}
	}
	if m.Minutes != "" {
		fmt.Fprintf(&b, "## Minutes\n\n%s\n", m.Minutes)
	}
	return b.String()
}
