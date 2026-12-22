// Package backupdest sends each backup to the places an admin chose (spec
// 12.11, backup destinations). A directory destination covers a second disk, a
// mounted network share and a USB drive. The archive is already sealed under
// the backup key before it leaves, so a destination never holds anything
// readable. Transfer and verification are separate outcomes, and a missing
// drive is reported as unavailable, never as a failed copy.
package backupdest

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/backup"
	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/datadir"
	"github.com/pretendgineering/famlogic/server/internal/ids"
)

// Errors a caller can show as they are.
var (
	ErrNotFound = errors.New("there is no such destination")
	ErrInvalid  = errors.New("invalid destination")
)

// Proposed defaults (spec Proposed): daily, keep fourteen.
const (
	DefaultEveryHours = 24
	DefaultKeep       = 14
)

// States of a destination after its last attempt.
const (
	StateNever          = "never"
	StateOK             = "ok"
	StateUnavailable    = "unavailable"
	StateTransferFailed = "transfer_failed"
	StateVerifyFailed   = "verify_failed"
	StateWaiting        = "waiting"
)

// Destination is one place backups are copied to.
type Destination struct {
	ID, Name, Kind, Path string
	Keep, EveryHours     int
	Enabled              bool
	CreatedAt            time.Time
	LastAttemptAt        *time.Time
	LastState            string
	LastError            string
	LastTransferAt       *time.Time
	LastTransferOK       *bool
	LastVerifyAt         *time.Time
	LastVerifyOK         *bool
	LastGoodAt           *time.Time
	LastFile             string
	// Settings that are not secret. HasSecret says a password, key or access
	// key is stored; it is never sent anywhere.
	Host, Username, HostKey, Endpoint, Region, Bucket string
	Port                                              int
	HasSecret                                         bool
}

// Input is what an admin sets.
type Input struct {
	Name       string
	Kind       string
	Path       string
	Keep       int
	EveryHours int
	Enabled    bool
	// SFTP: the server, its port, the sign-in and the folder on it (Path).
	Host, Username string
	Port           int
	// S3-compatible storage: where it is, which bucket, and an optional prefix (Path).
	Endpoint, Region, Bucket string
	// Secrets: written, never read back. Left empty on a change they are kept.
	Password, PrivateKey, AccessKeyID, SecretAccessKey string
}

// Sealer protects stored credentials at rest with the server's keys.
type Sealer interface {
	EnsureGroup(ctx context.Context, group string) error
	Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error)
	Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error)
}

const (
	sealGroup = "server"
	sealClass = "backup-destination"
)

type secretData struct {
	Password        string `json:"password,omitempty"`
	PrivateKey      string `json:"privateKey,omitempty"`
	AccessKeyID     string `json:"accessKeyId,omitempty"`
	SecretAccessKey string `json:"secretAccessKey,omitempty"`
}

type configData struct {
	Host     string `json:"host,omitempty"`
	Port     int    `json:"port,omitempty"`
	Username string `json:"username,omitempty"`
	HostKey  string `json:"hostKey,omitempty"`
	Endpoint string `json:"endpoint,omitempty"`
	Region   string `json:"region,omitempty"`
	Bucket   string `json:"bucket,omitempty"`
}

