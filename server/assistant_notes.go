package main

// Assistant's note tools: besides FamLogic's own actions (which keep permissions,
// stars and reminders right), Assistant can read the vault guide and read and
// write notes directly, for anything the actions don't cover (and for modules
// that are still coming, whose notes live in their folders already).
// Writing notes is for grown-ups; children use the actions.

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"
)

func init() {
	assistantTools = append(assistantTools, assistantNoteTools...)
}

// notePath turns a vault-relative path into a file path, refusing anything outside
// the vault, anything that isn't a Markdown note, and FamLogic's own files.
func (s *Server) notePath(rel string, writing bool) (string, error) {
	if s.vault == nil {
		return "", errors.New("the notes vault is off on this server")
	}
	rel = filepath.ToSlash(strings.TrimSpace(rel))
	rel = strings.TrimPrefix(rel, "/")
	clean := filepath.ToSlash(filepath.Clean(rel))
	if rel == "" || clean == "." || strings.HasPrefix(clean, "../") || clean == ".." || strings.Contains(rel, "\x00") {
		return "", errors.New("that path is outside the vault")
	}
	if writing {
		if !strings.HasSuffix(strings.ToLower(clean), ".md") {
			return "", errors.New("notes end in .md")
		}
		top, _, _ := strings.Cut(clean, "/")
		if top == "_FamLogic" || clean == "AGENTS.md" || strings.HasPrefix(top, ".") {
			return "", errors.New("FamLogic keeps that file itself; don't change it")
		}
	}
	return filepath.Join(s.vault.dir, filepath.FromSlash(clean)), nil
}

// noteModules: the module each vault folder belongs to. A note in one goes by that module's
// rules here as it does in the app: someone whose access to the module is off can't open its
// notes, and while the module is on only those the app lets change it may rewrite its notes.
var noteModules = map[string]string{
	"People": "profiles", "Pets": "profiles", "Contacts": "profiles", "Vehicles": "garage",
	"Lists": "todos", "To-dos": "todos", "Chores": "chores", "Calendar": "calendar", "Meals": "meals",
	"Routines": "routines", "Schedules": "routines", "Budget": "ledger", "Home": "homestead", "Meetings": "meetings",
	"Assets": "maintenance", "Trackers": "progress",
}

var moduleWords = map[string]string{
	"profiles": "Profiles", "garage": "Vehicles", "todos": "Tasks", "chores": "Tasks", "routines": "Tasks",
	"calendar": "the calendar", "meals": "Meals", "ledger": "the budget", "homestead": "Home care", "meetings": "Meetings",
	"maintenance": "Maintenance", "progress": "the Progress Tracker",
}

// cleanRel: a vault-relative path, tidied the way notePath tidies it.
func cleanRel(rel string) string {
	return filepath.ToSlash(filepath.Clean(strings.TrimPrefix(filepath.ToSlash(strings.TrimSpace(rel)), "/")))
}

