package displays

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/homelayout"
	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// PairingLifetime matches device pairing (spec 06B): 15 minutes or first use.
const PairingLifetime = 15 * time.Minute

// MaxPending bounds the unapproved codes at once, so an unsigned caller cannot
// fill the table.
const MaxPending = 200

// Pairing errors.
var (
	ErrNoCode      = errors.New("that code does not work")
	ErrNotApproved = errors.New("waiting for a group admin to approve this screen")
	ErrBusy        = errors.New("too many screens are waiting; try again in a few minutes")
	// ErrNotPaired is the same answer for an unknown, revoked or retired screen.
	ErrNotPaired = errors.New("this screen is not paired")
)

// Pairing is what a screen shows while it waits. Secret never leaves the screen.
type Pairing struct {
	ID        string    `json:"id"`
	Code      string    `json:"code"`
	Secret    string    `json:"secret"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func hash(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func normalCode(c string) string {
	var b strings.Builder
	for _, r := range c {
		if r >= '0' && r <= '9' {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func randomToken(prefix string) (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return prefix + base64.RawURLEncoding.EncodeToString(b), nil
}

// StartPairing is called by a screen that is not paired. It needs no sign-in:
// it only makes a code to show, and grants nothing until a group admin enters it.
func (s *Service) StartPairing(ctx context.Context) (Pairing, error) {
	now := s.now().UTC()
	var pending int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM display_pairings WHERE display_id IS NULL AND expires_at > ?`, now.Format(time.RFC3339Nano)).Scan(&pending); err != nil {
		return Pairing{}, err
	}
	if pending >= MaxPending {
		return Pairing{}, ErrBusy
	}
	secret, err := randomToken("sec_")
	if err != nil {
		return Pairing{}, err
	}
	for try := 0; try < 8; try++ {
		n, err := rand.Int(rand.Reader, big.NewInt(100_000_000))
		if err != nil {
			return Pairing{}, err
		}
		code := fmt.Sprintf("%08d", n.Int64())
		var taken int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM display_pairings WHERE code_hash = ? AND display_id IS NULL AND expires_at > ?`, hash(code), now.Format(time.RFC3339Nano)).Scan(&taken); err != nil {
			return Pairing{}, err
		}
		if taken > 0 {
			continue
		}
		p := Pairing{ID: ids.New("dpr", now), Code: code, Secret: secret, ExpiresAt: now.Add(PairingLifetime)}
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO display_pairings (id, code_hash, secret_hash, created_at, expires_at) VALUES (?, ?, ?, ?, ?)`,
			p.ID, hash(code), hash(secret), now.Format(time.RFC3339Nano), p.ExpiresAt.Format(time.RFC3339Nano)); err != nil {
			return Pairing{}, err
		}
		return p, nil
	}
	return Pairing{}, ErrBusy
}

// Approve binds the screen showing a code to a registered display. Needs
// manage_area. A display keeps one paired screen: pairing again replaces the
// old one, which stops working at once.
func (s *Service) Approve(ctx context.Context, a records.Actor, displayID, code string) error {
	if _, err := s.member(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "manage_area") {
		return ErrNotAllowed
	}
	now := s.now().UTC()
	stamp := now.Format(time.RFC3339Nano)
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	var retired sql.NullString
	if err := tx.QueryRowContext(ctx, `SELECT retired_at FROM displays WHERE id = ? AND group_id = ?`, displayID, a.GroupID).Scan(&retired); errors.Is(err, sql.ErrNoRows) || retired.Valid {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	var id string
	err = tx.QueryRowContext(ctx, `SELECT id FROM display_pairings WHERE code_hash = ? AND display_id IS NULL AND revoked_at IS NULL AND expires_at > ?`, hash(normalCode(code)), stamp).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNoCode
	}
	if err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE display_pairings SET revoked_at = ? WHERE display_id = ? AND revoked_at IS NULL`, stamp, displayID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE display_pairings SET display_id = ?, approved_by = ?, approved_at = ? WHERE id = ?`, displayID, a.AccountID, stamp, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Claim is how a waiting screen collects its token, once, after approval.
func (s *Service) Claim(ctx context.Context, pairingID, secret string) (string, error) {
	now := s.now().UTC()
	var secretHash string
	var expires string
	var display, claimed, revoked sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT secret_hash, expires_at, display_id, claimed_at, revoked_at FROM display_pairings WHERE id = ?`, pairingID).
		Scan(&secretHash, &expires, &display, &claimed, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNoCode
	}
	if err != nil {
		return "", err
	}
	if subtle.ConstantTimeCompare([]byte(secretHash), []byte(hash(secret))) != 1 || claimed.Valid || revoked.Valid {
		return "", ErrNoCode
	}
	exp, _ := time.Parse(time.RFC3339Nano, expires)
	if !display.Valid {
		if !now.Before(exp) {
			return "", ErrNoCode
		}
		return "", ErrNotApproved
	}
	token, err := randomToken("dsp_")
	if err != nil {
		return "", err
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE display_pairings SET claimed_at = ?, token_hash = ? WHERE id = ? AND claimed_at IS NULL AND revoked_at IS NULL`, now.Format(time.RFC3339Nano), hash(token), pairingID)
	if err != nil {
		return "", err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return "", ErrNoCode
	}
	return token, nil
}