// Service manages destinations and copies backups to them.
type Service struct {
	DB     *sql.DB
	Layout datadir.Layout
	KeyDir string
	Key    crypto.Key
	// Seal protects stored credentials. Nil allows folder destinations only.
	Seal Sealer
	// HTTP is used for object storage; nil uses a client with a long timeout.
	HTTP *http.Client
	Now  func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func within(path, dir string) bool {
	rel, err := filepath.Rel(dir, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}

// validate checks an input and returns it cleaned. creating says secrets are
// required; on a change an empty secret means keep the stored one.
func (s *Service) validate(in Input, creating bool) (Input, error) {
	bad := func(format string, a ...any) (Input, error) {
		return in, fmt.Errorf("%w: "+format, append([]any{ErrInvalid}, a...)...)
	}
	in.Name = strings.TrimSpace(in.Name)
	if in.Name == "" || len([]rune(in.Name)) > 60 {
		return bad("give it a name of up to 60 characters")
	}
	if in.Kind == "" {
		in.Kind = "directory"
	}
	if in.Keep == 0 {
		in.Keep = DefaultKeep
	}
	if in.EveryHours == 0 {
		in.EveryHours = DefaultEveryHours
	}
	if in.Keep < 1 || in.Keep > 365 {
		return bad("keep between 1 and 365 backups")
	}
	if in.EveryHours < 1 || in.EveryHours > 720 {
		return bad("copy every 1 to 720 hours")
	}
	switch in.Kind {
	case "directory":
		if !filepath.IsAbs(in.Path) {
			return bad("the folder must be a full path such as /mnt/backup")
		}
		in.Path = filepath.Clean(in.Path)
		// A copy next to the data, or beside the keys, is not a copy at all.
		for _, d := range []string{s.Layout.Root, s.KeyDir} {
			if d != "" && (within(in.Path, filepath.Clean(d)) || within(filepath.Clean(d), in.Path)) {
				return bad("choose a folder on another disk, not inside the data or key folders")
			}
		}
	case "sftp":
		if s.Seal == nil {
			return bad("stored credentials are not available on this server")
		}
		in.Host = strings.TrimSpace(in.Host)
		if in.Host == "" || strings.ContainsAny(in.Host, " /@") {
			return bad("give the server's name or address, such as nas.local")
		}
		if in.Port == 0 {
			in.Port = 22
		}
		if in.Port < 1 || in.Port > 65535 {
			return bad("the port must be from 1 to 65535")
		}
		in.Username = strings.TrimSpace(in.Username)
		if in.Username == "" {
			return bad("give the user name to sign in with")
		}
		if strings.TrimSpace(in.Path) == "" || strings.Contains(in.Path, "\x00") {
			return bad("give the folder on the server, such as /backups/famlogic")
		}
		in.Path = path.Clean(in.Path)
		if creating && in.Password == "" && in.PrivateKey == "" {
			return bad("give a password or a private key")
		}
	case "s3":
		if s.Seal == nil {
			return bad("stored credentials are not available on this server")
		}
		u, err := url.Parse(strings.TrimSpace(in.Endpoint))
		if err != nil || u.Host == "" || (u.Path != "" && u.Path != "/") || u.RawQuery != "" {
			return bad("give the service address with no path, such as https://s3.example.test")
		}
		if u.Scheme != "https" && !(u.Scheme == "http" && privateHost(u.Hostname())) {
			return bad("the address must start with https://. Plain http is accepted only for a server on your own network")
		}
		in.Endpoint = u.Scheme + "://" + u.Host
		in.Bucket = strings.TrimSpace(in.Bucket)
		if in.Bucket == "" || strings.ContainsAny(in.Bucket, " /") {
			return bad("give the bucket name")
		}
		if in.Region = strings.TrimSpace(in.Region); in.Region == "" {
			in.Region = "us-east-1"
		}
		in.Path = strings.Trim(strings.TrimSpace(in.Path), "/")
		if creating && (in.AccessKeyID == "" || in.SecretAccessKey == "") {
			return bad("give the access key ID and the secret access key")
		}
		if (in.AccessKeyID == "") != (in.SecretAccessKey == "") {
			return bad("change the access key ID and the secret access key together")
		}
	default:
		return bad("this kind of destination is not available")
	}
	return in, nil
}

// privateHost is true for an address on the person's own network: a loopback
// or private IP, or a name with no dots (such as "minio" or "nas").
func privateHost(h string) bool {
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast()
	}
	return !strings.Contains(h, ".") || strings.HasSuffix(h, ".local") || strings.HasSuffix(h, ".lan")
}

const cols = `id, name, kind, path, keep, every_hours, enabled, created_at, last_attempt_at, last_state, last_error, last_transfer_at, last_transfer_ok, last_verify_at, last_verify_ok, last_good_at, last_file, config, secret`

type scanner interface{ Scan(...any) error }

func scan(r scanner) (Destination, error) {
	var d Destination
	var en int
	var created string
	var att, tat, vat, gat sql.NullString
	var tok, vok sql.NullBool
	var cfgJSON string
	var sec []byte
	if err := r.Scan(&d.ID, &d.Name, &d.Kind, &d.Path, &d.Keep, &d.EveryHours, &en, &created, &att, &d.LastState, &d.LastError, &tat, &tok, &vat, &vok, &gat, &d.LastFile, &cfgJSON, &sec); err != nil {
		return d, err
	}
	d.Enabled = en == 1
	d.CreatedAt, _ = time.Parse(time.RFC3339Nano, created)
	tp := func(n sql.NullString) *time.Time {
		if !n.Valid {
			return nil
		}
		t, err := time.Parse(time.RFC3339Nano, n.String)
		if err != nil {
			return nil
		}
		return &t
	}
	bp := func(n sql.NullBool) *bool {
		if !n.Valid {
			return nil
		}
		return &n.Bool
	}
	d.LastAttemptAt, d.LastTransferAt, d.LastVerifyAt, d.LastGoodAt = tp(att), tp(tat), tp(vat), tp(gat)
	d.LastTransferOK, d.LastVerifyOK = bp(tok), bp(vok)
	var c configData
	_ = json.Unmarshal([]byte(cfgJSON), &c)
	d.Host, d.Port, d.Username, d.HostKey, d.Endpoint, d.Region, d.Bucket = c.Host, c.Port, c.Username, c.HostKey, c.Endpoint, c.Region, c.Bucket
	d.HasSecret = len(sec) > 0
	return d, nil
}

// List returns the destinations, oldest first.
func (s *Service) List(ctx context.Context) ([]Destination, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT `+cols+` FROM backup_destinations ORDER BY created_at, id`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Destination
	for rows.Next() {
		d, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (s *Service) get(ctx context.Context, id string) (Destination, error) {
	d, err := scan(s.DB.QueryRowContext(ctx, `SELECT `+cols+` FROM backup_destinations WHERE id = ?`, id))
	if errors.Is(err, sql.ErrNoRows) {
		return d, ErrNotFound
	}
	return d, err
}

// seal packs credentials into the sealed column value, or nil for none.
func (s *Service) seal(ctx context.Context, id string, sec secretData) ([]byte, error) {
	if sec == (secretData{}) {
		return nil, nil
	}
	if err := s.Seal.EnsureGroup(ctx, sealGroup); err != nil {
		return nil, err
	}
	b, _ := json.Marshal(sec)
	return s.Seal.Seal(ctx, sealGroup, sealClass, b, []byte(id))
}

func (s *Service) openSecret(ctx context.Context, id string) (secretData, error) {
	var sealed []byte
	if err := s.DB.QueryRowContext(ctx, `SELECT secret FROM backup_destinations WHERE id = ?`, id).Scan(&sealed); err != nil {
		return secretData{}, err
	}
	var sec secretData
	if len(sealed) == 0 {
		return sec, nil
	}
	if s.Seal == nil {
		return sec, errors.New("stored credentials are not available on this server")
	}
	b, err := s.Seal.Open(ctx, sealGroup, sealClass, sealed, []byte(id))
	if err != nil {
		return sec, errors.New("the stored credentials could not be opened with this server's keys")
	}
	return sec, json.Unmarshal(b, &sec)
}

func configOf(in Input, hostKey string) string {
	b, _ := json.Marshal(configData{Host: in.Host, Port: in.Port, Username: in.Username, HostKey: hostKey, Endpoint: in.Endpoint, Region: in.Region, Bucket: in.Bucket})
	return string(b)
}

// Create adds a destination. A folder is not created: a missing drive must
// stay missing. An SFTP server is contacted once, here, to record its host key
// (and to prove the sign-in works); every later connection must match it.
func (s *Service) Create(ctx context.Context, actor string, in Input) (Destination, error) {
	in, err := s.validate(in, true)
	if err != nil {
		return Destination{}, err
	}
	now := s.now()
	id := ids.New("bkd", now)
	sec := secretData{Password: in.Password, PrivateKey: in.PrivateKey, AccessKeyID: in.AccessKeyID, SecretAccessKey: in.SecretAccessKey}
	hostKey := ""
	if in.Kind == "sftp" {
		t, seen, err := dialSFTP(ctx, sftpConfig{Host: in.Host, Port: in.Port, Username: in.Username, Dir: in.Path}, sec)
		if err != nil {
			return Destination{}, fmt.Errorf("%w: %s", ErrInvalid, err)
		}
		t.Close()
		hostKey = seen
	}
	sealed, err := s.seal(ctx, id, sec)
	if err != nil {
		return Destination{}, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO backup_destinations (id, name, kind, path, keep, every_hours, enabled, created_at, created_by, config, secret) VALUES (?,?,?,?,?,?,?,?,?,?,?)`,
		id, in.Name, in.Kind, in.Path, in.Keep, in.EveryHours, b2i(in.Enabled), now.UTC().Format(time.RFC3339Nano), actor, configOf(in, hostKey), sealed)
	if err != nil {
		return Destination{}, err
	}
	return s.get(ctx, id)
}

