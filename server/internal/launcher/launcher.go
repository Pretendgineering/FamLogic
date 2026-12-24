package launcher

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Area is the permission area; Tool the Tools catalog id for screen time.
const (
	Area = "launcher"
	Tool = "screentime"
)

// Errors, safe to show.
var (
	ErrBad        = errors.New("that Launcher setting is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	ErrConflict   = errors.New("the rules changed since you opened them")
	ErrOff        = errors.New("Screen time is switched off for this group.")
)

// Device is one phone, tablet or head unit running the Launcher.
type Device struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	SubjectID string `json:"subjectId,omitempty"`
	Mode      string `json:"mode"`
	Managed   bool   `json:"managed"`
	Zone      string `json:"zone"`
	// Level is what this device can enforce: hide, launch or device.
	Level   string `json:"level"`
	CanEdit bool   `json:"canEdit"`
}

// DeviceInput registers or changes a device.
type DeviceInput struct {
	ID        string
	Name      string
	SubjectID string
	Mode      string
	Managed   bool
	Zone      string
	Level     string
}

// PolicyView is a device's rules with their version.
type PolicyView struct {
	DeviceID string `json:"deviceId"`
	Version  int64  `json:"version"`
	Policy   Policy `json:"policy"`
}

// Request is a child's ask for an app or for more time.
type Request struct {
	ID        string `json:"id"`
	DeviceID  string `json:"deviceId"`
	SubjectID string `json:"subjectId"`
	Kind      string `json:"kind"`
	App       string `json:"app,omitempty"`
	Label     string `json:"label,omitempty"`
	Minutes   int    `json:"minutes,omitempty"`
	Note      string `json:"note,omitempty"`
	CreatedAt string `json:"createdAt"`
	// Decided is empty while it waits, then approved or declined.
	Decided string `json:"decided,omitempty"`
}

// Sources reads the live facts the conditions use. A source that is not set up
// returns found false, and the condition fails closed.
type Sources interface {
	// Block returns the Timeline block the person is in; known says whether a Timeline follows them at all.
	Block(ctx context.Context, group, subject string, at time.Time) (label string, inBlock, known bool, err error)
	// Wake returns the Wake Up Clock state, or "" when none is set.
	Wake(ctx context.Context, group, subject string, at time.Time) (string, error)
	// Responsibilities lists the person's responsibilities for the local day.
	Responsibilities(ctx context.Context, group, subject string, at time.Time, loc *time.Location) ([]Resp, bool, error)
}

// Service runs the Launcher rules.
type Service struct {
	DB      *sql.DB
	Allow   records.Authorize
	Sources Sources
	Enabled func(ctx context.Context, groupID, toolID string) (bool, error)
	Clock   func() time.Time
	// Day says which kind of day a local date is for a person and who set it (a membership id). Nil means
	// no day profiles: a policy's kinds are never applied.
	Day func(ctx context.Context, groupID, subject, date string) (kind, setBy string, err error)
}

func (s *Service) now() time.Time {
	if s.Clock != nil {
		return s.Clock()
	}
	return time.Now()
}

func (s *Service) may(ctx context.Context, a records.Actor, action string) bool {
	ok, err := s.Allow(ctx, a.AccountID, a.GroupID, Area, action)
	return err == nil && ok
}

func bad(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBad, fmt.Sprintf(format, args...))
}

func (s *Service) member(ctx context.Context, a records.Actor) (string, error) {
	var id string
	err := s.DB.QueryRowContext(ctx, `SELECT id FROM memberships WHERE group_id = ? AND account_id = ? AND removed_at IS NULL`, a.GroupID, a.AccountID).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return id, err
}

func (s *Service) screenTimeOn(ctx context.Context, group string) bool {
	if s.Enabled == nil {
		return true
	}
	on, err := s.Enabled(ctx, group, Tool)
	return err == nil && on
}

