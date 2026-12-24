package homelayout

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"
)

// Layout packages (spec 03K, IDEA-023). A package is the structure of one or more pages: which tiles, how big, where, the
// page names and each tile's ordinary settings. It never carries a private target (a checklist, camera, board or board note),
// a note's own words, a launcher folder's apps or a tile's Data source, and it never carries page rules. The server strips
// those and checks the rest against the tile catalog, so a package that is stored is one a client can place.

// Package format, written by the web as a layout file as well.
const (
	PackageFormat  = "famlogic-home-layout"
	PackageVersion = 1
	// MaxPackageBytes bounds one stored package.
	MaxPackageBytes = 256 << 10
	MaxTemplates    = 20
	// MaxPendingOffers is how many unanswered offers one person may have waiting, and MaxPendingPair how many from one sender.
	MaxPendingOffers = 10
	MaxPendingPair   = 2
	MaxNameLen       = 60
)

// privateSettings are never written into a package.
var privateSettings = map[string]bool{"list": true, "camera": true, "board": true, "notice": true, "text": true, "apps": true, "source": true}

var (
	ErrNoSuch       = errors.New("home share: not found")
	ErrNotAllowed   = errors.New("home share: not allowed")
	ErrBadPackage   = errors.New("home share: invalid layout package")
	ErrTooMany      = errors.New("home share: too many")
	ErrAlreadyShown = errors.New("home share: already answered")
)

type PackageItem struct {
	Tile     string         `json:"tile"`
	W        int            `json:"w"`
	H        int            `json:"h"`
	Col      int            `json:"col"`
	Row      int            `json:"row"`
	Settings map[string]any `json:"settings,omitempty"`
}
type PackagePage struct {
	Name  string        `json:"name,omitempty"`
	Items []PackageItem `json:"items"`
}
type Package struct {
	Format   string        `json:"format"`
	Version  int           `json:"version"`
	Columns  int           `json:"columns"`
	PageRows int           `json:"pageRows"`
	Pages    []PackagePage `json:"pages"`
}

func bad(format string, a ...any) error {
	return fmt.Errorf("%w: %s", ErrBadPackage, fmt.Sprintf(format, a...))
}

// CleanPackage checks a package against the catalog and returns it with private settings removed.
func (s *Service) CleanPackage(in Package) (Package, error) {
	if in.Format != PackageFormat || in.Version < 1 || in.Version > PackageVersion {
		return Package{}, bad("this is not a layout package this version reads")
	}
	if len(in.Pages) == 0 || len(in.Pages) > MaxPageNames {
		return Package{}, bad("a package holds from 1 to %d pages", MaxPageNames)
	}
	out := Package{Format: PackageFormat, Version: PackageVersion, Columns: in.Columns, PageRows: in.PageRows}
	total := 0
	for _, p := range in.Pages {
		name := strings.TrimSpace(p.Name)
		if len([]rune(name)) > MaxPageNameLen {
			return Package{}, bad("a page name is at most %d characters", MaxPageNameLen)
		}
		l := Layout{Columns: in.Columns, PageRows: in.PageRows}
		page := PackagePage{Name: name, Items: []PackageItem{}}
		for i, it := range p.Items {
			clean := map[string]any{}
			for k, v := range it.Settings {
				if !privateSettings[k] {
					clean[k] = v
				}
			}
			ni := PackageItem{Tile: it.Tile, W: it.W, H: it.H, Col: it.Col, Row: it.Row}
			if len(clean) > 0 {
				ni.Settings = clean
			}
			page.Items = append(page.Items, ni)
			l.Items = append(l.Items, Item{ID: fmt.Sprintf("p%d", i), Tile: it.Tile, W: it.W, H: it.H, Col: it.Col, Row: it.Row, Settings: ni.Settings})
		}
		if l.PageRows > 0 {
			for _, it := range l.Items {
				if it.Row >= l.PageRows {
					return Package{}, bad("a tile is below its page")
				}
			}
		}
		if err := s.Validate(l); err != nil {
			return Package{}, fmt.Errorf("%w: %v", ErrBadPackage, strings.TrimPrefix(err.Error(), ErrInvalid.Error()+": "))
		}
		total += len(l.Items)
		out.Pages = append(out.Pages, page)
	}
	if total > 200 {
		return Package{}, bad("a package holds at most 200 tiles")
	}
	return out, nil
}

