package push

import (
	"context"
	"crypto/aes"
	"crypto/cipher"
	"crypto/ecdh"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"golang.org/x/crypto/hkdf"

	"github.com/pretendgineering/famlogic/server/internal/crypto"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/migrate"
	"github.com/pretendgineering/famlogic/server/internal/notify"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/testdb"
)

// browser plays the receiving end: it holds the subscription keys and checks
// what the push service was sent, decrypting it independently of the sender.
type browser struct {
	priv *ecdh.PrivateKey
	auth []byte
}

func newBrowser(t *testing.T) *browser {
	k, err := ecdh.P256().GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	a := make([]byte, 16)
	rand.Read(a)
	return &browser{k, a}
}

func (b *browser) sub(endpoint string) Subscription {
	return Subscription{Endpoint: endpoint, P256dh: b64.EncodeToString(b.priv.PublicKey().Bytes()), Auth: b64.EncodeToString(b.auth)}
}

func (b *browser) decrypt(t *testing.T, body []byte) []byte {
	t.Helper()
	salt := body[:16]
	rs := binary.BigEndian.Uint32(body[16:20])
	idlen := int(body[20])
	asPub := body[21 : 21+idlen]
	ct := body[21+idlen:]
	if rs != 4096 {
		t.Fatalf("record size %d", rs)
	}
	as, err := ecdh.P256().NewPublicKey(asPub)
	if err != nil {
		t.Fatal(err)
	}
	shared, err := b.priv.ECDH(as)
	if err != nil {
		t.Fatal(err)
	}
	info := append(append([]byte("WebPush: info\x00"), b.priv.PublicKey().Bytes()...), asPub...)
	ikm := make([]byte, 32)
	io.ReadFull(hkdf.New(sha256.New, shared, b.auth, info), ikm)
	cek := make([]byte, 16)
	io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: aes128gcm\x00")), cek)
	nonce := make([]byte, 12)
	io.ReadFull(hkdf.New(sha256.New, ikm, salt, []byte("Content-Encoding: nonce\x00")), nonce)
	blk, _ := aes.NewCipher(cek)
	gcm, _ := cipher.NewGCM(blk)
	pt, err := gcm.Open(nil, nonce, ct, nil)
	if err != nil {
		t.Fatalf("the message does not decrypt: %v", err)
	}
	if pt[len(pt)-1] != 0x02 {
		t.Fatalf("missing last-record delimiter")
	}
	return pt[:len(pt)-1]
}

type fakeService struct {
	mu     sync.Mutex
	srv    *httptest.Server
	got    [][]byte
	auth   []string
	status int
}

func newFake(t *testing.T) *fakeService {
	f := &fakeService{status: 201}
	f.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		f.mu.Lock()
		f.got = append(f.got, b)
		f.auth = append(f.auth, r.Header.Get("Authorization"))
		st := f.status
		f.mu.Unlock()
		if r.Header.Get("Content-Encoding") != "aes128gcm" {
			st = 400
		}
		w.WriteHeader(st)
	}))
	t.Cleanup(f.srv.Close)
	return f
}

type fx struct {
	p    *Service
	n    *notify.Service
	g    *groups.Service
	fake *fakeService
	br   *browser
	grp  string
}