// SaveDevice registers a device or changes one. Needs create_shared to register
// and edit_shared to change. A managed device needs a person, and nobody may
// manage their own.
func (s *Service) SaveDevice(ctx context.Context, a records.Actor, in DeviceInput) (Device, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Device{}, err
	}
	action := "create_shared"
	if in.ID != "" {
		action = "edit_shared"
	}
	if !s.may(ctx, a, action) {
		return Device{}, ErrNotAllowed
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len(in.Name) > 60 {
		return Device{}, bad("a name of up to 60 characters is needed")
	}
	if in.Mode != "standard" && in.Mode != "easy" && in.Mode != "car" {
		return Device{}, bad("the mode is standard, easy or car")
	}
	if in.Level != "hide" && in.Level != "launch" && in.Level != "device" {
		return Device{}, bad("the level is hide, launch or device")
	}
	if _, err := time.LoadLocation(in.Zone); err != nil || in.Zone == "" {
		return Device{}, bad("an IANA time zone such as Europe/Dublin is needed")
	}
	if in.Managed && in.SubjectID == "" {
		return Device{}, bad("a managed device belongs to a person")
	}
	if in.Managed && in.SubjectID == me {
		return Device{}, bad("you cannot manage your own device; ask another guardian")
	}
	var subject any
	if in.SubjectID != "" {
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, in.SubjectID, a.GroupID).Scan(&n); err != nil {
			return Device{}, err
		}
		if n != 1 {
			return Device{}, ErrNotFound
		}
		subject = in.SubjectID
	}
	managed := 0
	if in.Managed {
		managed = 1
	}
	if in.ID == "" {
		in.ID = ids.New("ld", s.now())
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO launcher_devices (id, group_id, name, subject_id, mode, managed, zone, level, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
			in.ID, a.GroupID, in.Name, subject, in.Mode, managed, in.Zone, in.Level, me, s.now().UTC().Format(time.RFC3339)); err != nil {
			return Device{}, err
		}
	} else {
		res, err := s.DB.ExecContext(ctx, `UPDATE launcher_devices SET name = ?, subject_id = ?, mode = ?, managed = ?, zone = ?, level = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`,
			in.Name, subject, in.Mode, managed, in.Zone, in.Level, in.ID, a.GroupID)
		if err != nil {
			return Device{}, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return Device{}, ErrNotFound
		}
	}
	return s.GetDevice(ctx, a, in.ID)
}

// GetDevice returns one device. A person sees their own; guardians (edit_shared)
// see all; a shared device is visible to everyone who may view.
func (s *Service) GetDevice(ctx context.Context, a records.Actor, id string) (Device, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Device{}, err
	}
	if !s.may(ctx, a, "view") {
		return Device{}, ErrNotAllowed
	}
	var d Device
	var managed int
	var subject, retired sql.NullString
	err = s.DB.QueryRowContext(ctx, `SELECT id, name, subject_id, mode, managed, zone, level, retired_at FROM launcher_devices WHERE id = ? AND group_id = ?`, id, a.GroupID).
		Scan(&d.ID, &d.Name, &subject, &d.Mode, &managed, &d.Zone, &d.Level, &retired)
	if errors.Is(err, sql.ErrNoRows) || retired.Valid {
		return Device{}, ErrNotFound
	}
	if err != nil {
		return Device{}, err
	}
	d.SubjectID, d.Managed = subject.String, managed == 1
	d.CanEdit = s.may(ctx, a, "edit_shared")
	if d.SubjectID != "" && d.SubjectID != me && !d.CanEdit {
		return Device{}, ErrNotFound
	}
	return d, nil
}

