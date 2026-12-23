// Package webhooks tells an outside address that something happened, for the owner of an
// agent credential (S30, Proposed). It is off until a server admin lists a destination host.
// A message carries ids and the kind of event only, never contents, so the destination learns
// when something happened and which kind, and nothing more. Each message is signed so the
// receiver can tell it came from this server, and each delivery asks again whether the
// credential is still active and whether its maker may still see the thing it is about.
package webhooks

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
)

var (
	ErrBad           = errors.New("that webhook cannot be made")
	ErrNotFound      = errors.New("no such webhook")
	ErrHostNotListed = errors.New("a server admin has not listed that address yet")
)

// Kinds are the events a webhook can ask for. Each stands for something the credential could
// already read with its own grant.
var Kinds = []string{"task.completed", "task.created"}

const (
	maxPerCredential = 5
	maxHosts         = 50
	// How long to wait after each failed try. After the last one the webhook is paused.
	pauseReason = "too many failed deliveries"
)

var retryAfter = []time.Duration{time.Minute, 10 * time.Minute, time.Hour, 6 * time.Hour, 16 * time.Hour}

var hostPattern = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]*[a-z0-9])?(\.[a-z0-9]([a-z0-9-]*[a-z0-9])?)*$`)

// Gate answers, at delivery time, the questions that must still be true.
type Gate interface {
	// Active says whether the credential is live and its maker still holds area/action.
	Active(ctx context.Context, credentialID, area, action string) (bool, error)
	// Visible says whether the maker may see the record the event is about.
	Visible(ctx context.Context, accountID, groupID, recordID string) (bool, error)
}

// Sealer keeps a subscription's signing secret encrypted at rest.
type Sealer interface {
	Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error)
	Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error)
}

// Service holds the subscriptions, the allow-list and the delivery queue.
type Service struct {
	DB   *sql.DB
	Seal Sealer
	Gate Gate
	Now  func() time.Time
	// Fetch is for tests; nil builds a fetcher that follows the address rules.
	Fetch func(plainHTTP bool) *safefetch.Fetcher
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

func stamp(t time.Time) string { return t.UTC().Format(time.RFC3339) }

// ---- the server admin's allow-list ----

// CleanHost turns what an admin typed into a host name or address to list.
func CleanHost(raw string) (string, error) {
	h := strings.TrimSuffix(strings.ToLower(strings.TrimSpace(raw)), ".")
	if a, err := netip.ParseAddr(strings.Trim(h, "[]")); err == nil {
		return a.Unmap().String(), nil
	}
	if !hostPattern.MatchString(h) || len(h) > 253 {
		return "", fmt.Errorf("%w: list a host name or address only, with no port, path or password", ErrBad)
	}
	return h, nil
}

func (s *Service) listed(host string) bool {
	var n int
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM webhook_allow WHERE host = ?`, host).Scan(&n); err != nil {
		return false
	}
	return n > 0
}

// Hosts lists the addresses the admin has allowed.
func (s *Service) Hosts(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT host FROM webhook_allow ORDER BY host`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var h string
		if err := rows.Scan(&h); err != nil {
			return nil, err
		}
		out = append(out, h)
	}
	return out, rows.Err()
}

// AllowHost lists an address so webhooks may be sent to it.
func (s *Service) AllowHost(ctx context.Context, byAccount, raw string) (string, error) {
	h, err := CleanHost(raw)
	if err != nil {
		return "", err
	}
	cur, err := s.Hosts(ctx)
	if err != nil {
		return "", err
	}
	if len(cur) >= maxHosts {
		return "", fmt.Errorf("%w: at most %d addresses can be listed", ErrBad, maxHosts)
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO webhook_allow (host, added_by, added_at) VALUES (?, ?, ?) ON CONFLICT(host) DO NOTHING`, h, byAccount, stamp(s.now()))
	return h, err
}

