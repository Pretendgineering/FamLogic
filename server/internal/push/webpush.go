// Package push sends Web Push messages (RFC 8030) encrypted per RFC 8291
// (aes128gcm) and authorised with VAPID (RFC 8292), using keys the server
// generates itself, so no developer-run relay is involved (OPEN-08).
package push

import (
	"bytes"
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"time"

	"golang.org/x/crypto/hkdf"
)

var b64 = base64.RawURLEncoding

// Sealer protects the VAPID private key at rest.
type Sealer interface {
	EnsureGroup(ctx context.Context, group string) error
	Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error)
	Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error)
}

const (
	sealGroup = "server"
	sealClass = "vapid"
)

var (
	ErrBadSubscription = errors.New("push: not a valid push subscription")
	ErrGone            = errors.New("push: the push service no longer knows this subscription")
)

// Service stores the VAPID key and subscriptions and sends messages.
type Service struct {
	DB      *sql.DB
	Seal    Sealer
	Client  *http.Client
	Subject string // mailto: or https: contact for the push service; generic by default
	// AllowInsecure lets tests use a plain-HTTP fake push service.
	AllowInsecure bool
	Now           func() time.Time
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// PublicKey returns the VAPID public key in the form browsers expect
// (uncompressed point, base64url), creating the key pair on first use.
func (s *Service) PublicKey(ctx context.Context) (string, error) {
	pub, _, err := s.keys(ctx)
	return pub, err
}

func (s *Service) keys(ctx context.Context) (string, *ecdsa.PrivateKey, error) {
	var pub string
	var sealed []byte
	err := s.DB.QueryRowContext(ctx, `SELECT public_key, private_key FROM vapid_keys WHERE id = 1`).Scan(&pub, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		if err := s.Seal.EnsureGroup(ctx, sealGroup); err != nil {
			return "", nil, err
		}
		k, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
		if err != nil {
			return "", nil, err
		}
		ek, err := k.ECDH()
		if err != nil {
			return "", nil, err
		}
		pub = b64.EncodeToString(ek.PublicKey().Bytes())
		der := ek.Bytes()
		sealed, err = s.Seal.Seal(ctx, sealGroup, sealClass, der, []byte("vapid"))
		if err != nil {
			return "", nil, err
		}
		if _, err := s.DB.ExecContext(ctx, `INSERT OR IGNORE INTO vapid_keys (id, public_key, private_key, created_at) VALUES (1, ?, ?, ?)`, pub, sealed, s.now().UTC().Format(time.RFC3339Nano)); err != nil {
			return "", nil, err
		}
		// Another start may have won the insert; read what is stored.
		if err := s.DB.QueryRowContext(ctx, `SELECT public_key, private_key FROM vapid_keys WHERE id = 1`).Scan(&pub, &sealed); err != nil {
			return "", nil, err
		}
	} else if err != nil {
		return "", nil, err
	}
	raw, err := s.Seal.Open(ctx, sealGroup, sealClass, sealed, []byte("vapid"))
	if err != nil {
		return "", nil, err
	}
	ek, err := ecdh.P256().NewPrivateKey(raw)
	if err != nil {
		return "", nil, err
	}
	pubBytes := ek.PublicKey().Bytes()
	k := &ecdsa.PrivateKey{PublicKey: ecdsa.PublicKey{Curve: elliptic.P256(), X: bigFrom(pubBytes[1:33]), Y: bigFrom(pubBytes[33:65])}, D: bigFrom(raw)}
	return pub, k, nil
}

// Subscription is what a browser's PushManager gives the page.
type Subscription struct {
	Endpoint, P256dh, Auth string
}

// Subscribe stores or replaces the device's subscription.
func (s *Service) Subscribe(ctx context.Context, deviceID string, sub Subscription) error {
	u, err := url.Parse(sub.Endpoint)
	if err != nil || u.Host == "" || (u.Scheme != "https" && !(s.AllowInsecure && u.Scheme == "http")) {
		return ErrBadSubscription
	}
	if p, err := b64.DecodeString(sub.P256dh); err != nil || len(p) != 65 || p[0] != 4 {
		return ErrBadSubscription
	}
	if _, err := ecdh.P256().NewPublicKey(mustDecode(sub.P256dh)); err != nil {
		return ErrBadSubscription
	}
	if a, err := b64.DecodeString(sub.Auth); err != nil || len(a) != 16 {
		return ErrBadSubscription
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO push_subscriptions (device_id, endpoint, p256dh, auth, created_at) VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (device_id) DO UPDATE SET endpoint = excluded.endpoint, p256dh = excluded.p256dh, auth = excluded.auth, created_at = excluded.created_at`,
		deviceID, sub.Endpoint, sub.P256dh, sub.Auth, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// Unsubscribe removes the device's subscription.
func (s *Service) Unsubscribe(ctx context.Context, deviceID string) error {
	_, err := s.DB.ExecContext(ctx, `DELETE FROM push_subscriptions WHERE device_id = ?`, deviceID)
	return err
}

func mustDecode(s string) []byte { b, _ := b64.DecodeString(s); return b }

// Send encrypts payload for the device's subscription and posts it to the push
// service. A 404 or 410 removes the subscription and returns ErrGone. A device
// that is revoked, or has no subscription, is never sent to.
func (s *Service) Send(ctx context.Context, deviceID string, payload []byte, urgency string) error {
	var sub Subscription
	var revoked sql.NullString
	err := s.DB.QueryRowContext(ctx, `SELECT p.endpoint, p.p256dh, p.auth, d.revoked_at FROM push_subscriptions p JOIN devices d ON d.id = p.device_id WHERE p.device_id = ?`, deviceID).
		Scan(&sub.Endpoint, &sub.P256dh, &sub.Auth, &revoked)
	if errors.Is(err, sql.ErrNoRows) {
		return ErrGone
	}
	if err != nil {
		return err
	}
	if revoked.Valid {
		return ErrGone
	}
	body, err := encrypt(payload, mustDecode(sub.P256dh), mustDecode(sub.Auth), rand.Reader)
	if err != nil {
		return err
	}
	pub, key, err := s.keys(ctx)
	if err != nil {
		return err
	}
	jwt, err := s.vapidJWT(key, sub.Endpoint)
	if err != nil {
		return err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, sub.Endpoint, bytes.NewReader(body))
	if err != nil {
		return err
	}
	req.Header.Set("Content-Encoding", "aes128gcm")
	req.Header.Set("Content-Type", "application/octet-stream")
	req.Header.Set("TTL", "172800")
	if urgency == "" {
		urgency = "normal"
	}
	req.Header.Set("Urgency", urgency)
	req.Header.Set("Authorization", "vapid t="+jwt+", k="+pub)
	c := s.Client
	if c == nil {
		c = &http.Client{Timeout: 15 * time.Second}
	}
	resp, err := c.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	io.Copy(io.Discard, io.LimitReader(resp.Body, 4096))
	switch {
	case resp.StatusCode == http.StatusNotFound || resp.StatusCode == http.StatusGone:
		_ = s.Unsubscribe(ctx, deviceID)
		return ErrGone
	case resp.StatusCode >= 200 && resp.StatusCode < 300:
		return nil
	}
	return fmt.Errorf("push: the push service answered %d", resp.StatusCode)
}

func (s *Service) vapidJWT(key *ecdsa.PrivateKey, endpoint string) (string, error) {
	u, err := url.Parse(endpoint)
	if err != nil {
		return "", err
	}
	sub := s.Subject
	if sub == "" {
		sub = "mailto:admin@famlogic.invalid"
	}
	hdr, _ := json.Marshal(map[string]string{"typ": "JWT", "alg": "ES256"})
	claims, _ := json.Marshal(map[string]any{"aud": u.Scheme + "://" + u.Host, "exp": s.now().Add(12 * time.Hour).Unix(), "sub": sub})
	in := b64.EncodeToString(hdr) + "." + b64.EncodeToString(claims)
	h := sha256.Sum256([]byte(in))
	r, sg, err := ecdsa.Sign(rand.Reader, key, h[:])
	if err != nil {
		return "", err
	}
	sig := make([]byte, 64)
	r.FillBytes(sig[:32])
	sg.FillBytes(sig[32:])
	return in + "." + b64.EncodeToString(sig), nil
}

// encrypt implements RFC 8291 section 3 with a single record (aes128gcm,
// RFC 8188). rnd supplies the salt and the ephemeral key.
func encrypt(plaintext, uaPublic, authSecret []byte, rnd io.Reader) ([]byte, error) {
	if len(plaintext) > 3993 {
		return nil, errors.New("push: message too long")
	}
	uaKey, err := ecdh.P256().NewPublicKey(uaPublic)
	if err != nil {
		return nil, ErrBadSubscription
	}
	as, err := ecdh.P256().GenerateKey(rnd)
	if err != nil {
		return nil, err
	}
	shared, err := as.ECDH(uaKey)
	if err != nil {
		return nil, err
	}
	salt := make([]byte, 16)
	if _, err := io.ReadFull(rnd, salt); err != nil {
		return nil, err
	}
	asPub := as.PublicKey().Bytes()
	keyInfo := append(append([]byte("WebPush: info\x00"), uaPublic...), asPub...)
	ikm := make([]byte, 32)
	if _, err := io.ReadFull(hkdf.New(sha256.New, shared, authSecret, keyInfo), ikm); err != nil {
		return nil, err
	}
	cek := make([]byte, 16)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: aes128gcm\x00")), cek); err != nil {
		return nil, err
	}
	nonce := make([]byte, 12)
	if _, err := io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: nonce\x00")), nonce); err != nil {
		return nil, err
	}
	blk, err := aes.NewCipher(cek)
	if err != nil {
		return nil, err
	}
	gcm, err := cipher.NewGCM(blk)
	if err != nil {
		return nil, err
	}
	rec := append(append([]byte{}, plaintext...), 0x02) // last-record delimiter
	ct := gcm.Seal(nil, nonce, rec, nil)
	hdr := make([]byte, 0, 21+len(asPub))
	hdr = append(hdr, salt...)
	rs := make([]byte, 4)
	binary.BigEndian.PutUint32(rs, 4096)
	hdr = append(hdr, rs...)
	hdr = append(hdr, byte(len(asPub)))
	hdr = append(hdr, asPub...)
	return append(hdr, ct...), nil
}

// Payload is the whole content of a push message: where to go and, when the
// preview level allows, what kind of thing it is. Never record contents.
type Payload struct {
	Group    string `json:"group"`
	Category string `json:"category,omitempty"`
	Ref      string `json:"ref,omitempty"`
}

// PayloadFor builds the message for a preview level: full carries the
// category and record reference, sender the category only, hidden just the group.
func PayloadFor(group, category, ref, preview string) []byte {
	p := Payload{Group: group}
	switch preview {
	case "full":
		p.Category, p.Ref = category, ref
	case "sender":
		p.Category = category
	}
	b, _ := json.Marshal(p)
	return b
}