// ListDevices lists the devices the caller may see.
func (s *Service) ListDevices(ctx context.Context, a records.Actor) ([]Device, error) {
	if _, err := s.member(ctx, a); err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM launcher_devices WHERE group_id = ? AND retired_at IS NULL ORDER BY created_at, id`, a.GroupID)
	if err != nil {
		return nil, err
	}
	var idl []string
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return nil, err
		}
		idl = append(idl, id)
	}
	rows.Close()
	out := []Device{}
	for _, id := range idl {
		d, err := s.GetDevice(ctx, a, id)
		if errors.Is(err, ErrNotFound) {
			continue
		}
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, nil
}

// RetireDevice removes a device. Needs edit_shared.
func (s *Service) RetireDevice(ctx context.Context, a records.Actor, id string) error {
	if _, err := s.member(ctx, a); err != nil {
		return err
	}
	if !s.may(ctx, a, "edit_shared") {
		return ErrNotAllowed
	}
	res, err := s.DB.ExecContext(ctx, `UPDATE launcher_devices SET retired_at = ? WHERE id = ? AND group_id = ? AND retired_at IS NULL`, s.now().UTC().Format(time.RFC3339), id, a.GroupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n != 1 {
		return ErrNotFound
	}
	return nil
}

// DefaultPolicy is what a newly managed device starts with: everything allowed,
// nothing limited. A guardian adds rules; none is on until chosen.
func DefaultPolicy() Policy {
	return Policy{Default: AccessAllowed, Apps: []AppRule{}, School: School{Days: []int{0, 1, 2, 3, 4}, Start: 510, End: 900}, Bedtime: Bedtime{Start: 1230, End: 420}}
}

// ValidatePolicy checks a policy. Allowances need the Screen time tool.
func ValidatePolicy(p Policy, screenTime bool) error {
	if p.Default != AccessAllowed && p.Default != AccessBlocked {
		return bad("the default for other apps is allowed or blocked")
	}
	minute := func(n int) bool { return n >= 0 && n <= 1439 }
	days := func(d []int) bool {
		for _, x := range d {
			if x < 0 || x > 6 {
				return false
			}
		}
		return true
	}
	if len(p.Apps) > 300 || len(p.Essentials) > 50 {
		return bad("too many app rules")
	}
	if p.DailyMinutes < 0 || p.DailyMinutes > 1440 {
		return bad("the daily allowance is 0 to 1440 minutes")
	}
	if p.DailyMinutes > 0 && !screenTime {
		return ErrOff
	}
	if p.Bedtime.Enabled && (!minute(p.Bedtime.Start) || !minute(p.Bedtime.End) || p.Bedtime.Start == p.Bedtime.End || p.Bedtime.WindDownMinutes < 0 || p.Bedtime.WindDownMinutes > 180) {
		return bad("bedtime needs a start and a different end, and a wind-down of up to 180 minutes")
	}
	if p.School.Enabled && (!minute(p.School.Start) || !minute(p.School.End) || p.School.Start >= p.School.End || len(p.School.Days) == 0 || !days(p.School.Days)) {
		return bad("school hours need days and a start before the end")
	}
	seen := map[string]bool{}
	for _, r := range p.Apps {
		if r.App == "" || len(r.App) > 200 || seen[r.App] {
			return bad("every app rule names a different app")
		}
		seen[r.App] = true
		if r.Access != AccessAllowed && r.Access != AccessBlocked && r.Access != AccessApproval {
			return bad("an app is allowed, blocked or needs approval")
		}
		if r.Place != "" && r.Place != PlaceHome && r.Place != PlaceDrawer && r.Place != PlaceHidden {
			return bad("an app sits on Home, in the app list or hidden")
		}
		if r.DailyMinutes < 0 || r.DailyMinutes > 1440 {
			return bad("an app's daily time is 0 to 1440 minutes")
		}
		if r.DailyMinutes > 0 && !screenTime {
			return ErrOff
		}
		for _, w := range r.Windows {
			if !minute(w.Start) || !minute(w.End) || w.Start == w.End || len(w.Days) == 0 || !days(w.Days) {
				return bad("an access time needs days and a start and a different end")
			}
		}
		if r.Conditions != nil {
			if r.Conditions.Mode != "all" && r.Conditions.Mode != "any" {
				return bad("conditions are all or any")
			}
			if len(r.Conditions.Items) == 0 || len(r.Conditions.Items) > 10 {
				return bad("a condition list holds 1 to 10 conditions")
			}
			for _, c := range r.Conditions.Items {
				switch c.Kind {
				case CondTimelineBlock:
				case CondWake:
					if c.State != "up" && c.State != "nearly" && c.State != "stay" {
						return bad("the wake state is up, nearly or stay")
					}
				case CondResponsibility:
					switch c.RespKind {
					case "routine", "task", "chore", "checklist":
					default:
						return bad("a responsibility is a routine, task, chore or checklist")
					}
				default:
					return bad("unknown condition %q", c.Kind)
				}
			}
		}
	}
	return nil
}

func (s *Service) loadPolicy(ctx context.Context, deviceID string) (PolicyView, error) {
	v := PolicyView{DeviceID: deviceID, Policy: DefaultPolicy()}
	var body string
	err := s.DB.QueryRowContext(ctx, `SELECT version, body FROM launcher_policies WHERE device_id = ?`, deviceID).Scan(&v.Version, &body)
	if errors.Is(err, sql.ErrNoRows) {
		return v, nil
	}
	if err != nil {
		return v, err
	}
	if err := json.Unmarshal([]byte(body), &v.Policy); err != nil {
		return v, err
	}
	if v.Policy.Apps == nil {
		v.Policy.Apps = []AppRule{}
	}
	return v, nil
}

// GetPolicy returns a device's rules. The person it belongs to and guardians may read them. A guardian
// reads them as written, with each kind of day's rules; the person the device belongs to gets today's
// rules, with no kind named.
func (s *Service) GetPolicy(ctx context.Context, a records.Actor, deviceID string) (PolicyView, error) {
	d, err := s.GetDevice(ctx, a, deviceID)
	if err != nil {
		return PolicyView{}, err
	}
	pv, err := s.loadPolicy(ctx, deviceID)
	if err != nil {
		return pv, err
	}
	if me, err := s.member(ctx, a); err == nil && d.SubjectID == me {
		loc, _ := time.LoadLocation(d.Zone)
		pv.Policy = s.effective(ctx, a.GroupID, d.SubjectID, pv.Policy, s.now(), loc)
	}
	return pv, nil
}

// effective is the policy for today: the usual rules, or a kind of day's when the person's day has a kind the
// policy has rules for and the person who set that day may set launcher rules. Anyone else's say (the child's
// own, or someone with day-profile rights only) never changes a rule, so a looser day needs a guardian.
// Kinds are never in the result.
func (s *Service) effective(ctx context.Context, group, subject string, p Policy, at time.Time, loc *time.Location) Policy {
	date := localDay(at, loc)
	if len(p.Kinds) == 0 || s.Day == nil || subject == "" {
		return p.ForKind("", date)
	}
	kind, setBy, err := s.Day(ctx, group, subject, date)
	if err != nil || kind == "" || setBy == "" || setBy == subject {
		return p.ForKind("", date)
	}
	var account string
	if err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, setBy, group).Scan(&account); err != nil {
		return p.ForKind("", date)
	}
	if ok, err := s.Allow(ctx, account, group, Area, "edit_shared"); err != nil || !ok {
		return p.ForKind("", date)
	}
	return p.ForKind(kind, date)
}

// checkKinds validates a policy's rules for kinds of day: each kind exists in the group, appears once, and
// its replacement parts are valid as a policy's own would be.
func (s *Service) checkKinds(ctx context.Context, group string, p Policy, screenTime bool) error {
	if len(p.Kinds) > 30 {
		return bad("too many kinds of day")
	}
	seen := map[string]bool{}
	for _, k := range p.Kinds {
		if k.Kind == "" || seen[k.Kind] {
			return bad("each kind of day appears once")
		}
		seen[k.Kind] = true
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM day_profiles WHERE id = ? AND group_id = ? AND retired_at IS NULL`, k.Kind, group).Scan(&n); err != nil || n != 1 {
			return bad("that kind of day does not exist")
		}
		q := p
		q.Kinds, q.Day = nil, nil
		if k.Bedtime != nil {
			q.Bedtime = *k.Bedtime
		}
		if k.School != nil {
			q.School = *k.School
		}
		if k.DailyMinutes != nil {
			q.DailyMinutes = *k.DailyMinutes
		}
		if err := ValidatePolicy(q, screenTime); err != nil {
			return err
		}
	}
	return nil
}

