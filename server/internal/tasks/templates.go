package tasks

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Template is a reusable list of items (06V, IDEA-083), such as a swim kit. It is shared with
// the whole group: it holds no private information, only item text, and everyone who may see
// tasks may see it. Changing or retiring one needs the right to edit shared tasks.
type Template struct {
	ID        string
	Name      string
	Items     []string
	Links     []Link
	CreatedBy string
	CreatedAt time.Time
	UpdatedAt time.Time
}

// Link says when a template is offered: for one repeating series (the event's UID), for every
// event in one calendar, or for events carrying one category label.
type Link struct {
	Kind  string `json:"kind"`
	Value string `json:"value"`
}

// The kinds of link.
const (
	LinkSeries   = "event_series"
	LinkCalendar = "event_calendar"
	LinkCategory = "event_category"
	// LinkArrival offers the template to a person who arrives at the place (06H, start on arrival). The value is a place id.
	LinkArrival = "arrival_place"
)

var linkKinds = map[string]bool{LinkSeries: true, LinkCalendar: true, LinkCategory: true, LinkArrival: true}

// checkArrivalPlaces accepts an arrival link only for a place the person making the link may see.
func (s *Service) checkArrivalPlaces(ctx context.Context, a Actor, links []Link) error {
	for _, l := range links {
		if l.Kind == LinkArrival {
			if err := s.checkPlace(ctx, a, strings.TrimSpace(l.Value)); err != nil {
				return err
			}
		}
	}
	return nil
}

func (in TemplateInput) check() error {
	n := strings.TrimSpace(in.Name)
	if n == "" || !validText(n, 100) {
		return fmt.Errorf("%w: give the template a name of up to 100 characters", ErrBad)
	}
	if len(in.Items) == 0 || len(in.Items) > 200 {
		return fmt.Errorf("%w: a template holds 1 to 200 items", ErrBad)
	}
	for _, it := range in.Items {
		if strings.TrimSpace(it) == "" || !validText(it, 300) {
			return fmt.Errorf("%w: every item needs text of up to 300 characters", ErrBad)
		}
	}
	if len(in.Links) > 50 {
		return fmt.Errorf("%w: a template has up to 50 links", ErrBad)
	}
	seen := map[Link]bool{}
	for _, l := range in.Links {
		l.Value = strings.TrimSpace(l.Value)
		if !linkKinds[l.Kind] || l.Value == "" || !validText(l.Value, 200) {
			return fmt.Errorf("%w: a link is a series, a calendar or a category with a value", ErrBad)
		}
		if seen[l] {
			return fmt.Errorf("%w: a link is listed twice", ErrBad)
		}
		seen[l] = true
	}
	return nil
}

// TemplateInput is a template to make or to replace. An edit sends the whole thing.
type TemplateInput struct {
	Name  string
	Items []string
	Links []Link
}

func (s *Service) needTemplates(ctx context.Context, a Actor, action string) error {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Family, action)
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

func cleanItems(in []string) []string {
	out := make([]string, 0, len(in))
	for _, x := range in {
		out = append(out, strings.TrimSpace(x))
	}
	return out
}

func cleanLinks(in []Link) []Link {
	out := make([]Link, 0, len(in))
	for _, l := range in {
		out = append(out, Link{Kind: l.Kind, Value: strings.TrimSpace(l.Value)})
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Kind != out[j].Kind {
			return out[i].Kind < out[j].Kind
		}
		return out[i].Value < out[j].Value
	})
	return out
}

// CreateTemplate keeps a new template. It needs the right to create shared tasks.
func (s *Service) CreateTemplate(ctx context.Context, a Actor, in TemplateInput) (Template, error) {
	if err := in.check(); err != nil {
		return Template{}, err
	}
	if err := s.needTemplates(ctx, a, "create_shared"); err != nil {
		return Template{}, err
	}
	if err := s.checkArrivalPlaces(ctx, a, in.Links); err != nil {
		return Template{}, err
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return Template{}, err
	}
	now := s.now().UTC()
	t := Template{ID: ids.New("ctp", now), Name: strings.TrimSpace(in.Name), Items: cleanItems(in.Items), Links: cleanLinks(in.Links), CreatedBy: me, CreatedAt: now, UpdatedAt: now}
	items, _ := json.Marshal(t.Items)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Template{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO checklist_templates (id, group_id, name, items, created_by, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
		t.ID, a.GroupID, t.Name, string(items), me, now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano)); err != nil {
		return Template{}, err
	}
	if err := putLinks(ctx, tx, t.ID, t.Links); err != nil {
		return Template{}, err
	}
	return t, tx.Commit()
}

func putLinks(ctx context.Context, tx *sql.Tx, id string, links []Link) error {
	if _, err := tx.ExecContext(ctx, `DELETE FROM checklist_template_links WHERE template_id = ?`, id); err != nil {
		return err
	}
	for _, l := range links {
		if _, err := tx.ExecContext(ctx, `INSERT INTO checklist_template_links (template_id, kind, value) VALUES (?, ?, ?)`, id, l.Kind, l.Value); err != nil {
			return err
		}
	}
	return nil
}

