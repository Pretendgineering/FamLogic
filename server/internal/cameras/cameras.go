// Package cameras is the household camera registry (spec 06AW, S33), first piece:
// cameras a group's admin adds, viewing grants for single people, and snapshots read
// from a camera on demand. FamLogic is a viewer, not a recorder: nothing a camera
// sends is ever stored, and no copy is kept after the reply goes out.
//
// Four rules shape it.
//   - The server's admin decides which addresses this server may call at all (the same
//     allow-list Immich uses, empty until an admin adds one), so cameras are off until
//     then. The address is checked where the connection is made, on every redirect, and
//     never again by name, and the server's own loopback is never reachable.
//   - Seeing a camera is a viewing grant for one person and one camera. Membership,
//     being an admin and a camera being in the group grant nothing; the grant is
//     checked on every snapshot, so taking it back stops the next picture at once.
//   - A camera's username and password are sealed and used only on the server. The
//     full address, the login and anything a camera answers with are left out of every
//     reply, error and log; a failure says only that the camera could not be reached.
//   - Pictures are fetched when asked for and sent with no-store: nothing is cached.
package cameras

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strings"
	"sync"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
)

// Area is the permission area. Its only action, manage_area, is what adding, removing
// and granting need; a group admin has it and no preset does.
const Area = "camera"

// Errors. None of them carries an address, a login or a camera's own words.
var (
	ErrBad           = errors.New("that camera is not valid")
	ErrNotAllowed    = records.ErrNotAllowed
	ErrNotFound      = records.ErrNotFound
	ErrHostNotListed = errors.New("the server admin has not allowed this camera's address yet")
	ErrUnreachable   = errors.New("the camera could not be reached")
	ErrTooSoon       = errors.New("wait a moment before asking this camera again")
)

const (
	IDPrefix         = "cam_"
	MaxNameLength    = 60
	MaxPerGroup      = 20
	MaxSnapshotBytes = 6 << 20
	// MinGap is the shortest time between two reads of one camera; a person or a screen
	// asking faster is told to wait, so a camera is never hammered.
	MinGap = time.Second
)

var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)

// Sealer keeps a secret sealed for a group.
type Sealer interface {
	Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error)
	Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error)
}

// Service runs the registry.
type Service struct {
	DB    *sql.DB
	Seal  Sealer
	Allow records.Authorize
	Now   func() time.Time
	// Fetch is the fetcher to use; nil builds one that obeys the allow-list and never
	// reaches the server's own loopback.
	Fetch *safefetch.Fetcher

	// Notify tells people about a camera alert; nil means alerts are off.
	Notify Notifier

	mu   sync.Mutex
	last map[string]time.Time
	fr   frigateState
}

// Status says how the last read of a camera went.
type Status string

const (
	StatusUnknown Status = "unknown" // never read
	StatusOK      Status = "ok"      // the last read worked
	StatusOffline Status = "offline" // the last read failed
)

// Camera is a camera as someone who may see it is shown it. The address and login are never included;
// Host is the host name only, and only an admin gets it.
type Camera struct {
	ID      string
	Name    string
	Host    string
	Created time.Time
	// CanView says the person asking has a viewing grant for it.
	CanView bool
	Status  Status
	// CheckedAt is when the camera was last read, successfully or not.
	CheckedAt *time.Time
}

// Viewer is a person with a viewing grant.
type Viewer struct {
	MembershipID string
	GrantedAt    time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func (s *Service) fetcher() *safefetch.Fetcher {
	if s.Fetch != nil {
		return s.Fetch
	}
	return &safefetch.Fetcher{AllowHost: s.hostListed, NoLoopback: true, Timeout: 15 * time.Second}
}

func (s *Service) isAdmin(ctx context.Context, a records.Actor) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, "manage_area")
	return err == nil && ok
}

func newID() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return IDPrefix + hex.EncodeToString(b)
}