// SavePolicy replaces a managed device's rules. Needs edit_shared and the
// version read. Conditions restrict only: nothing here grants a right the
// person does not already have.
func (s *Service) SavePolicy(ctx context.Context, a records.Actor, deviceID string, version int64, p Policy) (PolicyView, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return PolicyView{}, err
	}
	d, err := s.GetDevice(ctx, a, deviceID)
	if err != nil {
		return PolicyView{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return PolicyView{}, ErrNotAllowed
	}
	if !d.Managed {
		return PolicyView{}, bad("only a managed device has guardian rules")
	}
	if d.SubjectID == me {
		return PolicyView{}, bad("you cannot change the rules of your own device")
	}
	p.Day = nil // the server's own mark, never a guardian's
	if err := ValidatePolicy(p, s.screenTimeOn(ctx, a.GroupID)); err != nil {
		return PolicyView{}, err
	}
	if err := s.checkKinds(ctx, a.GroupID, p, s.screenTimeOn(ctx, a.GroupID)); err != nil {
		return PolicyView{}, err
	}
	body, _ := json.Marshal(p)
	now := s.now().UTC().Format(time.RFC3339)
	if version == 0 {
		if _, err := s.DB.ExecContext(ctx, `INSERT INTO launcher_policies (device_id, version, body, updated_by, updated_at) VALUES (?, 1, ?, ?, ?)`, deviceID, string(body), me, now); err != nil {
			return PolicyView{}, ErrConflict
		}
	} else {
		res, err := s.DB.ExecContext(ctx, `UPDATE launcher_policies SET body = ?, version = version + 1, updated_by = ?, updated_at = ? WHERE device_id = ? AND version = ?`, string(body), me, now, deviceID, version)
		if err != nil {
			return PolicyView{}, err
		}
		if n, _ := res.RowsAffected(); n != 1 {
			return PolicyView{}, ErrConflict
		}
	}
	return s.loadPolicy(ctx, deviceID)
}