// EditTemplate replaces a template's name, items and links. Checklists already made from it are
// not touched: each is its own copy.
func (s *Service) EditTemplate(ctx context.Context, a Actor, id string, in TemplateInput) (Template, error) {
	if err := in.check(); err != nil {
		return Template{}, err
	}
	if err := s.needTemplates(ctx, a, "edit_shared"); err != nil {
		return Template{}, err
	}
	if err := s.checkArrivalPlaces(ctx, a, in.Links); err != nil {
		return Template{}, err
	}
	if _, err := s.template(ctx, a, id); err != nil {
		return Template{}, err
	}
	now := s.now().UTC()
	items, _ := json.Marshal(cleanItems(in.Items))
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Template{}, err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `UPDATE checklist_templates SET name = ?, items = ?, updated_at = ? WHERE id = ? AND group_id = ?`,
		strings.TrimSpace(in.Name), string(items), now.Format(time.RFC3339Nano), id, a.GroupID); err != nil {
		return Template{}, err
	}
	if err := putLinks(ctx, tx, id, cleanLinks(in.Links)); err != nil {
		return Template{}, err
	}
	if err := tx.Commit(); err != nil {
		return Template{}, err
	}
	return s.template(ctx, a, id)
}

// RetireTemplate stops a template being offered. It needs the right to edit shared tasks.
func (s *Service) RetireTemplate(ctx context.Context, a Actor, id string) error {
	if err := s.needTemplates(ctx, a, "edit_shared"); err != nil {
		return err
	}
	if _, err := s.template(ctx, a, id); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE checklist_templates SET retired_at = ? WHERE id = ? AND group_id = ?`, s.now().UTC().Format(time.RFC3339Nano), id, a.GroupID)
	return err
}

func (s *Service) template(ctx context.Context, a Actor, id string) (Template, error) {
	ts, err := s.loadTemplates(ctx, a, `AND t.id = ?`, id)
	if err != nil {
		return Template{}, err
	}
	if len(ts) == 0 {
		return Template{}, ErrNotFound
	}
	return ts[0], nil
}

// Templates lists the group's live templates by name, for anyone who may see tasks.
func (s *Service) Templates(ctx context.Context, a Actor) ([]Template, error) {
	if err := s.needTemplates(ctx, a, "view"); err != nil {
		return nil, err
	}
	if _, err := s.membership(ctx, a); err != nil {
		return nil, err
	}
	return s.loadTemplates(ctx, a, "")
}

func (s *Service) loadTemplates(ctx context.Context, a Actor, extra string, args ...any) ([]Template, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT t.id, t.name, t.items, t.created_by, t.created_at, t.updated_at FROM checklist_templates t
		WHERE t.group_id = ? AND t.retired_at IS NULL `+extra+` ORDER BY lower(t.name), t.id`, append([]any{a.GroupID}, args...)...)
	if err != nil {
		return nil, err
	}
	var out []Template
	for rows.Next() {
		var t Template
		var items, c, u string
		if err := rows.Scan(&t.ID, &t.Name, &items, &t.CreatedBy, &c, &u); err != nil {
			rows.Close()
			return nil, err
		}
		_ = json.Unmarshal([]byte(items), &t.Items)
		t.CreatedAt, _ = time.Parse(time.RFC3339Nano, c)
		t.UpdatedAt, _ = time.Parse(time.RFC3339Nano, u)
		out = append(out, t)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		lr, err := s.DB.QueryContext(ctx, `SELECT kind, value FROM checklist_template_links WHERE template_id = ? ORDER BY kind, value`, out[i].ID)
		if err != nil {
			return nil, err
		}
		for lr.Next() {
			var l Link
			if err := lr.Scan(&l.Kind, &l.Value); err != nil {
				lr.Close()
				return nil, err
			}
			out[i].Links = append(out[i].Links, l)
		}
		lr.Close()
	}
	return out, nil
}

// Offers returns the templates linked to any of the given matches, once each, in name order.
// The caller says what the event is (its series, its calendar, its category); this package
// never reads events. Nothing is attached: the person decides.
func (s *Service) Offers(ctx context.Context, a Actor, matches []Link) ([]Template, error) {
	all, err := s.Templates(ctx, a)
	if err != nil {
		return nil, err
	}
	want := map[Link]bool{}
	for _, m := range matches {
		want[Link{Kind: m.Kind, Value: strings.TrimSpace(m.Value)}] = true
	}
	var out []Template
	for _, t := range all {
		for _, l := range t.Links {
			if want[l] {
				out = append(out, t)
				break
			}
		}
	}
	return out, nil
}

// AcceptInput says how to turn an offered template into a checklist.
type AcceptInput struct {
	// Title defaults to the template's name.
	Title string
	// For is the membership the checklist is for; empty means the person accepting, privately.
	For      string
	Due      string
	ChangeID string
}

// Accept makes a fresh checklist from a template: its own items, unticked, assigned to the
// chosen person through the ordinary task rules (so assigning someone else needs the assign
// right). The template is unchanged and later edits to it never reach this copy.
func (s *Service) Accept(ctx context.Context, a Actor, templateID string, in AcceptInput) (Task, error) {
	t, err := s.template(ctx, a, templateID)
	if err != nil {
		if errors.Is(err, ErrNotFound) {
			return Task{}, ErrNotFound
		}
		return Task{}, err
	}
	if err := s.needTemplates(ctx, a, "view"); err != nil {
		return Task{}, err
	}
	title := strings.TrimSpace(in.Title)
	if title == "" {
		title = t.Name
	}
	var assignees []string
	if in.For != "" {
		assignees = []string{in.For}
	}
	return s.Create(ctx, a, CreateInput{Title: title, Items: append([]string(nil), t.Items...), Assignees: assignees, Due: in.Due, ChangeID: in.ChangeID})
}