func (s *Service) encode(p Package) (string, error) {
	raw, err := json.Marshal(p)
	if err != nil {
		return "", err
	}
	if len(raw) > MaxPackageBytes {
		return "", bad("this package is too large")
	}
	return string(raw), nil
}

func cleanName(n string) (string, error) {
	n = strings.TrimSpace(n)
	if n == "" || len([]rune(n)) > MaxNameLen {
		return "", bad("a name is from 1 to %d characters", MaxNameLen)
	}
	return n, nil
}

func newID(prefix string) string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return prefix + hex.EncodeToString(b)
}

// Summary is a template or offer without its package.
type Summary struct {
	ID, Name   string
	Pages      int
	Tiles      int
	CreatedAt  time.Time
	From, To   string // memberships, for offers
	State      string // for offers
	FromName   string
}

func count(raw string) (pages, tiles int) {
	var p Package
	if json.Unmarshal([]byte(raw), &p) != nil {
		return 0, 0
	}
	for _, pg := range p.Pages {
		tiles += len(pg.Items)
	}
	return len(p.Pages), tiles
}

// SaveTemplate keeps a personal template for a member.
func (s *Service) SaveTemplate(ctx context.Context, groupID, membershipID, name string, in Package) (Summary, error) {
	name, err := cleanName(name)
	if err != nil {
		return Summary{}, err
	}
	p, err := s.CleanPackage(in)
	if err != nil {
		return Summary{}, err
	}
	raw, err := s.encode(p)
	if err != nil {
		return Summary{}, err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM home_templates WHERE membership_id = ?`, membershipID).Scan(&n); err != nil {
		return Summary{}, err
	}
	if n >= MaxTemplates {
		return Summary{}, fmt.Errorf("%w: you can keep %d templates", ErrTooMany, MaxTemplates)
	}
	now := s.now()
	id := newID("tpl_")
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO home_templates (id, group_id, membership_id, name, package, created_at) VALUES (?, ?, ?, ?, ?, ?)`,
		id, groupID, membershipID, name, raw, now.Format(time.RFC3339Nano)); err != nil {
		return Summary{}, err
	}
	pg, tl := count(raw)
	return Summary{ID: id, Name: name, Pages: pg, Tiles: tl, CreatedAt: now}, nil
}

// Templates lists a member's own templates, newest first.
func (s *Service) Templates(ctx context.Context, membershipID string) ([]Summary, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, package, created_at FROM home_templates WHERE membership_id = ? ORDER BY created_at DESC, id`, membershipID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var sm Summary
		var raw, at string
		if err := rows.Scan(&sm.ID, &sm.Name, &raw, &at); err != nil {
			return nil, err
		}
		sm.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		sm.Pages, sm.Tiles = count(raw)
		out = append(out, sm)
	}
	return out, rows.Err()
}

// Template returns one of the member's own templates with its package.
func (s *Service) Template(ctx context.Context, membershipID, id string) (Summary, Package, error) {
	var sm Summary
	var raw, at string
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, package, created_at FROM home_templates WHERE id = ? AND membership_id = ?`, id, membershipID).Scan(&sm.ID, &sm.Name, &raw, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return Summary{}, Package{}, ErrNoSuch
	}
	if err != nil {
		return Summary{}, Package{}, err
	}
	sm.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
	var p Package
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return Summary{}, Package{}, err
	}
	sm.Pages, sm.Tiles = count(raw)
	return sm, p, nil
}