// GrantInput is a guardian's decision.
type GrantInput struct {
	Kind    string
	App     string
	Minutes int
	// ForMinutes sets how long a temporary access lasts.
	ForMinutes int
	Reason     string
}

// Grant records a guardian's approval, temporary access or extra time. Needs approve.
func (s *Service) Grant(ctx context.Context, a records.Actor, deviceID string, in GrantInput) (Grant, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Grant{}, err
	}
	d, err := s.GetDevice(ctx, a, deviceID)
	if err != nil {
		return Grant{}, err
	}
	if !s.may(ctx, a, "approve") {
		return Grant{}, ErrNotAllowed
	}
	if !d.Managed || d.SubjectID == me {
		return Grant{}, bad("only another guardian can allow things on a managed device")
	}
	return s.grant(ctx, me, deviceID, in)
}

func (s *Service) grant(ctx context.Context, by, deviceID string, in GrantInput) (Grant, error) {
	g := Grant{Kind: in.Kind, App: in.App}
	until := ""
	switch in.Kind {
	case "approval":
		if in.App == "" {
			return Grant{}, bad("an approval names an app")
		}
	case "temporary":
		if in.ForMinutes < 1 || in.ForMinutes > 1440 {
			return Grant{}, bad("temporary access lasts 1 to 1440 minutes")
		}
		until = s.now().Add(time.Duration(in.ForMinutes) * time.Minute).UTC().Format(time.RFC3339)
	case "extra_time":
		if in.Minutes < 1 || in.Minutes > 480 {
			return Grant{}, bad("extra time is 1 to 480 minutes")
		}
		// Extra time belongs to the day it is given.
		var zone string
		if err := s.DB.QueryRowContext(ctx, `SELECT zone FROM launcher_devices WHERE id = ?`, deviceID).Scan(&zone); err != nil {
			return Grant{}, err
		}
		loc, _ := time.LoadLocation(zone)
		l := s.now().In(loc)
		until = time.Date(l.Year(), l.Month(), l.Day()+1, 0, 0, 0, 0, loc).UTC().Format(time.RFC3339)
		g.Minutes = in.Minutes
	default:
		return Grant{}, bad("a grant is an approval, temporary access or extra time")
	}
	g.Until = until
	reason := strings.TrimSpace(in.Reason)
	if len(reason) > 200 {
		reason = reason[:200]
	}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO launcher_grants (id, device_id, kind, app, minutes, until, reason, created_by, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		ids.New("lg", s.now()), deviceID, in.Kind, in.App, g.Minutes, until, reason, by, s.now().UTC().Format(time.RFC3339)); err != nil {
		return Grant{}, err
	}
	return g, nil
}