// noteHidden says why me may not read or change this note directly ("" = they may): Steward's
// note tools go by the same rules as the app. Someone else's own To-Do list (see othersOwnList),
// a list they aren't on, someone else's own bills, the family's budget (grown-ups only) and a
// module switched off for them stay out of reach; so does the rest of a note's folder listing.
//
// Writing a note whole is for those who have the list fully: never through a share (which
// would let an editor rewrite who it's for or who it's shared with); and, while its module is on,
// only for those the module lets change it.
func (s *Server) noteHidden(me *Member, rel string, writing ...bool) string {
	clean := cleanRel(rel)
	top, rest, _ := strings.Cut(clean, "/")
	write := len(writing) > 0 && writing[0]
	module := noteModules[top]
	on := module != "" && s.store.Modules().Enabled[module]
	if module != "" && me != nil && me.level(module) == LevelOff {
		return moduleWords[module] + " isn't switched on for you"
	}
	switch top {
	case "Budget":
		if who, file, ok := strings.Cut(rest, "/"); ok && who == "People" && !strings.Contains(file, "/") && file != "" {
			// One person's own bills: theirs, or a child's to an admin in Admin Mode. Not another grown-up's.
			if s.vault == nil {
				return ""
			}
			owner := frontValueFile(filepath.Join(s.vault.dir, "Budget", "People", filepath.FromSlash(file)), "who_id")
			if owner == "" || (me != nil && owner == me.ID) {
				if owner == "" && !isAdult(me) && (me == nil || me.ID != "admin") {
					return "the budget is for grown-ups"
				}
				return ""
			}
			o, ok := s.store.MemberByID(owner)
			if !ok || o.role() != RoleChild || !actingAdmin(me) || !adminReaches(me, o) {
				return "that's someone else's own budget"
			}
			return ""
		}
		if !isAdult(me) && (me == nil || me.ID != "admin") {
			return "the budget is for grown-ups"
		}
	case "Calendar":
		// Someone's personal event: only for those who'd see it in the app (calendar_personal.go).
		if s.vault != nil && rest != "" && !strings.Contains(rest, "/") {
			f := filepath.Join(s.vault.dir, "Calendar", filepath.FromSlash(rest))
			if frontValueFile(f, "personal") == "true" {
				if n, err := readNote(f); err == nil && s.cal != nil && !s.seesEvent(me, s.cal.parse(n, s.store.Members())) {
					return "that's someone else's personal event"
				}
			}
		}
	case "Trackers":
		// Someone's own tracker is theirs (an admin in Admin Mode reaches a child's), as in the app.
		if s.vault != nil && rest != "" && !strings.Contains(rest, "/") {
			if who := frontValueFile(filepath.Join(s.vault.dir, trackerFolder, filepath.FromSlash(rest)), "who_id"); who != "" && me != nil && !s.trackerSees(me, Tracker{Who: who}) {
				return "that's someone else's own tracker"
			}
		}
	case "To-dos", "Lists":
		if s.lists == nil || rest == "" || strings.Contains(rest, "/") {
			return ""
		}
		members := s.store.Members()
		all := s.lists.all(members)
		for _, l := range all {
			if s.lists.folders[l.Kind] == top && strings.EqualFold(l.File, rest) {
				if !canSeeList(me, l) || s.othersOwnList(me, l, all) {
					return "that's someone else's own list"
				}
				if write && s.othersOwnListUnshared(me, l, all) {
					return "that list is shared with you; change it with the list tools, not by rewriting the note"
				}
			}
		}
		if write && on && !(me != nil && (me.ID == "admin" || isAdult(me))) {
			return "change your lists with the list tools"
		}
	}
	if write && on && me != nil {
		if why := s.noteEditRule(me, top, rest); why != "" {
			return why
		}
	}
	return ""
}

// noteEditRule: whether the module that keeps this folder lets me change it (while it's on).
func (s *Server) noteEditRule(me *Member, top, rest string) string {
	ok := true
	switch top {
	case "Chores":
		ok = me.may("chores/edit_shared")
	case "Routines", "Schedules":
		ok = me.may("routines/edit_shared")
	case "Calendar":
		ok = me.may("calendar/edit_shared")
	case "Home":
		ok = me.may("homestead/edit_shared")
	case "Vehicles":
		ok = me.may("garage/edit_shared")
	case "Meals":
		ok = me.may("meals/edit_pantry")
	case "Meetings":
		ok = me.may("meetings/edit_shared")
	case "Assets":
		ok = me.may("maintenance/edit_shared")
	case "Pets", "Contacts":
		ok = me.may("profiles/edit_shared")
	case "People":
		if s.vault == nil || rest == "" || strings.Contains(rest, "/") {
			break
		}
		id := frontValueFile(filepath.Join(s.vault.dir, "People", filepath.FromSlash(rest)), "famlogic_id")
		if of, found := s.store.MemberByID(id); found {
			ok = s.canEditProfile(me, of)
		} else {
			ok = me.ID == "admin" || me.role() == RoleParent
		}
	}
	if !ok {
		return "you can't change " + moduleWords[noteModules[top]] + " here; that's for whoever the app lets change it"
	}
	return ""
}