func (s *Service) hostListed(host string) bool {
	var n int
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM outbound_allow WHERE host = ?`, host).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

func cleanHost(raw string) (string, bool) {
	h := strings.ToLower(strings.TrimSuffix(strings.TrimSpace(raw), "."))
	if a, err := netip.ParseAddr(strings.Trim(h, "[]")); err == nil {
		return a.Unmap().String(), true
	}
	return h, hostPattern.MatchString(h)
}

// member is the active membership of the person acting, or ErrNotFound.
func (s *Service) member(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL
		AND NOT (suspended_at IS NOT NULL AND (suspended_until IS NULL OR suspended_until > ?))`,
		a.GroupID, a.AccountID, s.now().UTC().Format(time.RFC3339Nano)).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

type login struct {
	User string `json:"u"`
	Pass string `json:"p"`
}

// Input is a camera to add. The address is a snapshot address: a page that answers with one picture.
type Input struct {
	Name        string
	SnapshotURL string
	Username    string
	Password    string
}

func parseAddress(raw string) (*url.URL, string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || len(raw) > 1000 {
		return nil, "", fmt.Errorf("%w: use a snapshot address that starts with http:// or https://, with no login in it", ErrBad)
	}
	host, ok := cleanHost(u.Hostname())
	if !ok {
		return nil, "", fmt.Errorf("%w: the address has no usable host name", ErrBad)
	}
	u.Fragment = ""
	return u, host, nil
}

