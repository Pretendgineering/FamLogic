// Package agents holds agent credentials (spec 02G, 06BC): a named credential a person makes
// for an outside script or agent. It never has more than the person's own ordinary rights in
// one group, starts read-only, always expires and can be stopped at once. Only a hash of the
// secret is kept and the secret is shown once. This package stores and manages credentials;
// nothing accepts one as a sign-in yet.
package agents

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Area is the permission area that gates making and seeing credentials.
const Area = "api"

// SecretPrefix starts every agent secret, so a leaked one is easy to spot and never mistaken
// for a session token.
const SecretPrefix = "fa_"

// Limits.
const (
	MaxLive   = 20
	MaxGrants = 40
	MinLife   = time.Hour
	MaxLife   = 366 * 24 * time.Hour
	maxName   = 80
	maxNote   = 200
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that credential cannot be made")
	ErrNotAllowed = errors.New("you cannot do that here")
	ErrNotFound   = errors.New("no such credential")
	ErrState      = errors.New("that credential is not in a state to change that way")
)

// Allow says whether a person currently holds a right in a group, the same way every other
// module asks. Agents get the person's ordinary right, never an admin elevation.
type Allow func(ctx context.Context, accountID, groupID, area, action string) (bool, error)

// Grant is one area and one action a credential may use.
type Grant struct {
	Area   string `json:"area"`
	Action string `json:"action"`
}

// Scope is an area an agent may be given, with the actions that make sense for it.
type Scope struct {
	Area    string
	Label   string
	Actions []string
}

// ActionLabels are the plain words for the actions an agent can be given.
var ActionLabels = map[string]string{
	"view":          "Read",
	"interact":      "Tick off and reply",
	"complete":      "Tick off",
	"create_shared": "Add",
	"edit_own":      "Change what it added",
	"edit_shared":   "Change anything shared",
}

var actionOrder = []string{"view", "interact", "create_shared", "edit_own", "edit_shared"}

// scopes is every area an agent may ever be given. Health, budget, location, the vault,
// profiles and anything about children are left out on purpose: they need their own grant the
// specification has not defined. Deleting, sharing, exporting and managing are never offered.
var scopes = []Scope{
	{"tasks", "Tasks and checklists", []string{"view", "complete", "create_shared", "edit_own", "edit_shared"}}, // tasks have no "interact": ticking off is "complete"
	{"shopping", "Shopping lists", actionOrder},
	{"calendar", "Calendar", actionOrder},
	{"pantry", "Pantry", actionOrder},
	{"recipes", "Recipes", actionOrder},
	{"meals", "Meal plan", actionOrder},
}

// Credential is one credential as its owner sees it. The secret is never part of it.
type Credential struct {
	ID         string
	GroupID    string
	Name       string
	Note       string
	Grants     []Grant
	CreatedAt  time.Time
	ExpiresAt  time.Time
	LastUsedAt *time.Time
	Status     string // active, suspended, expired, revoked
}

// GrantState is a grant and whether its owner still holds that right. A grant the owner no
// longer holds does nothing: the credential loses it the moment they do.
type GrantState struct {
	Grant
	Holds bool
}

// View is a credential with its effective grants and its history.
type View struct {
	Credential
	Effective []GrantState
	Events    []Event
}

// Event is one thing that happened to a credential.
type Event struct {
	At   time.Time
	Kind string
	By   string
}

// Service manages credentials.
type Service struct {
	DB    *sql.DB
	Allow Allow
	Now   func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339Nano) }

func hash(secret string) string {
	sum := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(sum[:])
}