// frontValueFile: one front-matter field of the note at path ("" if there's none, or no note).
func frontValueFile(path, key string) string {
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return frontValue(string(b), key)
}

// noteVersion: a short fingerprint of a note's text. read_note gives it; write_note and edit_note
// take it back, and refuse if the note has changed since (another person, the app, Obsidian).
func noteVersion(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:6])
}

// noteWrites keeps Steward's own note writes one at a time, so a version check and its write
// can't be split by another of them.
var noteWrites sync.Mutex

// notePage: how much read_note gives at once (a long note comes in pages; nothing is cut off).
const notePage = 24_000

// keepNoteIDs: the fields FamLogic finds a note by; a rewrite keeps them as they were, or the
// app would lose track of the record (a person's note, a list, someone's bills).
var keepNoteIDs = []string{"famlogic_id", "who_id"}

// saveNote writes a note for Steward under the rules above, with old the note's text before (nil:
// a new note). It refuses a rewrite that changes what FamLogic finds the note by, a list that
// would end up someone else's own, and a big note cut to under half without shrink.
func (s *Server) saveNote(me *Member, rel, p string, old []byte, text string, shrink bool) map[string]any {
	if strings.TrimSpace(text) == "" || !utf8.ValidString(text) || len(text) > 400_000 {
		return map[string]any{"error": "the note is empty or too big"}
	}
	if !strings.HasSuffix(text, "\n") {
		text += "\n"
	}
	if old != nil {
		for _, k := range keepNoteIDs {
			was, now := frontValue(string(old), k), frontValue(text, k)
			if was != "" && now != was {
				return map[string]any{"error": "keep " + k + ": " + was + " in the front matter; FamLogic finds the note by it"}
			}
		}
		if !shrink && len(old) > 4000 && len(text) < len(old)/2 {
			return map[string]any{"error": "that would cut the note to less than half; read all of it (read_note pages it with from) and send it all, use edit_note, or say shrink: true if cutting it is what was asked"}
		}
	}
	clean := cleanRel(rel)
	if top, rest, _ := strings.Cut(clean, "/"); (top == "Lists" || top == "To-dos") && s.lists != nil && !strings.Contains(rest, "/") {
		// The list it would be after: still one me can see, and not someone else's own.
		n := &note{path: p}
		if lines, body, ok := splitFront(text); ok {
			n.front, n.body = lines, body
		} else {
			n.body = text
		}
		if t, _ := n.field("type"); s.lists.folders[t] != "" {
			members := s.store.Members()
			all := s.lists.all(members)
			id, _ := n.field("famlogic_id")
			after := s.lists.parse(n, id, t, members)
			for i := range all {
				if strings.EqualFold(all[i].File, after.File) && s.lists.folders[all[i].Kind] == top {
					all[i] = after
				}
			}
			if !canSeeList(me, after) || s.othersOwnListUnshared(me, after, all) {
				return map[string]any{"error": "that would make it someone else's own list; change who it's for in the app"}
			}
		}
	}
	if strings.HasPrefix(clean, "People/") {
		peopleNotes.Lock()
		defer peopleNotes.Unlock()
	}
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return map[string]any{"error": "couldn't make the folder"}
	}
	if err := writeAtomic(p, []byte(text)); err != nil {
		return map[string]any{"error": "couldn't save the note"}
	}
	return map[string]any{"saved": rel, "new": old == nil, "version": noteVersion([]byte(text))}
}

// openForWrite: the checks every note write starts with. Returns the file path and the note's
// text now (nil if there's no note yet), or an error reply.
func (s *Server) openForWrite(me *Member, a map[string]any) (string, []byte, map[string]any) {
	if !isAdult(me) && (me == nil || me.ID != "admin") {
		return "", nil, map[string]any{"error": "only grown-ups can change notes directly; use the other tools"}
	}
	p, err := s.notePath(argStr(a, "path"), true)
	if err != nil {
		return "", nil, map[string]any{"error": err.Error()}
	}
	if why := s.noteHidden(me, argStr(a, "path"), true); why != "" {
		return "", nil, map[string]any{"error": why}
	}
	old, err := os.ReadFile(p)
	if err != nil {
		if !errors.Is(err, os.ErrNotExist) {
			return "", nil, map[string]any{"error": "couldn't read the note"}
		}
		old = nil
	}
	return p, old, nil
}