func newFx(t *testing.T) (*fx, context.Context) {
	t.Helper()
	dir := t.TempDir()
	db, err := testdb.Open(filepath.Join(dir, "p.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { db.Close() })
	ms, _ := migrate.Embedded()
	if _, err := migrate.Up(db, ms, dir, time.Now); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	clock := func() time.Time { return now }
	master, _ := crypto.NewKey()
	kr, err := crypto.NewKeyring(context.Background(), db, master, nil, clock)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"acc_jules", "acc_robin"} {
		db.Exec(`INSERT INTO accounts (id, username, username_key, password_hash, created_at) VALUES (?, ?, ?, 'x', ?)`, id, id, id, now.Format(time.RFC3339Nano))
	}
	db.Exec(`INSERT INTO devices (id, account_id, name, kind, created_at) VALUES ('dev_phone', 'acc_robin', 'phone', 'web', ?)`, now.Format(time.RFC3339Nano))
	cat, _ := policy.Load()
	gs, ps := groups.NewService(db, clock), policy.NewService(db, cat, clock)
	ctx := context.Background()
	cedar, err := gs.Create(ctx, "acc_jules", "Cedar", "Jules")
	if err != nil {
		t.Fatal(err)
	}
	inv, _ := gs.Invite(ctx, "acc_jules", cedar.GroupID)
	m, err := gs.Accept(ctx, "acc_robin", inv.Token, "Robin")
	if err != nil {
		t.Fatal(err)
	}
	ps.SetPreset(ctx, "acc_jules", cedar.GroupID, m.MembershipID, "adult")
	out := &notify.Service{DB: db, Now: clock, Allow: func(ctx context.Context, a, g, area, act string) (bool, error) {
		d, err := ps.Check(ctx, a, g, area, act)
		return d.Allowed, err
	}}
	f := &fx{p: &Service{DB: db, Seal: kr, Now: clock, AllowInsecure: true}, n: out, g: gs, fake: newFake(t), br: newBrowser(t), grp: cedar.GroupID}
	return f, ctx
}

func TestKeyIsStableAndSealed(t *testing.T) {
	f, ctx := newFx(t)
	a, err := f.p.PublicKey(ctx)
	if err != nil {
		t.Fatal(err)
	}
	b, _ := f.p.PublicKey(ctx)
	if a != b || len(mustDecode(a)) != 65 {
		t.Fatalf("key: %q %q", a, b)
	}
	var sealed []byte
	f.p.DB.QueryRow(`SELECT private_key FROM vapid_keys`).Scan(&sealed)
	_, priv, _ := f.p.keys(ctx)
	if strings.Contains(string(sealed), string(priv.D.Bytes())) {
		t.Fatal("the private key must not be stored in the clear")
	}
}

func TestSendEncryptsAndSignsAndIsReadable(t *testing.T) {
	f, ctx := newFx(t)
	if err := f.p.Subscribe(ctx, "dev_phone", f.br.sub(f.fake.srv.URL)); err != nil {
		t.Fatal(err)
	}
	if err := f.p.Send(ctx, "dev_phone", []byte(`{"group":"g"}`), "high"); err != nil {
		t.Fatal(err)
	}
	if len(f.fake.got) != 1 {
		t.Fatalf("sent %d", len(f.fake.got))
	}
	if string(f.br.decrypt(t, f.fake.got[0])) != `{"group":"g"}` {
		t.Fatal("round trip")
	}
	// The VAPID token verifies against the published public key.
	pub, _ := f.p.PublicKey(ctx)
	parts := strings.Split(strings.TrimPrefix(strings.SplitN(f.fake.auth[0], ", ", 2)[0], "vapid t="), ".")
	if len(parts) != 3 || !strings.HasSuffix(f.fake.auth[0], "k="+pub) {
		t.Fatalf("auth header: %q", f.fake.auth[0])
	}
	sig := mustDecode(parts[2])
	pk := mustDecode(pub)
	key := ecdsa.PublicKey{Curve: elliptic.P256(), X: bigFrom(pk[1:33]), Y: bigFrom(pk[33:65])}
	h := sha256.Sum256([]byte(parts[0] + "." + parts[1]))
	if !ecdsa.Verify(&key, h[:], bigFrom(sig[:32]), bigFrom(sig[32:])) {
		t.Fatal("the VAPID token does not verify")
	}
	var claims map[string]any
	json.Unmarshal(mustDecode(parts[1]), &claims)
	if claims["aud"] != f.fake.srv.URL {
		t.Fatalf("aud: %v", claims)
	}
}

func TestBadSubscriptionsAndGoneEndpoint(t *testing.T) {
	f, ctx := newFx(t)
	for _, bad := range []Subscription{
		{Endpoint: "http://plain.example/x", P256dh: f.br.sub("").P256dh, Auth: f.br.sub("").Auth},
		{Endpoint: "https://push.example/x", P256dh: "AAAA", Auth: f.br.sub("").Auth},
		{Endpoint: "https://push.example/x", P256dh: f.br.sub("").P256dh, Auth: "short"},
	} {
		f2 := *f.p
		f2.AllowInsecure = false
		if err := f2.Subscribe(ctx, "dev_phone", bad); err != ErrBadSubscription {
			t.Fatalf("%+v: %v", bad, err)
		}
	}
	f.p.Subscribe(ctx, "dev_phone", f.br.sub(f.fake.srv.URL))
	f.fake.status = 410
	if err := f.p.Send(ctx, "dev_phone", []byte("x"), ""); err != ErrGone {
		t.Fatalf("410: %v", err)
	}
	if err := f.p.Send(ctx, "dev_phone", []byte("x"), ""); err != ErrGone {
		t.Fatalf("a gone subscription is removed: %v", err)
	}
}

func TestDeliverSendsOutboxRowsAndSkipsRevokedDevices(t *testing.T) {
	f, ctx := newFx(t)
	f.p.Subscribe(ctx, "dev_phone", f.br.sub(f.fake.srv.URL))
	if _, err := f.n.Enqueue(ctx, notify.Notice{GroupID: f.grp, AccountID: "acc_robin", Category: "chores", RecordRef: "rec_1", Priority: notify.Important, Preview: "sender"}); err != nil {
		t.Fatal(err)
	}
	n, err := Deliver(ctx, f.n, f.p, "dev_phone")
	if err != nil || n != 1 {
		t.Fatalf("deliver: %d %v", n, err)
	}
	var pl Payload
	json.Unmarshal(f.br.decrypt(t, f.fake.got[0]), &pl)
	if pl.Group != f.grp || pl.Category != "chores" || pl.Ref != "" {
		t.Fatalf("the sender preview carries the category and no record reference: %+v", pl)
	}
	if n, _ := Deliver(ctx, f.n, f.p, "dev_phone"); n != 0 {
		t.Fatal("a delivered row is not sent twice")
	}
	// Hidden preview carries only the group.
	if string(PayloadFor("g", "chores", "rec", "hidden")) != `{"group":"g"}` {
		t.Fatalf("hidden: %s", PayloadFor("g", "chores", "rec", "hidden"))
	}
	// A revoked device is sent nothing, even with a subscription and a queued row.
	f.n.Enqueue(ctx, notify.Notice{GroupID: f.grp, AccountID: "acc_robin", Category: "chores", RecordRef: "rec_2"})
	f.p.DB.Exec(`UPDATE devices SET revoked_at = ? WHERE id = 'dev_phone'`, time.Now().Format(time.RFC3339Nano))
	before := len(f.fake.got)
	if n, _ := Deliver(ctx, f.n, f.p, "dev_phone"); n != 0 || len(f.fake.got) != before {
		t.Fatalf("revoked device was sent %d", n)
	}
}

func TestAHiddenUrgentSosStillSaysItIsOneInThePayload(t *testing.T) {
	var p Payload
	_ = json.Unmarshal(PayloadFor("g", "sos", "sos_1", notify.PreviewOf("sos", notify.Urgent, "hidden")), &p)
	if p.Category != "sos" || p.Ref != "sos_1" {
		t.Fatalf("%+v", p)
	}
	var q Payload
	_ = json.Unmarshal(PayloadFor("g", "chat", "c1", notify.PreviewOf("chat", notify.Urgent, "hidden")), &q)
	if q.Category != "" || q.Ref != "" {
		t.Fatalf("%+v", q)
	}
}