// Update changes a destination's settings. The kind and an SFTP host key never
// change here; to point at a rebuilt server, forget the destination and add it
// again.
func (s *Service) Update(ctx context.Context, id string, in Input) (Destination, error) {
	cur, err := s.get(ctx, id)
	if err != nil {
		return Destination{}, err
	}
	in.Kind = cur.Kind
	in, err = s.validate(in, false)
	if err != nil {
		return Destination{}, err
	}
	hostKey := cur.HostKey
	if cur.Kind == "sftp" && (in.Host != cur.Host || in.Port != cur.Port) {
		return Destination{}, fmt.Errorf("%w: to move to another server, forget this destination and add it again", ErrInvalid)
	}
	sealed := any(nil)
	if in.Password != "" || in.PrivateKey != "" || in.AccessKeyID != "" {
		old, err := s.openSecret(ctx, id)
		if err != nil {
			return Destination{}, err
		}
		if in.Password != "" || in.PrivateKey != "" {
			old.Password, old.PrivateKey = in.Password, in.PrivateKey
		}
		if in.AccessKeyID != "" {
			old.AccessKeyID, old.SecretAccessKey = in.AccessKeyID, in.SecretAccessKey
		}
		b, err := s.seal(ctx, id, old)
		if err != nil {
			return Destination{}, err
		}
		sealed = b
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE backup_destinations SET name=?, path=?, keep=?, every_hours=?, enabled=?, config=?, secret=COALESCE(?, secret) WHERE id=?`,
		in.Name, in.Path, in.Keep, in.EveryHours, b2i(in.Enabled), configOf(in, hostKey), sealed, id)
	if err != nil {
		return Destination{}, err
	}
	return s.get(ctx, id)
}

// Delete forgets a destination. It never deletes the backups already there.
func (s *Service) Delete(ctx context.Context, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM backup_destinations WHERE id = ?`, id)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}