var assistantNoteTools = []assistantTool{
	{"read_vault_guide", "The vault's formatting guide: folders, note types and their exact formats, and the rules. Read it before writing any note.", obj(map[string]any{}),
		func(s *Server, me *Member, a map[string]any) any {
			return map[string]any{"guide": vaultGuide}
		}},
	{"list_notes", "The notes and folders in one vault folder (e.g. Lists, Chores, Calendar, Meals/Recipes, Pets). Empty for the top.", obj(map[string]any{
		"folder": str("A folder in the vault, e.g. Meals/Recipes"),
	}),
		func(s *Server, me *Member, a map[string]any) any {
			folder := argStr(a, "folder")
			dir := ""
			if s.vault != nil {
				dir = s.vault.dir
			}
			if folder != "" {
				p, err := s.notePath(folder, false)
				if err != nil {
					return map[string]any{"error": err.Error()}
				}
				if why := s.noteHidden(me, folder+"/x.md"); why != "" && !strings.Contains(why, "own") {
					return map[string]any{"error": why}
				}
				dir = p
			}
			entries, err := os.ReadDir(dir)
			if err != nil {
				return map[string]any{"error": "no such folder", "folders": []string{}, "notes": []string{}}
			}
			folders, notes := []string{}, []string{}
			for _, e := range entries {
				n := e.Name()
				if strings.HasPrefix(n, ".") {
					continue
				}
				if e.IsDir() {
					folders = append(folders, n)
				} else if strings.HasSuffix(n, ".md") && s.noteHidden(me, folder+"/"+n) == "" {
					notes = append(notes, n)
				}
			}
			sort.Strings(folders)
			sort.Strings(notes)
			if len(notes) > 300 {
				notes = notes[:300]
			}
			return map[string]any{"folder": folder, "folders": folders, "notes": notes}
		}},
	{"read_note", "Read a note's Markdown, front matter included. A long one comes in pages: when more is true, read again from next.", obj(map[string]any{
		"path": str("Path in the vault, e.g. Lists/Shopping.md"),
		"from": map[string]any{"type": "integer", "description": "Where to go on from (next, from the last page)"},
	}, "path"),
		func(s *Server, me *Member, a map[string]any) any {
			p, err := s.notePath(argStr(a, "path"), false)
			if err != nil {
				return map[string]any{"error": err.Error()}
			}
			if why := s.noteHidden(me, argStr(a, "path")); why != "" {
				return map[string]any{"error": why}
			}
			b, err := os.ReadFile(p)
			if err != nil {
				return map[string]any{"error": "no such note"}
			}
			from := 0
			if f, ok := a["from"].(float64); ok && f > 0 && int(f) < len(b) {
				from = int(f)
			}
			for from > 0 && !utf8.RuneStart(b[from]) {
				from--
			}
			end := min(len(b), from+notePage)
			if end < len(b) {
				// End the page at a line, or at least between characters.
				if nl := bytes.LastIndexByte(b[from:end], '\n'); nl > 0 {
					end = from + nl + 1
				}
				for end > from && end < len(b) && !utf8.RuneStart(b[end]) {
					end--
				}
			}
			out := map[string]any{"path": argStr(a, "path"), "text": string(b[from:end]), "version": noteVersion(b), "size": len(b), "more": end < len(b)}
			if from > 0 {
				out["from"] = from
			}
			if end < len(b) {
				out["next"] = end
			}
			return out
		}},
	{"write_note", "Create or replace one note with the whole Markdown given (front matter, # Title, body), following the vault guide. To change one that's there, read all of it first and pass its version; keep everything you don't mean to change. For a small change use edit_note. Prefer the specific tools when one fits. Grown-ups only.", obj(map[string]any{
		"path":    str("Path in the vault, e.g. Pets/Biscuit.md"),
		"text":    str("The note's full Markdown"),
		"version": str("The version read_note gave (needed to replace a note)"),
		"shrink":  map[string]any{"type": "boolean", "description": "true only if cutting most of a long note was asked for"},
	}, "path", "text"),
		func(s *Server, me *Member, a map[string]any) any {
			noteWrites.Lock()
			defer noteWrites.Unlock()
			p, old, bad := s.openForWrite(me, a)
			if bad != nil {
				return bad
			}
			if old != nil {
				switch v := argStr(a, "version"); {
				case v == "":
					return map[string]any{"error": "that note is there already: read it (read_note), keep what's in it, and send its version"}
				case v != noteVersion(old):
					return map[string]any{"error": "the note has changed since you read it; read it again and make the change on what's there now", "version": noteVersion(old)}
				}
			}
			shrink, _ := a["shrink"].(bool)
			return s.saveNote(me, argStr(a, "path"), p, old, argText(a, "text"), shrink)
		}},
	{"edit_note", "Change part of a note: replace one exact piece of its text, or add to its end (find empty). Everything else stays as it is. Grown-ups only.", obj(map[string]any{
		"path":    str("Path in the vault"),
		"find":    str("The exact text to replace, once in the note (empty: add to the end)"),
		"replace": str("What goes in its place (or what's added)"),
	}, "path", "replace"),
		func(s *Server, me *Member, a map[string]any) any {
			noteWrites.Lock()
			defer noteWrites.Unlock()
			p, old, bad := s.openForWrite(me, a)
			if bad != nil {
				return bad
			}
			if old == nil {
				return map[string]any{"error": "no such note; make it with write_note"}
			}
			find, repl, text := argText(a, "find"), argText(a, "replace"), string(old)
			switch n := strings.Count(text, find); {
			case find == "":
				if !strings.HasSuffix(text, "\n") {
					text += "\n"
				}
				text += repl
			case n == 0:
				return map[string]any{"error": "that text isn't in the note (it may have changed); read it again"}
			case n > 1:
				return map[string]any{"error": "that text is in the note more than once; give more of it"}
			default:
				text = strings.Replace(text, find, repl, 1)
			}
			return s.saveNote(me, argStr(a, "path"), p, old, text, false)
		}},
}