// RemoveHost takes an address off the list and pauses every webhook that pointed at it.
func (s *Service) RemoveHost(ctx context.Context, host string) error {
	h, err := CleanHost(host)
	if err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM webhook_allow WHERE host = ?`, h); err != nil {
		return err
	}
	rows, err := tx.QueryContext(ctx, `SELECT id, url FROM webhook_subscriptions WHERE paused_at IS NULL`)
	if err != nil {
		return err
	}
	var stop []string
	for rows.Next() {
		var id, raw string
		if err := rows.Scan(&id, &raw); err != nil {
			rows.Close()
			return err
		}
		if u, err := url.Parse(raw); err == nil && strings.EqualFold(u.Hostname(), h) {
			stop = append(stop, id)
		}
	}
	rows.Close()
	for _, id := range stop {
		if _, err := tx.ExecContext(ctx, `UPDATE webhook_subscriptions SET paused_at = ?, paused_why = ? WHERE id = ?`, stamp(s.now()), "the address was taken off the list", id); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ---- subscriptions ----

// Subscription is what an owner sees. The secret is never part of it after creation.
type Subscription struct {
	ID           string
	CredentialID string
	URL          string
	Kinds        []string
	CreatedAt    string
	Paused       bool
	PausedWhy    string
	LastAt       string
	LastResult   string
}

// CheckURL says whether an address may be used for a webhook: https, or plain http only for a
// host the admin has listed (which delivery then insists is on the home network); never a
// password in the link; and the host must be on the admin's list.
func (s *Service) CheckURL(raw string) (*url.URL, error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || u.Host == "" || u.User != nil || len(raw) > 500 || u.Fragment != "" {
		return nil, fmt.Errorf("%w: use a full link that starts with https://", ErrBad)
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return nil, fmt.Errorf("%w: use a full link that starts with https://", ErrBad)
	}
	if !s.listed(strings.ToLower(u.Hostname())) {
		return nil, ErrHostNotListed
	}
	return u, nil
}

func cleanKinds(in []string) ([]string, error) {
	if len(in) == 0 {
		return nil, fmt.Errorf("%w: choose at least one kind of event", ErrBad)
	}
	seen := map[string]bool{}
	out := []string{}
	for _, k := range in {
		ok := false
		for _, a := range Kinds {
			ok = ok || a == k
		}
		if !ok {
			return nil, fmt.Errorf("%w: %q is not a kind of event", ErrBad, k)
		}
		if !seen[k] {
			seen[k] = true
			out = append(out, k)
		}
	}
	return out, nil
}

// Create makes a subscription for a credential its owner holds and returns the signing
// secret once. The credential must be live now and hold the right to read tasks.
func (s *Service) Create(ctx context.Context, accountID, credentialID, rawURL string, kinds []string) (Subscription, string, error) {
	ks, err := cleanKinds(kinds)
	if err != nil {
		return Subscription{}, "", err
	}
	u, err := s.CheckURL(rawURL)
	if err != nil {
		return Subscription{}, "", err
	}
	var owner, group string
	if err := s.DB.QueryRowContext(ctx, `SELECT account_id, group_id FROM agent_credentials WHERE id = ?`, credentialID).Scan(&owner, &group); err != nil || owner != accountID {
		return Subscription{}, "", ErrNotFound
	}
	if ok, err := s.Gate.Active(ctx, credentialID, "tasks", "view"); err != nil {
		return Subscription{}, "", err
	} else if !ok {
		return Subscription{}, "", fmt.Errorf("%w: that credential is not allowed to read tasks right now", ErrBad)
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM webhook_subscriptions WHERE credential_id = ?`, credentialID).Scan(&n); err != nil {
		return Subscription{}, "", err
	}
	if n >= maxPerCredential {
		return Subscription{}, "", fmt.Errorf("%w: a credential can have up to %d webhooks", ErrBad, maxPerCredential)
	}
	buf := make([]byte, 32)
	if _, err := rand.Read(buf); err != nil {
		return Subscription{}, "", err
	}
	secret := "whs_" + hex.EncodeToString(buf)
	now := s.now()
	id := ids.New("whk", now)
	sealed, err := s.Seal.Seal(ctx, group, "webhook", []byte(secret), []byte(id))
	if err != nil {
		return Subscription{}, "", err
	}
	kj, _ := json.Marshal(ks)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO webhook_subscriptions (id, credential_id, account_id, group_id, url, secret_sealed, kinds, created_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)`,
		id, credentialID, accountID, group, u.String(), sealed, string(kj), stamp(now)); err != nil {
		return Subscription{}, "", err
	}
	return Subscription{ID: id, CredentialID: credentialID, URL: u.String(), Kinds: ks, CreatedAt: stamp(now)}, secret, nil
}

// List shows an owner's webhooks for one credential.
func (s *Service) List(ctx context.Context, accountID, credentialID string) ([]Subscription, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, credential_id, url, kinds, created_at, paused_at, paused_why, last_at, last_result
		FROM webhook_subscriptions WHERE account_id = ? AND credential_id = ? ORDER BY created_at, id`, accountID, credentialID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Subscription{}
	for rows.Next() {
		var x Subscription
		var kj string
		var paused, last sql.NullString
		if err := rows.Scan(&x.ID, &x.CredentialID, &x.URL, &kj, &x.CreatedAt, &paused, &x.PausedWhy, &last, &x.LastResult); err != nil {
			return nil, err
		}
		_ = json.Unmarshal([]byte(kj), &x.Kinds)
		x.Paused = paused.Valid
		x.LastAt = last.String
		out = append(out, x)
	}
	return out, rows.Err()
}