// Scopes lists, for one person in one group, each area an agent may be given and only the
// actions that person holds right now, so the screen never offers more than they have.
func (s *Service) Scopes(ctx context.Context, accountID, groupID string) ([]Scope, error) {
	if err := s.canSee(ctx, accountID, groupID); err != nil {
		return nil, err
	}
	out := []Scope{}
	for _, sc := range scopes {
		var have []string
		for _, a := range sc.Actions {
			ok, err := s.Allow(ctx, accountID, groupID, sc.Area, a)
			if err != nil {
				return nil, err
			}
			if ok {
				have = append(have, a)
			}
		}
		if len(have) > 0 {
			out = append(out, Scope{Area: sc.Area, Label: sc.Label, Actions: have})
		}
	}
	return out, nil
}

func (s *Service) canSee(ctx context.Context, accountID, groupID string) error {
	ok, err := s.Allow(ctx, accountID, groupID, Area, "view")
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

func grantable(g Grant) bool {
	for _, sc := range scopes {
		if sc.Area != g.Area {
			continue
		}
		for _, a := range sc.Actions {
			if a == g.Action {
				return true
			}
		}
	}
	return false
}

// CreateInput makes a credential.
type CreateInput struct {
	GroupID   string
	Name      string
	Note      string
	Grants    []Grant
	ExpiresAt time.Time
}

// Create makes a credential for accountID and returns its secret, once. The person must be
// allowed to make credentials here and must hold every right they hand over.
func (s *Service) Create(ctx context.Context, accountID string, in CreateInput) (Credential, string, error) {
	if ok, err := s.Allow(ctx, accountID, in.GroupID, Area, "interact"); err != nil {
		return Credential{}, "", err
	} else if !ok {
		return Credential{}, "", ErrNotAllowed
	}
	name := strings.TrimSpace(in.Name)
	note := strings.TrimSpace(in.Note)
	if name == "" || len([]rune(name)) > maxName {
		return Credential{}, "", fmt.Errorf("%w: name it, in up to %d characters", ErrBad, maxName)
	}
	if len([]rune(note)) > maxNote {
		return Credential{}, "", fmt.Errorf("%w: the note is up to %d characters", ErrBad, maxNote)
	}
	now := s.now()
	if in.ExpiresAt.Before(now.Add(MinLife)) || in.ExpiresAt.After(now.Add(MaxLife)) {
		return Credential{}, "", fmt.Errorf("%w: it must expire between an hour and a year from now", ErrBad)
	}
	if len(in.Grants) == 0 || len(in.Grants) > MaxGrants {
		return Credential{}, "", fmt.Errorf("%w: choose what it may do", ErrBad)
	}
	seen := map[Grant]bool{}
	var grants []Grant
	for _, g := range in.Grants {
		if !grantable(g) {
			return Credential{}, "", fmt.Errorf("%w: %s %s cannot be given to an agent", ErrBad, g.Area, g.Action)
		}
		if seen[g] {
			continue
		}
		seen[g] = true
		ok, err := s.Allow(ctx, accountID, in.GroupID, g.Area, g.Action)
		if err != nil {
			return Credential{}, "", err
		}
		if !ok {
			return Credential{}, "", fmt.Errorf("%w: you do not have %s %s yourself", ErrNotAllowed, g.Area, g.Action)
		}
		grants = append(grants, g)
	}
	sort.Slice(grants, func(i, j int) bool {
		if grants[i].Area != grants[j].Area {
			return grants[i].Area < grants[j].Area
		}
		return grants[i].Action < grants[j].Action
	})
	var live int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM agent_credentials WHERE account_id = ? AND revoked_at IS NULL AND expires_at > ?`, accountID, stamp(now)).Scan(&live); err != nil {
		return Credential{}, "", err
	}
	if live >= MaxLive {
		return Credential{}, "", fmt.Errorf("%w: up to %d at a time; revoke one you no longer use", ErrBad, MaxLive)
	}
	secret, err := newSecret()
	if err != nil {
		return Credential{}, "", err
	}
	gj, _ := json.Marshal(grants)
	c := Credential{ID: ids.New("agt", now), GroupID: in.GroupID, Name: name, Note: note, Grants: grants, CreatedAt: now, ExpiresAt: in.ExpiresAt.UTC(), Status: "active"}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return Credential{}, "", err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `INSERT INTO agent_credentials (id, account_id, group_id, name, note, secret_hash, grants, created_at, expires_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		c.ID, accountID, c.GroupID, name, note, hash(secret), string(gj), stamp(now), stamp(c.ExpiresAt)); err != nil {
		return Credential{}, "", err
	}
	if err := event(ctx, tx, c.ID, "created", accountID, now); err != nil {
		return Credential{}, "", err
	}
	return c, secret, tx.Commit()
}

func newSecret() (string, error) {
	raw := make([]byte, 32)
	if _, err := rand.Read(raw); err != nil {
		return "", err
	}
	return SecretPrefix + base64.RawURLEncoding.EncodeToString(raw), nil
}

type execer interface {
	ExecContext(ctx context.Context, q string, args ...any) (sql.Result, error)
}

func event(ctx context.Context, tx execer, id, kind, by string, at time.Time) error {
	_, err := tx.ExecContext(ctx, `INSERT INTO agent_credential_events (id, credential_id, at, kind, by_account) VALUES (?, ?, ?, ?, ?)`, ids.New("age", at), id, stamp(at), kind, by)
	return err
}

func status(now time.Time, expires time.Time, suspended, revoked bool) string {
	switch {
	case revoked:
		return "revoked"
	case suspended:
		return "suspended"
	case !expires.After(now):
		return "expired"
	}
	return "active"
}

// List returns a person's own credentials in one group, newest first, each with whether they
// still hold every right it carries and what has happened to it.
func (s *Service) List(ctx context.Context, accountID, groupID string) ([]View, error) {
	if err := s.canSee(ctx, accountID, groupID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, note, grants, created_at, expires_at, last_used_at, suspended_at, revoked_at FROM agent_credentials
		WHERE account_id = ? AND group_id = ? ORDER BY created_at DESC, id DESC`, accountID, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	now := s.now()
	var out []View
	for rows.Next() {
		var c Credential
		var gj, created, expires string
		var used, susp, rev sql.NullString
		if err := rows.Scan(&c.ID, &c.Name, &c.Note, &gj, &created, &expires, &used, &susp, &rev); err != nil {
			return nil, err
		}
		c.GroupID = groupID
		_ = json.Unmarshal([]byte(gj), &c.Grants)
		c.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
		c.ExpiresAt, _ = time.Parse(time.RFC3339Nano, expires)
		if used.Valid {
			if t, err := time.Parse(time.RFC3339Nano, used.String); err == nil {
				c.LastUsedAt = &t
			}
		}
		c.Status = status(now, c.ExpiresAt, susp.Valid, rev.Valid)
		out = append(out, View{Credential: c})
	}
	if err := rows.Err(); err != nil {
		return nil, err
	}
	for i := range out {
		for _, g := range out[i].Grants {
			holds, err := s.Allow(ctx, accountID, groupID, g.Area, g.Action)
			if err != nil {
				return nil, err
			}
			out[i].Effective = append(out[i].Effective, GrantState{Grant: g, Holds: holds})
		}
		ev, err := s.events(ctx, out[i].ID)
		if err != nil {
			return nil, err
		}
		out[i].Events = ev
	}
	return out, nil
}

func (s *Service) events(ctx context.Context, id string) ([]Event, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT at, kind, by_account FROM agent_credential_events WHERE credential_id = ? ORDER BY at, id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Event
	for rows.Next() {
		var e Event
		var at string
		if err := rows.Scan(&at, &e.Kind, &e.By); err != nil {
			return nil, err
		}
		e.At, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, e)
	}
	return out, rows.Err()
}

// change runs one state change on the caller's own credential. Anyone else's is "no such".
func (s *Service) change(ctx context.Context, accountID, id, kind string, apply func(tx *sql.Tx, now time.Time, expires time.Time, susp, rev bool) error) error {
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var expires string
	var susp, rev sql.NullString
	err = tx.QueryRowContext(ctx, `SELECT expires_at, suspended_at, revoked_at FROM agent_credentials WHERE id = ? AND account_id = ?`, id, accountID).Scan(&expires, &susp, &rev)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	now := s.now()
	exp, _ := time.Parse(time.RFC3339Nano, expires)
	if err := apply(tx, now, exp, susp.Valid, rev.Valid); err != nil {
		return err
	}
	if err := event(ctx, tx, id, kind, accountID, now); err != nil {
		return err
	}
	return tx.Commit()
}

// mayManage refuses to make a credential work again for someone who could not make one now.
// Stopping one (suspend, revoke) is never gated: a person can always shut off their own.
func (s *Service) mayManage(ctx context.Context, accountID, id string) error {
	var group string
	err := s.DB.QueryRowContext(ctx, `SELECT group_id FROM agent_credentials WHERE id = ? AND account_id = ?`, id, accountID).Scan(&group)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	ok, err := s.Allow(ctx, accountID, group, Area, "interact")
	if err != nil {
		return err
	}
	if !ok {
		return ErrNotAllowed
	}
	return nil
}

// Suspend pauses a credential at once; Resume lifts that. A revoked or expired one stays so.
func (s *Service) Suspend(ctx context.Context, accountID, id string) error {
	return s.change(ctx, accountID, id, "suspended", func(tx *sql.Tx, now, exp time.Time, susp, rev bool) error {
		if rev {
			return ErrState
		}
		_, err := tx.ExecContext(ctx, `UPDATE agent_credentials SET suspended_at = COALESCE(suspended_at, ?) WHERE id = ?`, stamp(now), id)
		return err
	})
}

// Resume lifts a suspension. Making a credential work again needs the right to make one.
func (s *Service) Resume(ctx context.Context, accountID, id string) error {
	if err := s.mayManage(ctx, accountID, id); err != nil {
		return err
	}
	return s.change(ctx, accountID, id, "resumed", func(tx *sql.Tx, now, exp time.Time, susp, rev bool) error {
		if rev || !exp.After(now) {
			return ErrState
		}
		_, err := tx.ExecContext(ctx, `UPDATE agent_credentials SET suspended_at = NULL WHERE id = ?`, id)
		return err
	})
}

// Revoke ends a credential for good.
func (s *Service) Revoke(ctx context.Context, accountID, id string) error {
	return s.change(ctx, accountID, id, "revoked", func(tx *sql.Tx, now, exp time.Time, susp, rev bool) error {
		if rev {
			return nil
		}
		_, err := tx.ExecContext(ctx, `UPDATE agent_credentials SET revoked_at = ? WHERE id = ?`, stamp(now), id)
		return err
	})
}

// Rotate gives a credential a new secret and ends the old one, keeping its grants and expiry.
func (s *Service) Rotate(ctx context.Context, accountID, id string) (string, error) {
	if err := s.mayManage(ctx, accountID, id); err != nil {
		return "", err
	}
	secret, err := newSecret()
	if err != nil {
		return "", err
	}
	err = s.change(ctx, accountID, id, "rotated", func(tx *sql.Tx, now, exp time.Time, susp, rev bool) error {
		if rev || !exp.After(now) {
			return ErrState
		}
		_, err := tx.ExecContext(ctx, `UPDATE agent_credentials SET secret_hash = ? WHERE id = ?`, hash(secret), id)
		return err
	})
	return secret, err
}

// Label is the plain words for a grant, such as "Shopping lists: Add".
func Label(g Grant) string {
	area := g.Area
	for _, sc := range scopes {
		if sc.Area == g.Area {
			area = sc.Label
		}
	}
	act := ActionLabels[g.Action]
	if act == "" {
		act = g.Action
	}
	return area + ": " + act
}
