package vault

import (
	"context"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Item is one record as a note: its metadata lines and Markdown body.
type Item struct {
	ID       string
	Revision int
	Title    string
	Meta     Meta
	Body     string
}

// Family renders one kind of eligible record and applies validated edits.
type Family interface {
	// Folder is the readable folder name, such as "Tasks".
	Folder() string
	// Items lists the group's records that may be mirrored: shared and not private.
	Items(ctx context.Context, group string) ([]Item, error)
	// Apply takes an external edit of the note for one record, as the vault
	// editor. base is the revision the note was written at and written is the
	// note as it was then, so the change is the difference between the two and
	// merges with anything newer. It returns the lines it refused to change.
	// Content rules are the app's own.
	Apply(ctx context.Context, editor records.Actor, id string, base int, written, note Note, changeID string) (ignored []string, err error)
}

// Engine keeps a folder of notes and the database in step.
type Engine struct {
	DB       *sql.DB
	Root     string
	Families []Family
	Now      func() time.Time
}

// Report says what one pass did.
type Report struct {
	Written, Moved, Removed int
	Applied, Flagged        int
}

// Note is a note split into its front matter and body.
type Note struct {
	Meta Meta
	Body string
}

type state struct {
	record, family, path, hash, content string
	revision                            int
}

func (e *Engine) now() time.Time {
	if e.Now != nil {
		return e.Now().UTC()
	}
	return time.Now().UTC()
}

func sum(b []byte) string {
	h := sha256.Sum256(b)
	return hex.EncodeToString(h[:])
}

// Editor returns the account external edits run as, if the group has one.
func (e *Engine) Editor(ctx context.Context, group string) (string, bool) {
	var acc sql.NullString
	err := e.DB.QueryRowContext(ctx, `SELECT editor_account_id FROM vault_settings WHERE group_id = ?`, group).Scan(&acc)
	if err != nil || !acc.Valid || acc.String == "" {
		return "", false
	}
	return acc.String, true
}

// SetEditor chooses the identity external edits run as; "" turns edits off, and
// the vault becomes a read-only mirror whose changes are only flagged. The
// account must be an active member, so policy applies to every edit.
func (e *Engine) SetEditor(ctx context.Context, group, account string) error {
	if account != "" {
		var n int
		if err := e.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, group, account).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			return records.ErrNotFound
		}
	}
	var v any
	if account != "" {
		v = account
	}
	_, err := e.DB.ExecContext(ctx, `INSERT INTO vault_settings (group_id, editor_account_id, updated_at) VALUES (?, ?, ?)
		ON CONFLICT(group_id) DO UPDATE SET editor_account_id = excluded.editor_account_id, updated_at = excluded.updated_at`,
		group, v, e.now().Format(time.RFC3339Nano))
	return err
}

// EditorMembership returns the membership id of the editor, if one is set.
func (e *Engine) EditorMembership(ctx context.Context, group string) (string, error) {
	acc, ok := e.Editor(ctx, group)
	if !ok {
		return "", nil
	}
	var m string
	err := e.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, group, acc).Scan(&m)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return m, err
}

// SetEditorMembership is SetEditor by membership id; "" turns edits off.
func (e *Engine) SetEditorMembership(ctx context.Context, group, membership string) error {
	if membership == "" {
		return e.SetEditor(ctx, group, "")
	}
	var acc string
	err := e.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, membership, group).Scan(&acc)
	if errors.Is(err, sql.ErrNoRows) {
		return records.ErrNotFound
	}
	if err != nil {
		return err
	}
	return e.SetEditor(ctx, group, acc)
}

// groupDir is the group's folder, named from its name. Two groups with the same
// name are told apart by a short id.
func (e *Engine) groupDir(ctx context.Context, group string) (string, error) {
	rows, err := e.DB.QueryContext(ctx, `SELECT id, name FROM groups`)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	var mine string
	clash := false
	names := map[string]int{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return "", err
		}
		n := cleanName(name)
		names[n]++
		if id == group {
			mine = n
		}
	}
	if mine == "" {
		return "", records.ErrNotFound
	}
	clash = names[mine] > 1
	if clash {
		mine += " (" + suffix(group) + ")"
	}
	return filepath.Join(e.Root, mine), nil
}

