package cameras

// Camera alerts from Frigate (S33, spec 06AW). Frigate itself publishes events over MQTT, but it also answers
// an events question over HTTP, so the server asks it, every few seconds, for events newer than the last one
// it handled. That opens no new way into the server: it is the same outbound call, to an address the server
// admin listed, with a login sealed the same way a camera's is.
//
// The rules: it is off until a group admin adds Frigate's address and matches its cameras to FamLogic's;
// the newest event handled is remembered, so a restart repeats nothing and never floods with old events;
// repeated events from one camera for one kind of object become one alert for a few minutes; only people
// with a viewing grant for that camera are told, only if they have not turned alerts off, and only for the
// kinds of object they picked; the notice carries no picture and no words from Frigate, only which camera.
// If Frigate cannot be reached the admin sees that, and the server waits longer between tries.

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
)

const (
	// AlertWindow is how long repeated events for one kind of object at one camera stay one alert.
	AlertWindow = 5 * time.Minute
	// StaleAfter is how old an event may be and still alert; older ones are skipped.
	StaleAfter = 10 * time.Minute
	// PollEvery is the shortest wait between asking Frigate; MaxBackoff the longest after failures.
	PollEvery  = 10 * time.Second
	MaxBackoff = 5 * time.Minute
	// MaxEvents is how many events one ask returns; MaxEventsBytes caps what is read of the answer.
	MaxEvents      = 50
	MaxEventsBytes = 2 << 20
	// MaxLabels is how many kinds of object a person may pick.
	MaxLabels = 10
	// DefaultLabels is what a person is alerted for until they choose (Proposed).
	DefaultLabels = "person"
)

var labelPattern = regexp.MustCompile(`^[a-z][a-z0-9_]{0,31}$`)
var frigateNamePattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,63}$`)

// Notifier tells a person about a notice; the notification service is one.
type Notifier interface {
	Notify(ctx context.Context, n notify.Notice) (notify.Outcome, int, error)
}

// FrigateInput is Frigate's address (just scheme, host and port) and an optional login.
type FrigateInput struct {
	Address  string
	Username string
	Password string
}

// Mapping pairs one FamLogic camera with a camera name in Frigate.
type Mapping struct {
	CameraID    string
	FrigateName string
}

// FrigateInfo is what an admin sees. The address is shown as its host only; the login is never shown.
type FrigateInfo struct {
	Connected bool
	Host      string
	Status    Status
	CheckedAt *time.Time
	Mappings  []Mapping
}

// AlertPrefs is one person's choice.
type AlertPrefs struct {
	Enabled bool
	Labels  []string
}

type frigateEvent struct {
	ID        string  `json:"id"`
	Camera    string  `json:"camera"`
	Label     string  `json:"label"`
	StartTime float64 `json:"start_time"`
}

// ErrFrigateOff is returned for something that needs Frigate connected when it is not.
var ErrFrigateOff = errors.New("Frigate is not connected for this group")

type frigateState struct {
	mu     sync.Mutex
	tokens map[string]token
}

type token struct {
	value string
	until time.Time
}

func baseAddress(raw string) (string, string, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Hostname() == "" || u.User != nil || len(raw) > 300 {
		return "", "", fmt.Errorf("%w: use Frigate's address starting with http:// or https://, with no login in it", ErrBad)
	}
	host, ok := cleanHost(u.Hostname())
	if !ok {
		return "", "", fmt.Errorf("%w: the address has no usable host name", ErrBad)
	}
	u.Path, u.RawQuery, u.Fragment = "", "", ""
	return strings.TrimSuffix(u.String(), "/"), host, nil
}

func epoch(t time.Time) float64 { return float64(t.UnixNano()) / 1e9 }

// SetFrigate connects Frigate for the group, replacing an earlier connection but keeping the camera matches.
// It asks Frigate once to make sure the address and login work. Only an admin may, and only for an address
// the server admin has allowed. Events from before now never alert.
func (s *Service) SetFrigate(ctx context.Context, a records.Actor, in FrigateInput) (FrigateInfo, error) {
	if !s.isAdmin(ctx, a) {
		return FrigateInfo{}, ErrNotAllowed
	}
	me, err := s.member(ctx, a)
	if err != nil {
		return FrigateInfo{}, err
	}
	base, host, err := baseAddress(in.Address)
	if err != nil {
		return FrigateInfo{}, err
	}
	if (in.Username == "") != (in.Password == "") || len(in.Username) > 200 || len(in.Password) > 200 || strings.ContainsAny(in.Username+in.Password, "\r\n") {
		return FrigateInfo{}, fmt.Errorf("%w: give both a username and a password, or neither", ErrBad)
	}
	if !s.hostListed(host) {
		return FrigateInfo{}, ErrHostNotListed
	}
	now := s.now().UTC()
	if _, err := s.askFrigate(ctx, a.GroupID, base, login{in.Username, in.Password}, nil, epoch(now), 1); err != nil {
		return FrigateInfo{}, err
	}
	var sealed []byte
	if in.Username != "" {
		b, _ := json.Marshal(login{in.Username, in.Password})
		if sealed, err = s.Seal.Seal(ctx, a.GroupID, "camera", b, []byte("frigate:"+a.GroupID)); err != nil {
			return FrigateInfo{}, err
		}
	}
	at := now.Format(time.RFC3339Nano)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO camera_frigate (group_id, address, host, sealed_login, cursor, created_by, created_at, last_ok_at, fail_count)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, 0)
		ON CONFLICT (group_id) DO UPDATE SET address = excluded.address, host = excluded.host, sealed_login = excluded.sealed_login,
		cursor = excluded.cursor, last_ok_at = excluded.last_ok_at, last_fail_at = NULL, fail_count = 0`,
		a.GroupID, base, host, sealed, epoch(now), me, at, at); err != nil {
		return FrigateInfo{}, err
	}
	s.forgetToken(a.GroupID)
	return s.Frigate(ctx, a)
}