func (s *Service) mine(ctx context.Context, accountID, id string) (group, credential string, err error) {
	err = s.DB.QueryRowContext(ctx, `SELECT group_id, credential_id FROM webhook_subscriptions WHERE id = ? AND account_id = ?`, id, accountID).Scan(&group, &credential)
	if errors.Is(err, sql.ErrNoRows) {
		return "", "", ErrNotFound
	}
	return
}

// Delete removes a webhook and whatever was waiting to be sent to it.
func (s *Service) Delete(ctx context.Context, accountID, id string) error {
	if _, _, err := s.mine(ctx, accountID, id); err != nil {
		return err
	}
	tx, err := s.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.ExecContext(ctx, `DELETE FROM webhook_deliveries WHERE subscription_id = ?`, id); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM webhook_subscriptions WHERE id = ?`, id); err != nil {
		return err
	}
	return tx.Commit()
}

// Resume turns a paused webhook back on. Anything that failed while paused is not resent.
func (s *Service) Resume(ctx context.Context, accountID, id string) error {
	if _, _, err := s.mine(ctx, accountID, id); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `UPDATE webhook_subscriptions SET paused_at = NULL, paused_why = '' WHERE id = ?`, id)
	return err
}

// Sign is the signature a receiver checks: HMAC-SHA256 over "<timestamp>.<body>" with the
// subscription's secret, written as "sha256=<hex>".
func Sign(secret, timestamp string, body []byte) string {
	m := hmac.New(sha256.New, []byte(secret))
	m.Write([]byte(timestamp))
	m.Write([]byte("."))
	m.Write(body)
	return "sha256=" + hex.EncodeToString(m.Sum(nil))
}

// ---- events and delivery ----

// Emit queues an event for every live webhook in the group that asked for its kind. It does
// not decide who may hear of it; that is asked again at delivery.
func (s *Service) Emit(ctx context.Context, groupID, kind, recordID string) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, kinds FROM webhook_subscriptions WHERE group_id = ? AND paused_at IS NULL`, groupID)
	if err != nil {
		return
	}
	type sub struct{ id, kinds string }
	var subs []sub
	for rows.Next() {
		var x sub
		if rows.Scan(&x.id, &x.kinds) == nil {
			subs = append(subs, x)
		}
	}
	rows.Close()
	now := s.now()
	eventID := ids.New("evt", now)
	for _, x := range subs {
		var ks []string
		if json.Unmarshal([]byte(x.kinds), &ks) != nil {
			continue
		}
		for _, k := range ks {
			if k == kind {
				_, _ = s.DB.ExecContext(ctx, `INSERT INTO webhook_deliveries (id, subscription_id, event_id, kind, record_id, at, next_at) VALUES (?, ?, ?, ?, ?, ?, ?)`,
					ids.New("whd", now), x.id, eventID, kind, recordID, stamp(now), stamp(now))
			}
		}
	}
}