func (e *Engine) states(ctx context.Context, group string) (map[string]state, error) {
	rows, err := e.DB.QueryContext(ctx, `SELECT record_id, family, path, hash, content, revision FROM vault_files WHERE group_id = ?`, group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]state{}
	for rows.Next() {
		var s state
		if err := rows.Scan(&s.record, &s.family, &s.path, &s.hash, &s.content, &s.revision); err != nil {
			return nil, err
		}
		out[s.record] = s
	}
	return out, rows.Err()
}

func (e *Engine) abs(rel string) string { return filepath.Join(e.Root, filepath.FromSlash(rel)) }

func (e *Engine) rel(abs string) string {
	r, _ := filepath.Rel(e.Root, abs)
	return filepath.ToSlash(r)
}

func writeAtomic(path string, data []byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), ".famlogic-*.tmp")
	if err != nil {
		return err
	}
	name := tmp.Name()
	if _, err := tmp.Write(data); err != nil {
		tmp.Close()
		os.Remove(name)
		return err
	}
	if err := tmp.Close(); err != nil {
		os.Remove(name)
		return err
	}
	if err := os.Chmod(name, 0o644); err != nil {
		os.Remove(name)
		return err
	}
	return os.Rename(name, path)
}

func (e *Engine) flag(ctx context.Context, group, dir string, st state, data []byte, reason string) error {
	base := strings.TrimSuffix(filepath.Base(st.path), ".md")
	stamp := e.now().Format("20060102T150405")
	copyPath := ""
	for i := 0; ; i++ {
		n := fmt.Sprintf("%s.%s.md", base, stamp)
		if i > 0 {
			n = fmt.Sprintf("%s.%s-%d.md", base, stamp, i)
		}
		p := filepath.Join(dir, "_Review", n)
		if _, err := os.Stat(p); errors.Is(err, os.ErrNotExist) {
			copyPath = p
			break
		}
	}
	if err := writeAtomic(copyPath, data); err != nil {
		return err
	}
	_, err := e.DB.ExecContext(ctx, `INSERT INTO vault_review (id, group_id, record_id, family, path, copy_path, reason, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		ids.New("vr", e.now()), group, st.record, st.family, st.path, e.rel(copyPath), reason, e.now().Format(time.RFC3339Nano))
	return err
}

// Sync brings one group's notes and records into step: it first takes in edits
// made to notes since they were written (applying valid ones as the vault
// editor, flagging the rest and keeping a copy), then writes every eligible
// record's note, moves renamed ones and removes those that are no longer
// mirrored.
func (e *Engine) Sync(ctx context.Context, group string) (Report, error) {
	var rep Report
	dir, err := e.groupDir(ctx, group)
	if err != nil {
		return rep, err
	}
	if !within(e.Root, dir) {
		return rep, errors.New("vault: the group folder would leave the vault")
	}
	sts, err := e.states(ctx, group)
	if err != nil {
		return rep, err
	}
	byFamily := map[string]Family{}
	items := map[string]Item{}
	itemFamily := map[string]string{}
	for _, f := range e.Families {
		byFamily[f.Folder()] = f
		list, err := f.Items(ctx, group)
		if err != nil {
			return rep, err
		}
		for _, it := range list {
			items[it.ID] = it
			itemFamily[it.ID] = f.Folder()
		}
	}

	// Phase A: edits made outside.
	handled := map[string]string{}
	ids_ := make([]string, 0, len(sts))
	for id := range sts {
		ids_ = append(ids_, id)
	}
	sort.Strings(ids_)
	for _, id := range ids_ {
		st := sts[id]
		data, err := os.ReadFile(e.abs(st.path))
		if err != nil {
			continue // missing: rewritten below
		}
		if sum(data) == st.hash {
			continue
		}
		handled[id] = sum(data)
		applied, err := e.takeIn(ctx, group, dir, st, data, items, byFamily)
		if err != nil {
			return rep, err
		}
		if applied {
			rep.Applied++
		} else {
			rep.Flagged++
		}
		// What was written is no longer the note's content either way; the
		// pass below replaces it with the record as it now stands.
		items2, err := e.reload(ctx, group, byFamily, id)
		if err != nil {
			return rep, err
		}
		if it, ok := items2[id]; ok {
			items[id] = it
		}
	}

	// Phase B: write every eligible note.
	taken := map[string]string{}
	for id, st := range sts {
		taken[st.path] = id
	}
	order := make([]string, 0, len(items))
	for id := range items {
		order = append(order, id)
	}
	sort.Strings(order)
	for _, id := range order {
		it := items[id]
		fam := itemFamily[id]
		st, had := sts[id]
		want, err := e.choosePath(dir, fam, it, st, had, taken, id)
		if err != nil {
			return rep, err
		}
		var existing []byte
		if had {
			existing, _ = os.ReadFile(e.abs(st.path))
		}
		content := render(it, existing)
		h := sum(content)
		if had && st.path == e.rel(want) && st.hash == h && st.revision == it.Revision {
			if cur, err := os.ReadFile(want); err == nil && sum(cur) == h {
				continue
			}
		}
		// Do not overwrite a note that changed since it was read above; the
		// next pass takes that edit in.
		if cur, err := os.ReadFile(e.abs(st.path)); had && err == nil {
			if ch := sum(cur); ch != st.hash && ch != handled[id] && ch != h {
				continue
			}
		}
		if had && st.path != e.rel(want) {
			if _, err := os.Stat(e.abs(st.path)); err == nil {
				if err := os.MkdirAll(filepath.Dir(want), 0o755); err != nil {
					return rep, err
				}
				if err := os.Rename(e.abs(st.path), want); err == nil {
					rep.Moved++
				}
			}
			delete(taken, st.path)
		}
		if err := writeAtomic(want, content); err != nil {
			return rep, err
		}
		rep.Written++
		taken[e.rel(want)] = id
		if _, err := e.DB.ExecContext(ctx, `INSERT INTO vault_files (group_id, record_id, family, path, hash, content, revision, written_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)
			ON CONFLICT(group_id, record_id) DO UPDATE SET family = excluded.family, path = excluded.path, hash = excluded.hash, content = excluded.content, revision = excluded.revision, written_at = excluded.written_at`,
			group, id, fam, e.rel(want), h, string(content), it.Revision, e.now().Format(time.RFC3339Nano)); err != nil {
			return rep, err
		}
	}

	// Phase C: notes whose record is no longer mirrored.
	for _, id := range ids_ {
		if _, still := items[id]; still {
			continue
		}
		st := sts[id]
		if data, err := os.ReadFile(e.abs(st.path)); err == nil {
			if sum(data) != st.hash {
				if err := e.flag(ctx, group, dir, st, data, "The record was deleted or stopped being shared while this note had unsaved edits. The edits are kept here."); err != nil {
					return rep, err
				}
				rep.Flagged++
			}
			if err := os.Remove(e.abs(st.path)); err != nil {
				return rep, err
			}
			_ = os.Remove(filepath.Dir(e.abs(st.path)))
		}
		if _, err := e.DB.ExecContext(ctx, `DELETE FROM vault_files WHERE group_id = ? AND record_id = ?`, group, id); err != nil {
			return rep, err
		}
		rep.Removed++
	}
	return rep, nil
}

func (e *Engine) reload(ctx context.Context, group string, fams map[string]Family, id string) (map[string]Item, error) {
	out := map[string]Item{}
	for _, f := range fams {
		list, err := f.Items(ctx, group)
		if err != nil {
			return nil, err
		}
		for _, it := range list {
			out[it.ID] = it
		}
	}
	return out, nil
}

// choosePath picks the note's path from the group, the family and the title.
// A note keeps its path while its title still produces it, and two notes with
// one title are told apart by a short id.
func (e *Engine) choosePath(dir, fam string, it Item, st state, had bool, taken map[string]string, id string) (string, error) {
	base := cleanName(it.Title)
	candidates := []string{filepath.Join(dir, fam, base+".md"), filepath.Join(dir, fam, base+" ("+suffix(id)+").md")}
	for _, c := range candidates {
		if !within(e.Root, c) {
			return "", errors.New("vault: a note path would leave the vault")
		}
		if had && st.path == e.rel(c) {
			return c, nil
		}
	}
	for _, c := range candidates {
		rel := e.rel(c)
		if owner, ok := taken[rel]; ok && owner != id {
			continue
		}
		if had && st.path == rel {
			return c, nil
		}
		if _, err := os.Stat(c); err == nil {
			continue // a file this vault did not write
		}
		return c, nil
	}
	return "", fmt.Errorf("vault: no free name for %q", it.Title)
}

// render writes a note: the family's own metadata, then any metadata the person
// added themselves (kept as written), then the body.
func render(it Item, existing []byte) []byte {
	meta := append(Meta{}, it.Meta...)
	if len(existing) > 0 {
		if old, _, err := Split(string(existing)); err == nil {
			known := map[string]bool{}
			for _, kv := range meta {
				known[kv.Key] = true
			}
			for _, kv := range old {
				if !known[kv.Key] {
					meta = append(meta, kv)
				}
			}
		}
	}
	body := it.Body
	if !strings.HasSuffix(body, "\n") {
		body += "\n"
	}
	return []byte(meta.Render() + "\n" + body)
}

// takeIn handles one note that was edited outside. It reports whether the edit
// was applied; if not, a copy is kept and the reason recorded for review.
func (e *Engine) takeIn(ctx context.Context, group, dir string, st state, data []byte, items map[string]Item, fams map[string]Family) (bool, error) {
	reject := func(reason string) (bool, error) { return false, e.flag(ctx, group, dir, st, data, reason) }
	acc, ok := e.Editor(ctx, group)
	if !ok {
		return reject("No vault editor is set for this group, so edits made in the vault are not applied. Set one, or make the change in the app.")
	}
	meta, body, err := Split(string(data))
	if err != nil {
		return reject("This note could not be read: " + trimErr(err))
	}
	if meta.String("famlogic_id") != st.record {
		return reject("The famlogic_id line was changed or removed. The note is tied to its record by that id.")
	}
	if g := meta.String("group_id"); g != "" && g != group {
		return reject("The group_id line was changed. A note cannot move a record to another group.")
	}
	fam, ok := fams[st.family]
	if !ok {
		return reject("This kind of note cannot be edited from the vault.")
	}
	if _, ok := items[st.record]; !ok {
		return reject("The record is no longer shared, so the edit was not applied.")
	}
	wm, wb, err := Split(st.content)
	if err != nil {
		return reject("The note as it was last written could not be read, so the edit cannot be compared with it.")
	}
	changeID := "vault:" + st.record + ":" + sum(data)[:16]
	ignored, err := fam.Apply(ctx, records.Actor{AccountID: acc, GroupID: group}, st.record, st.revision, Note{wm, wb}, Note{meta, body}, changeID)
	if err != nil {
		return reject("The edit was not applied: " + trimErr(err))
	}
	if len(ignored) > 0 {
		return true, e.flag(ctx, group, dir, st, data, "Applied, except for lines the vault cannot change: "+strings.Join(ignored, ", ")+". Ownership, audience and progress are changed in the app.")
	}
	return true, nil
}

func trimErr(err error) string {
	s := err.Error()
	if i := strings.Index(s, ": "); i >= 0 && strings.HasPrefix(s, "the front matter") {
		return s
	}
	return s
}

// Review is a note edit that was not applied, or only partly.
type Review struct {
	ID, RecordID, Family, Path, CopyPath, Reason string
	CreatedAt                                    time.Time
}

// Reviews lists the group's unresolved review items, oldest first.
func (e *Engine) Reviews(ctx context.Context, group string) ([]Review, error) {
	rows, err := e.DB.QueryContext(ctx, `SELECT id, record_id, family, path, copy_path, reason, created_at FROM vault_review
		WHERE group_id = ? AND resolved_at IS NULL ORDER BY created_at, id`, group)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Review
	for rows.Next() {
		var r Review
		var at string
		if err := rows.Scan(&r.ID, &r.RecordID, &r.Family, &r.Path, &r.CopyPath, &r.Reason, &at); err != nil {
			return nil, err
		}
		r.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, r)
	}
	return out, rows.Err()
}

// Resolve marks a review item handled. The kept copy stays on disk until a
// person deletes it.
func (e *Engine) Resolve(ctx context.Context, group, id string) error {
	res, err := e.DB.ExecContext(ctx, `UPDATE vault_review SET resolved_at = ? WHERE group_id = ? AND id = ? AND resolved_at IS NULL`, e.now().Format(time.RFC3339Nano), group, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return records.ErrNotFound
	}
	return nil
}