// target builds the place a destination points at.
func (s *Service) target(ctx context.Context, d Destination) (Target, error) {
	switch d.Kind {
	case "directory":
		return dirTarget{dir: d.Path}, nil
	case "sftp":
		sec, err := s.openSecret(ctx, d.ID)
		if err != nil {
			return nil, err
		}
		t, _, err := dialSFTP(ctx, sftpConfig{Host: d.Host, Port: d.Port, Username: d.Username, HostKey: d.HostKey, Dir: d.Path}, sec)
		if err != nil {
			return nil, err
		}
		return t, nil
	case "s3":
		sec, err := s.openSecret(ctx, d.ID)
		if err != nil {
			return nil, err
		}
		prefix := d.Path
		if prefix != "" {
			prefix += "/"
		}
		c := s.HTTP
		if c == nil {
			c = &http.Client{Timeout: 6 * time.Hour}
		}
		return &s3Target{cfg: s3Config{Endpoint: d.Endpoint, Region: d.Region, Bucket: d.Bucket, Prefix: prefix}, secret: sec, http: c, now: s.now}, nil
	}
	return nil, fmt.Errorf("this kind of destination (%s) is not available", d.Kind)
}

// Problem is a plain sentence about a destination that needs attention, or "".
func (d Destination) Problem(now time.Time) string {
	if !d.Enabled {
		return ""
	}
	switch d.LastState {
	case StateUnavailable:
		return d.Name + ": " + d.LastError
	case StateTransferFailed:
		return d.Name + ": the last copy did not arrive. " + d.LastError
	case StateVerifyFailed:
		return d.Name + ": the last copy arrived but could not be opened. " + d.LastError
	}
	if d.LastGoodAt == nil {
		if d.LastState == StateWaiting {
			return d.Name + ": waiting for the first backup to copy."
		}
		return ""
	}
	if now.Sub(*d.LastGoodAt) > time.Duration(2*d.EveryHours)*time.Hour+time.Hour {
		return fmt.Sprintf("%s: the last good copy is %d days old.", d.Name, int(now.Sub(*d.LastGoodAt).Hours()/24))
	}
	return ""
}

// RunDue copies to every enabled destination whose turn has come.
func (s *Service) RunDue(ctx context.Context) error {
	ds, err := s.List(ctx)
	if err != nil {
		return err
	}
	var first error
	now := s.now()
	for _, d := range ds {
		if !d.Enabled {
			continue
		}
		if d.LastAttemptAt != nil && now.Sub(*d.LastAttemptAt) < time.Duration(d.EveryHours)*time.Hour {
			continue
		}
		if _, err := s.Run(ctx, d.ID); err != nil && first == nil {
			first = err
		}
	}
	return first
}