// Payload is the whole message body: ids and the kind of event, nothing else.
type Payload struct {
	Event   string `json:"event"`
	EventID string `json:"eventId"`
	GroupID string `json:"groupId"`
	Record  string `json:"recordId,omitempty"`
	At      string `json:"at"`
}

func (s *Service) fetcher(plainHTTP bool, host string) *safefetch.Fetcher {
	if s.Fetch != nil {
		return s.Fetch(plainHTTP)
	}
	return &safefetch.Fetcher{AllowHost: func(h string) bool { return s.listed(h) }, NoLoopback: true, LanOnly: plainHTTP, NoRedirects: true, Timeout: 10 * time.Second}
}

// send makes one signed call and says whether it was accepted (any 2xx).
func (s *Service) send(ctx context.Context, sub subRow, p Payload) error {
	secret, err := s.Seal.Open(ctx, sub.group, "webhook", sub.sealed, []byte(sub.id))
	if err != nil {
		return errors.New("could not read the signing secret")
	}
	u, err := s.CheckURL(sub.url)
	if err != nil {
		return err
	}
	body, _ := json.Marshal(p)
	ts := strconv.FormatInt(s.now().Unix(), 10)
	h := http.Header{}
	h.Set("X-FamLogic-Event", p.Event)
	h.Set("X-FamLogic-Event-Id", p.EventID)
	h.Set("X-FamLogic-Timestamp", ts)
	h.Set("X-FamLogic-Signature", Sign(string(secret), ts, body))
	h.Set("User-Agent", "FamLogic webhook")
	res, err := s.fetcher(u.Scheme == "http", u.Hostname()).PostJSON(ctx, u.String(), h, body)
	if err != nil {
		if errors.Is(err, safefetch.ErrRefused) {
			return errors.New("the address is not allowed")
		}
		return errors.New("could not reach the address")
	}
	defer res.Body.Close()
	if res.StatusCode < 200 || res.StatusCode > 299 {
		return fmt.Errorf("the address answered %d", res.StatusCode)
	}
	return nil
}

type subRow struct {
	id, credential, account, group, url string
	sealed                              []byte
	paused                              bool
}

func (s *Service) sub(ctx context.Context, id string) (subRow, error) {
	var x subRow
	var paused sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT id, credential_id, account_id, group_id, url, secret_sealed, paused_at FROM webhook_subscriptions WHERE id = ?`, id).
		Scan(&x.id, &x.credential, &x.account, &x.group, &x.url, &x.sealed, &paused)
	x.paused = paused.Valid
	if errors.Is(err, sql.ErrNoRows) {
		return x, ErrNotFound
	}
	return x, err
}

// Test sends one message of kind "webhook.test" now and says what came back, for the owner's
// screen. It carries no record and is not retried.
func (s *Service) Test(ctx context.Context, accountID, id string) (string, error) {
	if _, _, err := s.mine(ctx, accountID, id); err != nil {
		return "", err
	}
	x, err := s.sub(ctx, id)
	if err != nil {
		return "", err
	}
	now := s.now()
	err = s.send(ctx, x, Payload{Event: "webhook.test", EventID: ids.New("evt", now), GroupID: x.group, At: stamp(now)})
	result := "delivered"
	if err != nil {
		result = err.Error()
	}
	s.note(ctx, id, result)
	return result, nil
}

func (s *Service) note(ctx context.Context, id, result string) {
	_, _ = s.DB.ExecContext(ctx, `UPDATE webhook_subscriptions SET last_at = ?, last_result = ? WHERE id = ?`, stamp(s.now()), result, id)
}

// Deliver sends what is due, up to limit messages, and returns how many it handled. A message
// is dropped, not sent, if the credential is no longer live, its maker may no longer see the
// record, or the webhook was paused. A failure waits and tries again; the fifth retry that
// fails pauses the webhook and shows why.
func (s *Service) Deliver(ctx context.Context, limit int) (int, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, subscription_id, event_id, kind, record_id, at, attempts FROM webhook_deliveries
		WHERE state = 'pending' AND next_at <= ? ORDER BY next_at LIMIT ?`, stamp(s.now()), limit)
	if err != nil {
		return 0, err
	}
	type job struct {
		id, sub, event, kind, record, at string
		attempts                         int
	}
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.id, &j.sub, &j.event, &j.kind, &j.record, &j.at, &j.attempts); err != nil {
			rows.Close()
			return 0, err
		}
		jobs = append(jobs, j)
	}
	rows.Close()
	for _, j := range jobs {
		s.one(ctx, j.id, j.sub, j.event, j.kind, j.record, j.at, j.attempts)
	}
	return len(jobs), nil
}