// Unpair stops a screen at once (remote lock and unpairing, spec 06AX). The
// registered display stays, ready to pair again. Needs manage_area.
func (s *Service) Unpair(ctx context.Context, a records.Actor, displayID string) error {
	if _, err := s.member(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "manage_area") {
		return ErrNotAllowed
	}
	var one int
	if err := s.DB.QueryRowContext(ctx, `SELECT 1 FROM displays WHERE id = ? AND group_id = ? AND retired_at IS NULL`, displayID, a.GroupID).Scan(&one); errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	} else if err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE display_pairings SET revoked_at = ? WHERE display_id = ? AND revoked_at IS NULL`, s.now().UTC().Format(time.RFC3339Nano), displayID)
	return err
}

// Paired reports whether a display has a screen paired, and when it last called.
func (s *Service) pairedState(ctx context.Context, displayID string) (bool, string) {
	var seen sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT last_seen_at FROM display_pairings WHERE display_id = ? AND claimed_at IS NOT NULL AND revoked_at IS NULL`, displayID).Scan(&seen)
	return err == nil, seen.String
}

// Screen is everything a paired screen is given: its own settings and the pages
// it may show. It carries no account, no hidden-tile reasons and no secrets.
type Screen struct {
	// GroupID is the group the screen belongs to. It stays on the server.
	GroupID string         `json:"-"`
	Display Screened       `json:"display"`
	Profile *ScreenProfile `json:"profile,omitempty"`
	Viewer  Viewer         `json:"viewer"`
	At      time.Time      `json:"at"`
}

// Screened names the screen.
type Screened struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Room string `json:"room"`
}

// ScreenProfile is the profile with only the tiles this screen may show.
type ScreenProfile struct {
	ID      string `json:"id"`
	Version int64  `json:"version"`
	Body
}

// Screen resolves a display token. A revoked, unknown or retired screen gets
// the same refusal, so a neutral screen shows and nothing private is kept.
func (s *Service) Screen(ctx context.Context, token string) (Screen, error) {
	if !strings.HasPrefix(token, "dsp_") {
		return Screen{}, ErrNotPaired
	}
	now := s.now().UTC()
	var pairID, displayID, groupID, name, room, viewer string
	var profile sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT p.id, d.id, d.group_id, d.name, d.room, d.profile_id, d.viewer
		FROM display_pairings p JOIN displays d ON d.id = p.display_id
		WHERE p.token_hash = ? AND p.revoked_at IS NULL AND d.retired_at IS NULL`, hash(token)).
		Scan(&pairID, &displayID, &groupID, &name, &room, &profile, &viewer)
	if errors.Is(err, sql.ErrNoRows) {
		return Screen{}, ErrNotPaired
	}
	if err != nil {
		return Screen{}, err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE display_pairings SET last_seen_at = ? WHERE id = ?`, now.Format(time.RFC3339Nano), pairID)
	out := Screen{GroupID: groupID, Display: Screened{ID: displayID, Name: name, Room: room}, At: now}
	if err := json.Unmarshal([]byte(viewer), &out.Viewer); err != nil {
		return Screen{}, err
	}
	if !profile.Valid {
		return out, nil
	}
	var sp ScreenProfile
	var body string
	var retired sql.NullString
	err = s.DB.QueryRowContext(ctx, `SELECT id, version, body, retired_at FROM display_profiles WHERE id = ?`, profile.String).Scan(&sp.ID, &sp.Version, &body, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid {
		return out, nil
	}
	if err != nil {
		return Screen{}, err
	}
	if err := json.Unmarshal([]byte(body), &sp.Body); err != nil {
		return Screen{}, err
	}
	for i := range sp.Pages {
		kept := []homelayout.Item{}
		for _, it := range sp.Pages[i].Items {
			if t, ok := s.Tiles.Get(it.Tile); ok && ShowsTile(out.Viewer, t) {
				kept = append(kept, it)
			}
		}
		sp.Pages[i].Items = kept
	}
	out.Profile = &sp
	return out, nil
}

// Shows says whether the screen's viewer permissions include a module, and the
// module is one a shared screen may ever show.
func (sc Screen) Shows(module string) bool {
	if never[module] {
		return false
	}
	for _, m := range sc.Viewer.Modules {
		if m == module {
			return true
		}
	}
	return false
}