// DeleteTemplate removes one of the member's own templates.
func (s *Service) DeleteTemplate(ctx context.Context, membershipID, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM home_templates WHERE id = ? AND membership_id = ?`, id, membershipID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNoSuch
	}
	return nil
}

// Offer sends a layout package to another current member of the same group. It changes nothing for them until they accept.
func (s *Service) Offer(ctx context.Context, groupID, fromID, toID, name string, in Package) (Summary, error) {
	if fromID == toID {
		return Summary{}, fmt.Errorf("%w: choose someone else", ErrNotAllowed)
	}
	name, err := cleanName(name)
	if err != nil {
		return Summary{}, err
	}
	var ok int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, toID, groupID).Scan(&ok); err != nil {
		return Summary{}, err
	}
	if ok == 0 {
		return Summary{}, ErrNoSuch
	}
	p, err := s.CleanPackage(in)
	if err != nil {
		return Summary{}, err
	}
	raw, err := s.encode(p)
	if err != nil {
		return Summary{}, err
	}
	var all, pair int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*), COALESCE(SUM(from_id = ?), 0) FROM home_offers WHERE to_id = ? AND state = 'pending'`, fromID, toID).Scan(&all, &pair); err != nil {
		return Summary{}, err
	}
	if pair >= MaxPendingPair || all >= MaxPendingOffers {
		return Summary{}, fmt.Errorf("%w: this person already has layouts waiting", ErrTooMany)
	}
	now := s.now()
	id := newID("ofr_")
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO home_offers (id, group_id, from_id, to_id, name, package, state, created_at) VALUES (?, ?, ?, ?, ?, ?, 'pending', ?)`,
		id, groupID, fromID, toID, name, raw, now.Format(time.RFC3339Nano)); err != nil {
		return Summary{}, err
	}
	pg, tl := count(raw)
	return Summary{ID: id, Name: name, Pages: pg, Tiles: tl, CreatedAt: now, From: fromID, To: toID, State: "pending"}, nil
}

// Offers lists what a member was sent (box "in", pending only) or sent (box "out", every state), newest first.
func (s *Service) Offers(ctx context.Context, membershipID, box string) ([]Summary, error) {
	q := `SELECT o.id, o.name, o.package, o.created_at, o.from_id, o.to_id, o.state, m.display_name FROM home_offers o JOIN memberships m ON m.id = o.from_id WHERE `
	if box == "out" {
		q += `o.from_id = ?`
	} else {
		q += `o.to_id = ? AND o.state = 'pending'`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY o.created_at DESC, o.id LIMIT 100`, membershipID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Summary
	for rows.Next() {
		var sm Summary
		var raw, at string
		if err := rows.Scan(&sm.ID, &sm.Name, &raw, &at, &sm.From, &sm.To, &sm.State, &sm.FromName); err != nil {
			return nil, err
		}
		sm.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
		sm.Pages, sm.Tiles = count(raw)
		out = append(out, sm)
	}
	return out, rows.Err()
}

// OfferPackage returns an offer and its package to the person it was sent to or the person who sent it.
func (s *Service) OfferPackage(ctx context.Context, membershipID, id string) (Summary, Package, error) {
	var sm Summary
	var raw, at string
	err := s.DB.QueryRowContext(ctx, `SELECT o.id, o.name, o.package, o.created_at, o.from_id, o.to_id, o.state, m.display_name FROM home_offers o JOIN memberships m ON m.id = o.from_id
		WHERE o.id = ? AND (o.to_id = ? OR o.from_id = ?)`, id, membershipID, membershipID).Scan(&sm.ID, &sm.Name, &raw, &at, &sm.From, &sm.To, &sm.State, &sm.FromName)
	if errors.Is(err, sql.ErrNoRows) {
		return Summary{}, Package{}, ErrNoSuch
	}
	if err != nil {
		return Summary{}, Package{}, err
	}
	sm.CreatedAt, _ = time.Parse(time.RFC3339Nano, at)
	var p Package
	if err := json.Unmarshal([]byte(raw), &p); err != nil {
		return Summary{}, Package{}, err
	}
	sm.Pages, sm.Tiles = count(raw)
	return sm, p, nil
}

// Answer records what the recipient did with an offer: "accepted" or "declined". The sender may "withdraw" a pending one.
// Accepting only records the answer; the recipient's own client adds the pages through the ordinary layout save.
func (s *Service) Answer(ctx context.Context, membershipID, id, action string) error {
	var state, to, from string
	err := s.DB.QueryRowContext(ctx, `SELECT state, to_id, from_id FROM home_offers WHERE id = ?`, id).Scan(&state, &to, &from)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoSuch
	}
	if err != nil {
		return err
	}
	var next string
	switch {
	case (action == "accept" || action == "decline") && to == membershipID:
		next = map[string]string{"accept": "accepted", "decline": "declined"}[action]
	case action == "withdraw" && from == membershipID:
		next = "withdrawn"
	default:
		if to != membershipID && from != membershipID {
			return ErrNoSuch
		}
		return ErrNotAllowed
	}
	if state != "pending" {
		return ErrAlreadyShown
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE home_offers SET state = ?, decided_at = ? WHERE id = ? AND state = 'pending'`, next, s.now().Format(time.RFC3339Nano), id)
	return err
}