func (s *Service) finish(ctx context.Context, id, state, why string) {
	_, _ = s.DB.ExecContext(ctx, `UPDATE webhook_deliveries SET state = ?, last_error = ? WHERE id = ?`, state, why, id)
}

func (s *Service) one(ctx context.Context, id, subID, event, kind, record, at string, attempts int) {
	x, err := s.sub(ctx, subID)
	if err != nil || x.paused {
		s.finish(ctx, id, "dropped", "the webhook is gone or paused")
		return
	}
	if ok, err := s.Gate.Active(ctx, x.credential, "tasks", "view"); err != nil {
		s.retry(ctx, id, x, attempts, "could not check the credential")
		return
	} else if !ok {
		s.finish(ctx, id, "dropped", "the credential may no longer read this")
		return
	}
	if record != "" {
		if ok, err := s.Gate.Visible(ctx, x.account, x.group, record); err != nil {
			s.retry(ctx, id, x, attempts, "could not check who may see it")
			return
		} else if !ok {
			s.finish(ctx, id, "dropped", "its maker may not see it")
			return
		}
	}
	if err := s.send(ctx, x, Payload{Event: kind, EventID: event, GroupID: x.group, Record: record, At: at}); err != nil {
		s.retry(ctx, id, x, attempts, err.Error())
		return
	}
	s.finish(ctx, id, "done", "")
	s.note(ctx, subID, "delivered")
}

func (s *Service) retry(ctx context.Context, id string, x subRow, attempts int, why string) {
	s.note(ctx, x.id, why)
	if attempts >= len(retryAfter) {
		s.finish(ctx, id, "failed", why)
		_, _ = s.DB.ExecContext(ctx, `UPDATE webhook_subscriptions SET paused_at = ?, paused_why = ? WHERE id = ?`, stamp(s.now()), pauseReason, x.id)
		return
	}
	_, _ = s.DB.ExecContext(ctx, `UPDATE webhook_deliveries SET attempts = attempts + 1, next_at = ?, last_error = ? WHERE id = ?`,
		stamp(s.now().Add(retryAfter[attempts])), why, id)
}

// Run delivers what is due every half minute until ctx ends, and clears old finished rows.
func (s *Service) Run(ctx context.Context) {
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		s.sweep(ctx)
		_, _ = s.Deliver(ctx, 50)
		_, _ = s.DB.ExecContext(ctx, `DELETE FROM webhook_deliveries WHERE state != 'pending' AND at < ?`, stamp(s.now().Add(-7*24*time.Hour)))
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}

// sweep removes the webhooks of credentials that have been revoked or have run out, so a
// webhook never outlives its key.
func (s *Service) sweep(ctx context.Context) {
	dead := `SELECT id FROM agent_credentials WHERE revoked_at IS NOT NULL OR expires_at <= ?`
	now := stamp(s.now())
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM webhook_deliveries WHERE subscription_id IN (SELECT id FROM webhook_subscriptions WHERE credential_id IN (`+dead+`))`, now)
	_, _ = s.DB.ExecContext(ctx, `DELETE FROM webhook_subscriptions WHERE credential_id IN (`+dead+`)`, now)
}