// argText: a text argument as given (argStr trims; Markdown keeps its spaces).
func argText(a map[string]any, k string) string {
	v, _ := a[k].(string)
	return v
}

// assistantPages describes each page Assistant can be asked from, so it knows what
// "this" means ("add eggs to this", "move this to Friday").
var assistantPages = map[string]string{
	"home":        "the Home screen",
	"thereabouts": "Map (locations, fences)",
	"chores":      "Chores (chores and stars)",
	"todos":       "To-Do (to-dos: one-off jobs, errands and projects; and shared lists like Shopping)",
	"calendar":    "Calendar (the family calendar)",
	"routines":    "Routines (checklists done at a time of day)",
	"meals":       "Meals (this week's meals and the recipes)",
	"homestead":   "Home care (the home's profile: what it has, trash day, and the upkeep chores it keeps)",
	"display":     "Family display (the TV: quiet time and messages to it)",
	"meetings":    "Meetings (family meetings: slides with jobs to hand out and notes)",
	"profiles":    "Profiles (everyone's profile: allergies, medicines, emergency contacts...)",
	"family":      "the Family page",
	"settings":    "Settings",
}

// soonModules names the coming-soon modules the family has switched on ("none" if none).
func (s *Server) soonModules() string {
	on := s.store.Modules().Enabled
	names := []string{}
	for _, m := range allModules {
		if !m.Available && on[m.ID] && m.ID != "display" {
			names = append(names, m.Name)
		}
	}
	if len(names) == 0 {
		return "none"
	}
	return strings.Join(names, ", ")
}