// Frigate shows an admin how Frigate stands.
func (s *Service) Frigate(ctx context.Context, a records.Actor) (FrigateInfo, error) {
	if !s.isAdmin(ctx, a) {
		return FrigateInfo{}, ErrNotAllowed
	}
	var host string
	var ok, fail sql.NullString
	var fails int
	err := s.DB.QueryRowContext(ctx, `SELECT host, last_ok_at, last_fail_at, fail_count FROM camera_frigate WHERE group_id = ?`, a.GroupID).Scan(&host, &ok, &fail, &fails)
	if errors.Is(err, sql.ErrNoRows) {
		return FrigateInfo{Mappings: []Mapping{}}, nil
	}
	if err != nil {
		return FrigateInfo{}, err
	}
	info := FrigateInfo{Connected: true, Host: host, Mappings: []Mapping{}}
	st, at := status(ok.String, fail.String)
	info.Status, info.CheckedAt = st, at
	if fails > 0 { // failing since the last good answer, whatever the clocks say
		if t, err := time.Parse(time.RFC3339Nano, fail.String); err == nil {
			info.Status, info.CheckedAt = StatusOffline, &t
		}
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT camera_id, frigate_name FROM camera_frigate_map WHERE group_id = ? ORDER BY frigate_name`, a.GroupID)
	if err != nil {
		return FrigateInfo{}, err
	}
	defer rows.Close()
	for rows.Next() {
		var m Mapping
		if err := rows.Scan(&m.CameraID, &m.FrigateName); err != nil {
			return FrigateInfo{}, err
		}
		info.Mappings = append(info.Mappings, m)
	}
	return info, rows.Err()
}

// RemoveFrigate disconnects Frigate and forgets the matches and the sealed login.
func (s *Service) RemoveFrigate(ctx context.Context, a records.Actor) error {
	if !s.isAdmin(ctx, a) {
		return ErrNotAllowed
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM camera_frigate_map WHERE group_id = ?`, a.GroupID); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM camera_frigate WHERE group_id = ?`, a.GroupID); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return err
	}
	s.forgetToken(a.GroupID)
	return nil
}

// MapCamera says which camera in Frigate a FamLogic camera is; an empty name clears the match.
func (s *Service) MapCamera(ctx context.Context, a records.Actor, cameraID, frigateName string) error {
	if !s.isAdmin(ctx, a) {
		return ErrNotAllowed
	}
	if err := s.cameraInGroup(ctx, a.GroupID, cameraID); err != nil {
		return err
	}
	frigateName = strings.TrimSpace(frigateName)
	if frigateName == "" {
		_, err := s.DB.ExecContext(ctx, `DELETE FROM camera_frigate_map WHERE camera_id = ?`, cameraID)
		return err
	}
	if !frigateNamePattern.MatchString(frigateName) {
		return fmt.Errorf("%w: a Frigate camera name is letters, digits, dots, dashes and underscores", ErrBad)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM camera_frigate WHERE group_id = ?`, a.GroupID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrFrigateOff
	}
	var other string
	err := s.DB.QueryRowContext(ctx, `SELECT camera_id FROM camera_frigate_map WHERE group_id = ? AND frigate_name = ? AND camera_id <> ?`, a.GroupID, frigateName, cameraID).Scan(&other)
	if err == nil {
		return fmt.Errorf("%w: another camera already uses that Frigate name", ErrBad)
	}
	if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO camera_frigate_map (camera_id, group_id, frigate_name) VALUES (?, ?, ?)
		ON CONFLICT (camera_id) DO UPDATE SET frigate_name = excluded.frigate_name`, cameraID, a.GroupID, frigateName)
	return err
}

func parseLabels(raw string) []string {
	out := []string{}
	for _, l := range strings.Split(raw, ",") {
		if l = strings.TrimSpace(l); l != "" {
			out = append(out, l)
		}
	}
	return out
}

// AlertPrefs returns the person's choice; until they choose, alerts are on for people.
func (s *Service) AlertPrefs(ctx context.Context, a records.Actor) (AlertPrefs, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return AlertPrefs{}, err
	}
	var on int
	var labels string
	err = s.DB.QueryRowContext(ctx, `SELECT enabled, labels FROM camera_alert_prefs WHERE membership_id = ?`, me).Scan(&on, &labels)
	if errors.Is(err, sql.ErrNoRows) {
		return AlertPrefs{Enabled: true, Labels: parseLabels(DefaultLabels)}, nil
	}
	if err != nil {
		return AlertPrefs{}, err
	}
	return AlertPrefs{Enabled: on == 1, Labels: parseLabels(labels)}, nil
}

// SetAlertPrefs saves the person's choice. It changes only their own alerts.
func (s *Service) SetAlertPrefs(ctx context.Context, a records.Actor, p AlertPrefs) (AlertPrefs, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return AlertPrefs{}, err
	}
	seen := map[string]bool{}
	clean := []string{}
	for _, l := range p.Labels {
		l = strings.ToLower(strings.TrimSpace(l))
		if !labelPattern.MatchString(l) {
			return AlertPrefs{}, fmt.Errorf("%w: a kind of object is lowercase letters, digits and underscores", ErrBad)
		}
		if !seen[l] {
			seen[l] = true
			clean = append(clean, l)
		}
	}
	if len(clean) > MaxLabels {
		return AlertPrefs{}, fmt.Errorf("%w: pick at most %d kinds of object", ErrBad, MaxLabels)
	}
	sort.Strings(clean)
	on := 0
	if p.Enabled {
		on = 1
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO camera_alert_prefs (membership_id, enabled, labels, updated_at) VALUES (?, ?, ?, ?)
		ON CONFLICT (membership_id) DO UPDATE SET enabled = excluded.enabled, labels = excluded.labels, updated_at = excluded.updated_at`,
		me, on, strings.Join(clean, ","), s.now().UTC().Format(time.RFC3339Nano)); err != nil {
		return AlertPrefs{}, err
	}
	return AlertPrefs{Enabled: p.Enabled, Labels: clean}, nil
}