// Run copies the newest backup to one destination now and records what
// happened. A copy that did not work is recorded, not returned as an error;
// only a database failure is.
func (s *Service) Run(ctx context.Context, id string) (Destination, error) {
	d, err := s.get(ctx, id)
	if err != nil {
		return d, err
	}
	state, transfer, verify, file, msg := s.copyNewest(ctx, d)
	now := s.now().UTC().Format(time.RFC3339Nano)
	var transferAt, verifyAt any
	if transfer != nil {
		transferAt = now
	}
	if verify != nil {
		verifyAt = now
	}
	var good any
	if state == StateOK {
		good = now
	}
	_, err = s.DB.ExecContext(ctx, `UPDATE backup_destinations SET last_attempt_at=?, last_state=?, last_error=?,
		last_transfer_at=COALESCE(?, last_transfer_at), last_transfer_ok=COALESCE(?, last_transfer_ok),
		last_verify_at=COALESCE(?, last_verify_at), last_verify_ok=COALESCE(?, last_verify_ok),
		last_good_at=COALESCE(?, last_good_at), last_file=CASE WHEN ? <> '' THEN ? ELSE last_file END WHERE id=?`,
		now, state, msg, transferAt, nb(transfer), verifyAt, nb(verify), good, file, file, id)
	if err != nil {
		return d, err
	}
	return s.get(ctx, id)
}

func nb(b *bool) any {
	if b == nil {
		return nil
	}
	return b2i(*b)
}

func bptr(b bool) *bool { return &b }

func (s *Service) copyNewest(ctx context.Context, d Destination) (state string, transfer, verify *bool, file, msg string) {
	files, err := backup.List(s.Layout.Backups)
	if err != nil {
		return StateTransferFailed, bptr(false), nil, "", "the local backups could not be read: " + err.Error()
	}
	if len(files) == 0 {
		return StateWaiting, nil, nil, "", ""
	}
	src := files[len(files)-1]
	t, err := s.target(ctx, d)
	if err != nil {
		return StateUnavailable, nil, nil, "", err.Error()
	}
	defer t.Close()
	if ok, why := t.Available(ctx); !ok {
		return StateUnavailable, nil, nil, "", why
	}
	name := filepath.Base(src)
	if names, err := t.Names(ctx); err == nil {
		for _, n := range names {
			if n == name {
				// Already there from an earlier attempt: check it rather than send it again.
				if verr := verifyRemote(ctx, t, name, s.Key); verr == nil {
					pruneTarget(ctx, t, d.Keep)
					return StateOK, bptr(true), bptr(true), name, ""
				}
				_ = t.Remove(ctx, name)
			}
		}
	}
	if err := t.Put(ctx, name, src); err != nil {
		return StateTransferFailed, bptr(false), nil, "", err.Error()
	}
	if verr := verifyRemote(ctx, t, name, s.Key); verr != nil {
		_ = t.Remove(ctx, name)
		return StateVerifyFailed, bptr(true), bptr(false), name, verr.Error()
	}
	pruneTarget(ctx, t, d.Keep)
	return StateOK, bptr(true), bptr(true), name, ""
}

func verifyRemote(ctx context.Context, t Target, name string, key crypto.Key) error {
	r, err := t.Open(ctx, name)
	if err != nil {
		return err
	}
	defer r.Close()
	return backup.Verify(ctx, r, key)
}

// copyAtomic copies src to dst through a partial file, so a copy that is
// interrupted never looks like a finished backup.
func copyAtomic(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	tmp := dst + ".partial"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Sync(); err != nil {
		out.Close()
		os.Remove(tmp)
		return err
	}
	if err := out.Close(); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, dst)
}

// Loop runs due copies at start and then every ten minutes, until ctx ends.
func (s *Service) Loop(ctx context.Context, report func(error)) {
	t := time.NewTicker(10 * time.Minute)
	defer t.Stop()
	for {
		if err := s.RunDue(ctx); err != nil && ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// Problems lists the destinations that need attention, in plain sentences.
func (s *Service) Problems(ctx context.Context) []string {
	ds, err := s.List(ctx)
	if err != nil {
		return nil
	}
	var out []string
	now := s.now()
	for _, d := range ds {
		if p := d.Problem(now); p != "" {
			out = append(out, p)
		}
	}
	return out
}