// Revoke ends every active approval and temporary access for an app (or all
// apps, when empty). Needs approve.
func (s *Service) Revoke(ctx context.Context, a records.Actor, deviceID, app string) error {
	if _, err := s.GetDevice(ctx, a, deviceID); err != nil {
		return err
	}
	if !s.may(ctx, a, "approve") {
		return ErrNotAllowed
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE launcher_grants SET revoked_at = ? WHERE device_id = ? AND revoked_at IS NULL AND kind != 'extra_time' AND (? = '' OR app = ?)`, s.now().UTC().Format(time.RFC3339), deviceID, app, app)
	return err
}

func (s *Service) grants(ctx context.Context, deviceID string) ([]Grant, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT kind, app, minutes, until FROM launcher_grants WHERE device_id = ? AND revoked_at IS NULL ORDER BY created_at`, deviceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Grant{}
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.Kind, &g.App, &g.Minutes, &g.Until); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// Ask is a child's request for an app or for more time. Only the device's own
// person may ask; guardians answer.
func (s *Service) Ask(ctx context.Context, a records.Actor, deviceID, kind, app, label string, minutes int, note string) (Request, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Request{}, err
	}
	d, err := s.GetDevice(ctx, a, deviceID)
	if err != nil {
		return Request{}, err
	}
	if !d.Managed || d.SubjectID != me {
		return Request{}, ErrNotAllowed
	}
	if kind != "app" && kind != "time" {
		return Request{}, bad("a request is for an app or for more time")
	}
	if kind == "app" && app == "" {
		return Request{}, bad("name the app")
	}
	if kind == "time" && (minutes < 1 || minutes > 480) {
		return Request{}, bad("ask for 1 to 480 minutes")
	}
	if len(note) > 200 || len(label) > 80 {
		return Request{}, bad("keep the note short")
	}
	var open int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM launcher_requests WHERE device_id = ? AND kind = ? AND app = ? AND decided_at = ''`, deviceID, kind, app).Scan(&open); err != nil {
		return Request{}, err
	}
	if open > 0 {
		return Request{}, bad("you already asked; a grown-up will answer")
	}
	r := Request{ID: ids.New("lr", s.now()), DeviceID: deviceID, SubjectID: me, Kind: kind, App: app, Label: label, Minutes: minutes, Note: note, CreatedAt: s.now().UTC().Format(time.RFC3339)}
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO launcher_requests (id, device_id, subject_id, kind, app, label, minutes, note, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		r.ID, r.DeviceID, r.SubjectID, r.Kind, r.App, r.Label, r.Minutes, r.Note, r.CreatedAt); err != nil {
		return Request{}, err
	}
	return r, nil
}

// Requests lists a group's requests: all of them for guardians (approve), only
// the caller's own otherwise. Open only unless all is set.
func (s *Service) Requests(ctx context.Context, a records.Actor, openOnly bool) ([]Request, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return nil, err
	}
	if !s.may(ctx, a, "view") {
		return nil, ErrNotAllowed
	}
	guardian := s.may(ctx, a, "approve")
	q := `SELECT r.id, r.device_id, r.subject_id, r.kind, r.app, r.label, r.minutes, r.note, r.created_at, r.decided_at, r.approved FROM launcher_requests r JOIN launcher_devices d ON d.id = r.device_id WHERE d.group_id = ? AND d.retired_at IS NULL`
	args := []any{a.GroupID}
	if !guardian {
		q += ` AND r.subject_id = ?`
		args = append(args, me)
	}
	if openOnly {
		q += ` AND r.decided_at = ''`
	}
	rows, err := s.DB.QueryContext(ctx, q+` ORDER BY r.created_at DESC, r.id DESC LIMIT 200`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Request{}
	for rows.Next() {
		var r Request
		var decidedAt string
		var approved int
		if err := rows.Scan(&r.ID, &r.DeviceID, &r.SubjectID, &r.Kind, &r.App, &r.Label, &r.Minutes, &r.Note, &r.CreatedAt, &decidedAt, &approved); err != nil {
			return nil, err
		}
		if decidedAt != "" {
			r.Decided = "declined"
			if approved == 1 {
				r.Decided = "approved"
			}
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// Decide answers a request. Approving an app request approves the app (a new
// installation stays a manual step, spec IDEA-245); approving a time request
// grants those minutes for today. Needs approve.
func (s *Service) Decide(ctx context.Context, a records.Actor, requestID string, approve bool) error {
	me, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	if !s.may(ctx, a, "approve") {
		return ErrNotAllowed
	}
	var deviceID, subject, kind, app string
	var minutes int
	var decided string
	err = s.DB.QueryRowContext(ctx, `SELECT r.device_id, r.subject_id, r.kind, r.app, r.minutes, r.decided_at FROM launcher_requests r JOIN launcher_devices d ON d.id = r.device_id WHERE r.id = ? AND d.group_id = ?`, requestID, a.GroupID).
		Scan(&deviceID, &subject, &kind, &app, &minutes, &decided)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if subject == me {
		return bad("another guardian has to answer your own request")
	}
	if decided != "" {
		return bad("that request was already answered")
	}
	if approve {
		in := GrantInput{Kind: "approval", App: app, Reason: "approved a request"}
		if kind == "time" {
			in = GrantInput{Kind: "extra_time", Minutes: minutes, Reason: "approved a request"}
		}
		if _, err := s.grant(ctx, me, deviceID, in); err != nil {
			return err
		}
	}
	ap := 0
	if approve {
		ap = 1
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE launcher_requests SET decided_by = ?, decided_at = ?, approved = ? WHERE id = ?`, me, s.now().UTC().Format(time.RFC3339), ap, requestID)
	return err
}