func (s *Service) forgetToken(group string) {
	s.fr.mu.Lock()
	delete(s.fr.tokens, group)
	s.fr.mu.Unlock()
}

// askFrigate asks Frigate for events after a time. Every failure becomes ErrUnreachable so nothing Frigate
// or the network said reaches a person, a log or an error.
func (s *Service) askFrigate(ctx context.Context, group, base string, l login, names []string, after float64, limit int) ([]frigateEvent, error) {
	var held int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM instance_state WHERE key = 'outbound_hold'`).Scan(&held); err != nil || held > 0 {
		return nil, ErrUnreachable
	}
	q := url.Values{}
	q.Set("after", strconv.FormatFloat(after, 'f', 3, 64))
	q.Set("limit", strconv.Itoa(limit))
	q.Set("include_thumbnails", "0")
	if len(names) > 0 {
		q.Set("cameras", strings.Join(names, ","))
	}
	address := base + "/api/events?" + q.Encode()
	f := s.fetcher()
	for try := 0; try < 2; try++ {
		h := http.Header{"Accept": {"application/json"}, "User-Agent": {"FamLogic camera alerts"}}
		if l.User != "" {
			tok, err := s.frigateToken(ctx, f, group, base, l, try > 0)
			if err != nil {
				return nil, err
			}
			h.Set("Authorization", "Bearer "+tok)
			h.Set("Cookie", "frigate_token="+tok)
		}
		res, err := f.Do(ctx, address, h)
		if err != nil {
			if errors.Is(err, safefetch.ErrRefused) {
				return nil, ErrHostNotListed
			}
			return nil, ErrUnreachable
		}
		if res.StatusCode == http.StatusUnauthorized && l.User != "" && try == 0 {
			res.Body.Close()
			s.forgetToken(group)
			continue
		}
		if res.StatusCode != http.StatusOK {
			res.Body.Close()
			return nil, ErrUnreachable
		}
		b, err := io.ReadAll(io.LimitReader(res.Body, MaxEventsBytes+1))
		res.Body.Close()
		if err != nil || len(b) > MaxEventsBytes {
			return nil, ErrUnreachable
		}
		var ev []frigateEvent
		if json.Unmarshal(b, &ev) != nil {
			return nil, ErrUnreachable
		}
		return ev, nil
	}
	return nil, ErrUnreachable
}

// frigateToken signs in to Frigate (it issues a token as a cookie) and keeps the token for an hour.
func (s *Service) frigateToken(ctx context.Context, f *safefetch.Fetcher, group, base string, l login, fresh bool) (string, error) {
	s.fr.mu.Lock()
	t, ok := s.fr.tokens[group]
	s.fr.mu.Unlock()
	if ok && !fresh && s.now().Before(t.until) {
		return t.value, nil
	}
	body, _ := json.Marshal(map[string]string{"user": l.User, "password": l.Pass})
	res, err := f.PostJSON(ctx, base+"/api/login", http.Header{"User-Agent": {"FamLogic camera alerts"}}, body)
	if err != nil {
		if errors.Is(err, safefetch.ErrRefused) {
			return "", ErrHostNotListed
		}
		return "", ErrUnreachable
	}
	defer res.Body.Close()
	_, _ = io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode != http.StatusOK {
		return "", ErrUnreachable
	}
	for _, c := range res.Cookies() {
		if c.Name == "frigate_token" && c.Value != "" {
			s.fr.mu.Lock()
			if s.fr.tokens == nil {
				s.fr.tokens = map[string]token{}
			}
			s.fr.tokens[group] = token{c.Value, s.now().Add(time.Hour)}
			s.fr.mu.Unlock()
			return c.Value, nil
		}
	}
	return "", ErrUnreachable
}

type frigateRow struct {
	group, address string
	sealed         []byte
	cursor         float64
	fails          int
	lastFail       time.Time
}

// PollAll asks Frigate for every group that has it connected and is not waiting out a failure. One group
// failing never stops another.
func (s *Service) PollAll(ctx context.Context) error {
	rows, err := s.DB.QueryContext(ctx, `SELECT group_id, address, sealed_login, cursor, fail_count, COALESCE(last_fail_at, '') FROM camera_frigate`)
	if err != nil {
		return err
	}
	var all []frigateRow
	for rows.Next() {
		var r frigateRow
		var lf string
		if err := rows.Scan(&r.group, &r.address, &r.sealed, &r.cursor, &r.fails, &lf); err != nil {
			rows.Close()
			return err
		}
		if lf != "" {
			r.lastFail, _ = time.Parse(time.RFC3339Nano, lf)
		}
		all = append(all, r)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var first error
	for _, r := range all {
		if r.fails > 0 && s.now().Before(r.lastFail.Add(backoff(r.fails))) {
			continue
		}
		if err := s.pollGroup(ctx, r); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// backoff is how long to wait after n failures in a row: doubling from the usual wait, up to five minutes.
func backoff(n int) time.Duration {
	d := PollEvery
	for i := 0; i < n && d < MaxBackoff; i++ {
		d *= 2
	}
	if d > MaxBackoff {
		d = MaxBackoff
	}
	return d
}

func (s *Service) pollGroup(ctx context.Context, r frigateRow) error {
	maps := map[string]string{} // frigate name -> camera id
	mrows, err := s.DB.QueryContext(ctx, `SELECT camera_id, frigate_name FROM camera_frigate_map WHERE group_id = ?`, r.group)
	if err != nil {
		return err
	}
	var names []string
	for mrows.Next() {
		var id, n string
		if err := mrows.Scan(&id, &n); err != nil {
			mrows.Close()
			return err
		}
		maps[n] = id
		names = append(names, n)
	}
	mrows.Close()
	at := s.now().UTC().Format(time.RFC3339Nano)
	if len(names) == 0 { // nothing matched yet: stay quiet, but keep the cursor current so a later match never floods
		_, err := s.DB.ExecContext(ctx, `UPDATE camera_frigate SET cursor = ? WHERE group_id = ?`, epoch(s.now()), r.group)
		return err
	}
	sort.Strings(names)
	var l login
	if r.sealed != nil {
		b, err := s.Seal.Open(ctx, r.group, "camera", r.sealed, []byte("frigate:"+r.group))
		if err != nil || json.Unmarshal(b, &l) != nil {
			return s.frigateFailed(ctx, r.group, at)
		}
	}
	events, err := s.askFrigate(ctx, r.group, r.address, l, names, r.cursor, MaxEvents)
	if err != nil {
		return s.frigateFailed(ctx, r.group, at)
	}
	sort.SliceStable(events, func(i, j int) bool { return events[i].StartTime < events[j].StartTime })
	newest := r.cursor
	var first error
	for _, e := range events {
		if e.StartTime > newest {
			newest = e.StartTime
		}
		id, ok := maps[e.Camera]
		if !ok || !labelPattern.MatchString(e.Label) || e.StartTime <= r.cursor {
			continue
		}
		if epoch(s.now())-e.StartTime > StaleAfter.Seconds() {
			continue
		}
		if err := s.alert(ctx, r.group, id, e.Label); err != nil && first == nil {
			first = err
		}
	}
	if _, err := s.DB.ExecContext(ctx, `UPDATE camera_frigate SET cursor = ?, last_ok_at = ?, fail_count = 0 WHERE group_id = ?`, newest, at, r.group); err != nil {
		return err
	}
	return first
}

func (s *Service) frigateFailed(ctx context.Context, group, at string) error {
	_, err := s.DB.ExecContext(ctx, `UPDATE camera_frigate SET last_fail_at = ?, fail_count = fail_count + 1 WHERE group_id = ?`, at, group)
	return err
}

// alert tells the people who may see a camera and want this kind of object, unless this camera already alerted
// for it within the window.
func (s *Service) alert(ctx context.Context, group, cameraID, label string) error {
	if s.Notify == nil {
		return nil
	}
	now := s.now().UTC()
	var last string
	err := s.DB.QueryRowContext(ctx, `SELECT last_alert_at FROM camera_alert_seen WHERE camera_id = ? AND label = ?`, cameraID, label).Scan(&last)
	if err == nil {
		if t, perr := time.Parse(time.RFC3339Nano, last); perr == nil && now.Sub(t) < AlertWindow {
			return nil
		}
	} else if !errors.Is(err, sql.ErrNoRows) {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO camera_alert_seen (camera_id, label, last_alert_at) VALUES (?, ?, ?)
		ON CONFLICT (camera_id, label) DO UPDATE SET last_alert_at = excluded.last_alert_at`, cameraID, label, now.Format(time.RFC3339Nano)); err != nil {
		return err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT m.account_id, COALESCE(p.enabled, 1), COALESCE(p.labels, ?)
		FROM camera_grants g JOIN memberships m ON m.id = g.membership_id
		LEFT JOIN camera_alert_prefs p ON p.membership_id = g.membership_id
		WHERE g.camera_id = ? AND m.group_id = ? AND m.removed_at IS NULL`, DefaultLabels, cameraID, group)
	if err != nil {
		return err
	}
	var send []string
	for rows.Next() {
		var acc, labels string
		var on int
		if err := rows.Scan(&acc, &on, &labels); err != nil {
			rows.Close()
			return err
		}
		if on != 1 {
			continue
		}
		for _, l := range parseLabels(labels) {
			if l == label {
				send = append(send, acc)
				break
			}
		}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	var first error
	for _, acc := range send {
		if _, _, err := s.Notify.Notify(ctx, notify.Notice{GroupID: group, AccountID: acc, Category: Area, RecordRef: cameraID, Priority: notify.Normal}); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Loop polls until the context ends.
func (s *Service) Loop(ctx context.Context, every time.Duration, report func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if err := s.PollAll(ctx); err != nil && report != nil {
				report(err)
			}
		}
	}
}