// Add registers a camera after reading one picture from it to make sure it works.
// Only an admin may, and only for an address the server's admin has allowed.
func (s *Service) Add(ctx context.Context, a records.Actor, in Input) (Camera, error) {
	if !s.isAdmin(ctx, a) {
		return Camera{}, ErrNotAllowed
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return Camera{}, err
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len([]rune(name)) > MaxNameLength {
		return Camera{}, fmt.Errorf("%w: a name is 1 to %d characters", ErrBad, MaxNameLength)
	}
	u, host, err := parseAddress(in.SnapshotURL)
	if err != nil {
		return Camera{}, err
	}
	if (in.Username == "") != (in.Password == "") || len(in.Username) > 200 || len(in.Password) > 200 || strings.ContainsAny(in.Username, ":\r\n") || strings.ContainsAny(in.Password, "\r\n") {
		return Camera{}, fmt.Errorf("%w: give both a username and a password, or neither", ErrBad)
	}
	if !s.hostListed(host) {
		return Camera{}, ErrHostNotListed
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM cameras WHERE group_id = ?`, a.GroupID).Scan(&n); err != nil {
		return Camera{}, err
	}
	if n >= MaxPerGroup {
		return Camera{}, fmt.Errorf("%w: at most %d cameras", ErrBad, MaxPerGroup)
	}
	c := Camera{ID: newID(), Name: name, Host: host, Created: s.now().UTC(), Status: StatusUnknown}
	if _, err := s.read(ctx, u.String(), in.Username, in.Password); err != nil {
		return Camera{}, err
	}
	var sealed []byte
	if in.Username != "" {
		b, _ := json.Marshal(login{in.Username, in.Password})
		if sealed, err = s.Seal.Seal(ctx, a.GroupID, "camera", b, []byte(c.ID)); err != nil {
			return Camera{}, err
		}
	}
	at := c.Created.Format(time.RFC3339Nano)
	_, err = s.DB.ExecContext(ctx, `INSERT INTO cameras (id, group_id, name, snapshot_url, host, sealed_login, created_by, created_at, last_ok_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`, c.ID, a.GroupID, name, u.String(), host, sealed, me, at, at)
	if err != nil {
		return Camera{}, err
	}
	c.Status, c.CheckedAt = StatusOK, &c.Created
	return c, nil
}

// List returns the cameras the person may see: an admin sees every camera in the group (and which
// of them they themselves may view); anyone else sees only the cameras they hold a viewing grant for.
func (s *Service) List(ctx context.Context, a records.Actor) ([]Camera, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	admin := s.isAdmin(ctx, a)
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.name, c.host, c.created_at, c.last_ok_at, c.last_fail_at,
			EXISTS (SELECT 1 FROM camera_grants g WHERE g.camera_id = c.id AND g.membership_id = ?)
		FROM cameras c WHERE c.group_id = ? ORDER BY c.created_at, c.id`, me, a.GroupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Camera{}
	for rows.Next() {
		var c Camera
		var created string
		var ok, fail sql.NullString
		if err := rows.Scan(&c.ID, &c.Name, &c.Host, &created, &ok, &fail, &c.CanView); err != nil {
			return nil, err
		}
		if !admin && !c.CanView {
			continue
		}
		if !admin {
			c.Host = ""
		}
		c.Created, _ = time.Parse(time.RFC3339Nano, created)
		c.Status, c.CheckedAt = status(ok.String, fail.String)
		out = append(out, c)
	}
	return out, rows.Err()
}

func status(ok, fail string) (Status, *time.Time) {
	var okT, failT time.Time
	if ok != "" {
		okT, _ = time.Parse(time.RFC3339Nano, ok)
	}
	if fail != "" {
		failT, _ = time.Parse(time.RFC3339Nano, fail)
	}
	switch {
	case okT.IsZero() && failT.IsZero():
		return StatusUnknown, nil
	case failT.After(okT):
		return StatusOffline, &failT
	}
	return StatusOK, &okT
}

// Delete removes a camera and every viewing grant on it at once.
func (s *Service) Delete(ctx context.Context, a records.Actor, id string) error {
	if !s.isAdmin(ctx, a) {
		return ErrNotAllowed
	}
	for _, t := range []string{"camera_grants", "camera_display_grants"} {
		if _, err := s.DB.ExecContext(ctx, `DELETE FROM `+t+` WHERE camera_id IN (SELECT id FROM cameras WHERE id = ? AND group_id = ?)`, id, a.GroupID); err != nil {
			return err
		}
	}
	res, err := s.DB.ExecContext(ctx, `DELETE FROM cameras WHERE id = ? AND group_id = ?`, id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func (s *Service) cameraInGroup(ctx context.Context, groupID, id string) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM cameras WHERE id = ? AND group_id = ?`, id, groupID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// Viewers lists who holds a viewing grant for a camera. Only an admin may ask.
func (s *Service) Viewers(ctx context.Context, a records.Actor, id string) ([]Viewer, error) {
	if !s.isAdmin(ctx, a) {
		return nil, ErrNotAllowed
	}
	if err := s.cameraInGroup(ctx, a.GroupID, id); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT membership_id, granted_at FROM camera_grants WHERE camera_id = ? ORDER BY granted_at, membership_id`, id)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Viewer{}
	for rows.Next() {
		var v Viewer
		var at string
		if err := rows.Scan(&v.MembershipID, &at); err != nil {
			return nil, err
		}
		v.GrantedAt, _ = time.Parse(time.RFC3339Nano, at)
		out = append(out, v)
	}
	return out, rows.Err()
}

// Grant lets one member of the group view one camera. Only an admin may.
func (s *Service) Grant(ctx context.Context, a records.Actor, id, membershipID string) error {
	if !s.isAdmin(ctx, a) {
		return ErrNotAllowed
	}
	if err := s.cameraInGroup(ctx, a.GroupID, id); err != nil {
		return err
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, membershipID, a.GroupID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	by, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO camera_grants (camera_id, membership_id, granted_by, granted_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(camera_id, membership_id) DO NOTHING`, id, membershipID, by, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// Revoke takes a viewing grant back. The person's next snapshot is refused.
func (s *Service) Revoke(ctx context.Context, a records.Actor, id, membershipID string) error {
	if !s.isAdmin(ctx, a) {
		return ErrNotAllowed
	}
	if err := s.cameraInGroup(ctx, a.GroupID, id); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM camera_grants WHERE camera_id = ? AND membership_id = ?`, id, membershipID)
	return err
}

// Snapshot is one picture read from a camera just now.
type Snapshot struct {
	ContentType string
	Data        []byte
}

// Snapshot reads a picture from the camera for someone holding a viewing grant. Nobody
// else gets one, whatever their role: a camera that is not theirs answers "not found".
func (s *Service) Snapshot(ctx context.Context, a records.Actor, id string) (Snapshot, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Snapshot{}, err
	}
	var url_ string
	var sealed []byte
	err = s.DB.QueryRowContext(ctx, `SELECT c.snapshot_url, c.sealed_login FROM cameras c
		JOIN camera_grants g ON g.camera_id = c.id AND g.membership_id = ?
		WHERE c.id = ? AND c.group_id = ?`, me, id, a.GroupID).Scan(&url_, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, err
	}
	return s.fetch(ctx, a.GroupID, id, url_, sealed, func() (bool, error) {
		var still int
		err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM camera_grants WHERE camera_id = ? AND membership_id = ?`, id, me).Scan(&still)
		return still > 0, err
	})
}

// fetch reads a picture for a caller already shown to hold a grant, remembers how the read went, and
// checks the grant once more afterwards: one taken back while the camera was answering still stops this picture.
func (s *Service) fetch(ctx context.Context, groupID, id, address string, sealed []byte, stillGranted func() (bool, error)) (Snapshot, error) {
	if !s.gap(id) {
		return Snapshot{}, ErrTooSoon
	}
	var l login
	if sealed != nil {
		b, err := s.Seal.Open(ctx, groupID, "camera", sealed, []byte(id))
		if err != nil || json.Unmarshal(b, &l) != nil {
			return Snapshot{}, ErrUnreachable
		}
	}
	snap, err := s.read(ctx, address, l.User, l.Pass)
	at := s.now().UTC().Format(time.RFC3339Nano)
	if err != nil {
		_, _ = s.DB.ExecContext(ctx, `UPDATE cameras SET last_fail_at = ? WHERE id = ?`, at, id)
		return Snapshot{}, err
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE cameras SET last_ok_at = ? WHERE id = ?`, at, id)
	if ok, err := stillGranted(); err != nil || !ok {
		return Snapshot{}, ErrNotFound
	}
	return snap, nil
}

// gap reports whether enough time has passed since this camera was last read, and notes now as the last read.
func (s *Service) gap(id string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.last == nil {
		s.last = map[string]time.Time{}
	}
	now := s.now()
	if at, ok := s.last[id]; ok && now.Sub(at) < MinGap {
		return false
	}
	s.last[id] = now
	return true
}

// read fetches one picture. Every failure becomes ErrUnreachable, so nothing a camera or the network said
// (an address, a login, a banner) can reach a person, a log or an error.
func (s *Service) read(ctx context.Context, address, user, pass string) (Snapshot, error) {
	// A server that was just restored, or is held for any reason, calls nothing outside.
	var held int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM instance_state WHERE key = 'outbound_hold'`).Scan(&held); err != nil || held > 0 {
		return Snapshot{}, ErrUnreachable
	}
	h := http.Header{"Accept": {"image/jpeg, image/png, image/*;q=0.5"}, "User-Agent": {"FamLogic camera"}}
	f := s.fetcher()
	// The login is sent only in answer to what the camera asks for: its own Digest challenge, or
	// Basic when it asks for that or does not say.
	res, err := f.Do(ctx, address, h)
	if err == nil && res.StatusCode == http.StatusUnauthorized && user != "" {
		ch := res.Header.Get("WWW-Authenticate")
		res.Body.Close()
		if c, ok := parseChallenge(ch); ok {
			auth, ok := c.authorize(user, pass, address)
			if !ok {
				return Snapshot{}, ErrUnreachable
			}
			h.Set("Authorization", auth)
		} else {
			h.Set("Authorization", "Basic "+base64.StdEncoding.EncodeToString([]byte(user+":"+pass)))
		}
		res, err = f.Do(ctx, address, h)
	}
	if err != nil {
		if errors.Is(err, safefetch.ErrRefused) {
			return Snapshot{}, ErrHostNotListed
		}
		return Snapshot{}, ErrUnreachable
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return Snapshot{}, ErrUnreachable
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, MaxSnapshotBytes+1))
	if err != nil || len(b) == 0 || len(b) > MaxSnapshotBytes {
		return Snapshot{}, ErrUnreachable
	}
	// What the camera calls its answer is not trusted: only a JPEG or a PNG is passed on, found by its first bytes.
	switch {
	case len(b) > 3 && b[0] == 0xff && b[1] == 0xd8 && b[2] == 0xff:
		return Snapshot{ContentType: "image/jpeg", Data: b}, nil
	case len(b) > 8 && string(b[:8]) == "\x89PNG\r\n\x1a\n":
		return Snapshot{ContentType: "image/png", Data: b}, nil
	}
	return Snapshot{}, ErrUnreachable
}