// Usage is one report from the device: minutes per app so far today.
type Usage map[string]int

func localDay(at time.Time, loc *time.Location) string { return at.In(loc).Format("2006-01-02") }

// Evaluation is the device's whole answer: global state, a decision per app, and
// the facts and rules it was worked out from, so the device can keep working
// offline until the next time it asks.
type Evaluation struct {
	Device    Device     `json:"device"`
	Policy    PolicyView `json:"policy"`
	Facts     Facts      `json:"facts"`
	Grants    []Grant    `json:"grants"`
	Global    Global     `json:"global"`
	Decisions []Decision `json:"decisions"`
	UsedTotal int        `json:"usedTotal"`
	// Used is minutes today per app, so a device can keep applying per-app allowances offline.
	Used map[string]int `json:"used"`
	At   string         `json:"at"`
	// Level repeats what the device can enforce, so every screen says it plainly.
	Level string `json:"level"`
}

func (s *Service) facts(ctx context.Context, group, subject string, at time.Time, loc *time.Location) Facts {
	var f Facts
	if s.Sources == nil || subject == "" {
		return f
	}
	if label, in, known, err := s.Sources.Block(ctx, group, subject, at); err == nil && known {
		f.TimelineKnown = true
		if in {
			f.Block = &BlockFact{Label: label}
		}
	}
	if w, err := s.Sources.Wake(ctx, group, subject, at); err == nil {
		f.Wake = w
	}
	if r, ok, err := s.Sources.Responsibilities(ctx, group, subject, at, loc); err == nil && ok {
		f.Resps, f.RespsKnown = r, true
	}
	return f
}

// Evaluate decides each of the given apps for a device and records the usage it
// reports. The device's own person or a guardian may ask (a guardian asking is
// "what does Sam see?"); usage is recorded only when the person asks.
func (s *Service) Evaluate(ctx context.Context, a records.Actor, deviceID string, apps []string, usage Usage) (Evaluation, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return Evaluation{}, err
	}
	d, err := s.GetDevice(ctx, a, deviceID)
	if err != nil {
		return Evaluation{}, err
	}
	pv, err := s.loadPolicy(ctx, deviceID)
	if err != nil {
		return Evaluation{}, err
	}
	loc, _ := time.LoadLocation(d.Zone)
	at := s.now()
	if !d.Managed {
		pv.Policy = Policy{Default: AccessAllowed, Apps: []AppRule{}}
	} else {
		pv.Policy = s.effective(ctx, a.GroupID, d.SubjectID, pv.Policy, at, loc)
	}
	day := localDay(at, loc)
	if d.SubjectID == me && len(usage) > 0 {
		for app, m := range usage {
			if app == "" || m < 0 || m > 1440 {
				continue
			}
			if _, err := s.DB.ExecContext(ctx, `INSERT INTO launcher_usage (device_id, day, app, minutes) VALUES (?, ?, ?, ?) ON CONFLICT (device_id, day, app) DO UPDATE SET minutes = MAX(minutes, excluded.minutes)`, deviceID, day, app, m); err != nil {
				return Evaluation{}, err
			}
		}
	}
	used := map[string]int{}
	total := 0
	rows, err := s.DB.QueryContext(ctx, `SELECT app, minutes FROM launcher_usage WHERE device_id = ? AND day = ?`, deviceID, day)
	if err != nil {
		return Evaluation{}, err
	}
	for rows.Next() {
		var app string
		var m int
		if err := rows.Scan(&app, &m); err != nil {
			rows.Close()
			return Evaluation{}, err
		}
		used[app] = m
		if !IsEssential(pv.Policy, app) {
			total += m
		}
	}
	rows.Close()
	grants, err := s.grants(ctx, deviceID)
	if err != nil {
		return Evaluation{}, err
	}
	var facts Facts
	if d.Managed {
		facts = s.facts(ctx, a.GroupID, d.SubjectID, at, loc)
	}
	in := Inputs{Now: at, Loc: loc, Facts: facts, Used: used, UsedTotal: total, Grants: grants}
	ev := Evaluation{Device: d, Policy: pv, Facts: facts, Grants: grants, Global: GlobalState(pv.Policy, in), UsedTotal: total, Used: used, At: at.UTC().Format(time.RFC3339), Level: d.Level, Decisions: []Decision{}}
	for _, app := range apps {
		ev.Decisions = append(ev.Decisions, Decide(pv.Policy, app, in))
	}
	return ev, nil
}
