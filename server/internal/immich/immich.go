// Package immich shows pictures from an Immich shared link on a paired screen
// (spec 06AY). Immich stays read-only and stays the owner of the pictures.
//
// Three rules shape it. The server's admin decides which addresses this server may
// call at all (an allow-list that is empty until an admin adds one), and a request
// is checked against that list when it connects and on every redirect, using the
// address actually resolved, so a redirect or a changed DNS answer cannot get past
// it. The shared link's key is kept sealed and never leaves the server: screens
// get pictures through the server, never a link or a key. And what a screen may
// show is only what its own settings list, so taking a source off the list, or
// deleting it, or taking its host off the allow-list, stops it at once and drops
// every cached copy.
package immich

import (
	"context"
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/albums"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/safefetch"
)

// Errors.
var (
	ErrBad        = errors.New("that Immich link is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
	// ErrHostNotListed is returned when the server's admin has not allowed the address.
	ErrHostNotListed = errors.New("the server admin has not allowed this address yet")
	// ErrUnreachable is returned when Immich could not be read; the reason is never
	// passed on, because it could carry the key or details of the home network.
	ErrUnreachable = errors.New("Immich could not be reached with that link")
)

const (
	// IDPrefix starts the id of every source, so a screen's list of albums can mix both kinds.
	IDPrefix = "im_"
	// MaxPhotos is the most pictures one source lists, and MaxPictureBytes the biggest one.
	MaxPhotos        = 300
	MaxPictureBytes  = 12 << 20
	maxListBytes     = 8 << 20
	maxCacheBytes    = 48 << 20
	maxCacheEntries  = 120
	listTTL          = 10 * time.Minute
	MaxNameLength    = 80
	maxHostsListed   = 50
	maxSourcesPerGrp = 20
)

var (
	hostPattern  = regexp.MustCompile(`^[a-z0-9]([a-z0-9.-]{0,251}[a-z0-9])?$`)
	assetPattern = regexp.MustCompile(`^[0-9a-fA-F-]{8,64}$`)
	keyPattern   = regexp.MustCompile(`^[A-Za-z0-9_-]{8,200}$`)
)

// Sealer keeps a secret sealed for a group.
type Sealer interface {
	Seal(ctx context.Context, group, class string, plaintext, aad []byte) ([]byte, error)
	Open(ctx context.Context, group, class string, sealed, aad []byte) ([]byte, error)
}

// Screens is what a paired screen reads for albums: ordinary albums and Immich sources.
type Screens interface {
	ScreenAlbums(ctx context.Context, groupID string, ids []string) ([]albums.Album, error)
	ScreenPhotos(ctx context.Context, groupID string, ids []string) ([]albums.Photo, error)
	ScreenPhotoFile(ctx context.Context, groupID string, ids []string, blobID string) (blobs.Blob, io.ReadCloser, error)
}

// Service holds the allow-list and the sources.
type Service struct {
	DB     *sql.DB
	Seal   Sealer
	Albums Screens // ordinary albums; ids that are not Immich sources go here
	Now    func() time.Time
	// Fetch is the fetcher to use; nil builds one that obeys the allow-list.
	Fetch *safefetch.Fetcher

	mu    sync.Mutex
	lists map[string]listing
	pics  map[string]cached
	bytes int
}

// Source is one Immich shared link as a group's admin sees it. The key is never included.
type Source struct {
	ID      string
	Name    string
	Host    string
	Created time.Time
}

type listing struct {
	at     time.Time
	assets []asset
}

type asset struct {
	ID    string
	Taken string
	At    time.Time
}

type cached struct {
	ct   string
	data []byte
	at   time.Time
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
	return &safefetch.Fetcher{AllowHost: s.hostListed, Timeout: 20 * time.Second}
}

// ---- the server admin's allow-list ----

// CleanHost turns what an admin typed into a host name or address to list.
func CleanHost(raw string) (string, error) {
	h := strings.ToLower(strings.TrimSpace(raw))
	h = strings.TrimSuffix(h, ".")
	if a, err := netip.ParseAddr(strings.Trim(h, "[]")); err == nil {
		return a.Unmap().String(), nil
	}
	if !hostPattern.MatchString(h) {
		return "", fmt.Errorf("%w: list a host name or address only, with no port, path or password", ErrBad)
	}
	return h, nil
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

// Hosts lists the addresses the admin has allowed, in order.
func (s *Service) Hosts(ctx context.Context) ([]string, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT host FROM outbound_allow ORDER BY host`)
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

// AllowHost lists an address; the server then may call it for Immich.
func (s *Service) AllowHost(ctx context.Context, byAccount, raw string) (string, error) {
	h, err := CleanHost(raw)
	if err != nil {
		return "", err
	}
	cur, err := s.Hosts(ctx)
	if err != nil {
		return "", err
	}
	if len(cur) >= maxHostsListed {
		return "", fmt.Errorf("%w: at most %d addresses can be listed", ErrBad, maxHostsListed)
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO outbound_allow (host, added_by, added_at) VALUES (?, ?, ?)
		ON CONFLICT(host) DO NOTHING`, h, byAccount, s.now().UTC().Format(time.RFC3339))
	return h, err
}

// RemoveHost takes an address off the list and drops every cached copy from sources on it.
func (s *Service) RemoveHost(ctx context.Context, host string) error {
	h, err := CleanHost(host)
	if err != nil {
		return err
	}
	if _, err := s.DB.ExecContext(ctx, `DELETE FROM outbound_allow WHERE host = ?`, h); err != nil {
		return err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT id FROM immich_sources WHERE host = ?`, h)
	if err != nil {
		return err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return err
		}
		s.purge(id)
	}
	return rows.Err()
}

// ---- sources ----

func newID() string {
	b := make([]byte, 9)
	_, _ = rand.Read(b)
	return IDPrefix + hex.EncodeToString(b)
}

// IsSource says whether an id belongs to an Immich source.
func IsSource(id string) bool { return strings.HasPrefix(id, IDPrefix) }

func parseLink(raw string) (base *url.URL, key string, err error) {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil || (u.Scheme != "https" && u.Scheme != "http") || u.Hostname() == "" || u.User != nil {
		return nil, "", fmt.Errorf("%w: paste the shared link from Immich", ErrBad)
	}
	// A shared link looks like https://photos.example/share/KEY; the key can also be a ?key= value.
	key = u.Query().Get("key")
	if key == "" {
		parts := strings.Split(strings.Trim(u.Path, "/"), "/")
		if len(parts) >= 2 && parts[len(parts)-2] == "share" {
			key = parts[len(parts)-1]
		}
	}
	if !keyPattern.MatchString(key) {
		return nil, "", fmt.Errorf("%w: it has no share key", ErrBad)
	}
	prefix := u.Path
	if i := strings.Index(prefix, "/share/"); i >= 0 {
		prefix = prefix[:i]
	} else {
		prefix = ""
	}
	return &url.URL{Scheme: u.Scheme, Host: u.Host, Path: strings.TrimRight(prefix, "/")}, key, nil
}

// AddSource saves a shared link after reading it once to make sure it works. The
// link's address must already be on the admin's allow-list.
func (s *Service) AddSource(ctx context.Context, groupID, byMembership, name, link string) (Source, error) {
	name = strings.TrimSpace(name)
	if name == "" || len([]rune(name)) > MaxNameLength {
		return Source{}, fmt.Errorf("%w: a name is 1 to %d characters", ErrBad, MaxNameLength)
	}
	base, key, err := parseLink(link)
	if err != nil {
		return Source{}, err
	}
	host, err := CleanHost(base.Hostname())
	if err != nil {
		return Source{}, err
	}
	if !s.hostListed(host) {
		return Source{}, ErrHostNotListed
	}
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM immich_sources WHERE group_id = ?`, groupID).Scan(&n); err != nil {
		return Source{}, err
	}
	if n >= maxSourcesPerGrp {
		return Source{}, fmt.Errorf("%w: at most %d Immich sources", ErrBad, maxSourcesPerGrp)
	}
	src := Source{ID: newID(), Name: name, Host: host, Created: s.now().UTC()}
	if _, err := s.list(ctx, base.String(), key); err != nil {
		return Source{}, err
	}
	sealed, err := s.Seal.Seal(ctx, groupID, "immich", []byte(key), []byte(src.ID))
	if err != nil {
		return Source{}, err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO immich_sources (id, group_id, name, base_url, host, sealed_key, created_by, created_at)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?)`, src.ID, groupID, name, base.String(), host, sealed, byMembership, src.Created.Format(time.RFC3339))
	return src, err
}

// Sources lists a group's sources.
func (s *Service) Sources(ctx context.Context, groupID string) ([]Source, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT id, name, host, created_at FROM immich_sources WHERE group_id = ? ORDER BY created_at, id`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Source{}
	for rows.Next() {
		var x Source
		var at string
		if err := rows.Scan(&x.ID, &x.Name, &x.Host, &at); err != nil {
			return nil, err
		}
		x.Created, _ = time.Parse(time.RFC3339, at)
		out = append(out, x)
	}
	return out, rows.Err()
}

// DeleteSource removes a source and every cached copy of its pictures at once.
func (s *Service) DeleteSource(ctx context.Context, groupID, id string) error {
	res, err := s.DB.ExecContext(ctx, `DELETE FROM immich_sources WHERE id = ? AND group_id = ?`, id, groupID)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	s.purge(id)
	return nil
}

func (s *Service) purge(id string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.lists, id)
	for k, c := range s.pics {
		if strings.HasPrefix(k, id+".") {
			s.bytes -= len(c.data)
			delete(s.pics, k)
		}
	}
}

type loaded struct {
	Source
	base, key string
}

func (s *Service) load(ctx context.Context, groupID, id string) (loaded, error) {
	var l loaded
	var sealed []byte
	var at string
	err := s.DB.QueryRowContext(ctx, `SELECT id, name, host, base_url, sealed_key, created_at FROM immich_sources WHERE id = ? AND group_id = ?`, id, groupID).
		Scan(&l.ID, &l.Name, &l.Host, &l.base, &sealed, &at)
	if errors.Is(err, sql.ErrNoRows) {
		return l, ErrNotFound
	}
	if err != nil {
		return l, err
	}
	key, err := s.Seal.Open(ctx, groupID, "immich", sealed, []byte(l.ID))
	if err != nil {
		return l, err
	}
	l.key = string(key)
	return l, nil
}

// ---- talking to Immich ----

func (s *Service) get(ctx context.Context, base, path, key string, query url.Values) (*http.Response, error) {
	// A server that was just restored, or is held for any reason, calls nothing outside.
	var held int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM instance_state WHERE key = 'outbound_hold'`).Scan(&held); err != nil || held > 0 {
		return nil, ErrUnreachable
	}
	q := url.Values{}
	for k, v := range query {
		q[k] = v
	}
	q.Set("key", key)
	res, err := s.fetcher().Open(ctx, base+"/api"+path+"?"+q.Encode(), http.Header{"Accept": {"application/json, image/*"}})
	if err != nil {
		if errors.Is(err, safefetch.ErrRefused) {
			return nil, ErrHostNotListed
		}
		return nil, ErrUnreachable
	}
	return res, nil
}

// list reads the shared link and returns its pictures, newest first. It accepts
// both shapes Immich has used: assets on the link, or on the album inside it.
func (s *Service) list(ctx context.Context, base, key string) ([]asset, error) {
	res, err := s.get(ctx, base, "/shared-links/me", key, nil)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	b, err := io.ReadAll(io.LimitReader(res.Body, maxListBytes+1))
	if err != nil || len(b) > maxListBytes {
		return nil, ErrUnreachable
	}
	var doc struct {
		Assets []rawAsset `json:"assets"`
		Album  *struct {
			Assets []rawAsset `json:"assets"`
		} `json:"album"`
	}
	if json.Unmarshal(b, &doc) != nil {
		return nil, ErrUnreachable
	}
	raw := doc.Assets
	if len(raw) == 0 && doc.Album != nil {
		raw = doc.Album.Assets
	}
	out := []asset{}
	for _, a := range raw {
		if !strings.EqualFold(a.Type, "IMAGE") || !assetPattern.MatchString(a.ID) {
			continue
		}
		x := asset{ID: a.ID}
		for _, ts := range []string{a.LocalDateTime, a.FileCreatedAt} {
			if t, err := time.Parse(time.RFC3339, ts); err == nil {
				x.At, x.Taken = t, t.Format("2006-01-02")
				break
			}
		}
		out = append(out, x)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].At.After(out[j].At) })
	if len(out) > MaxPhotos {
		out = out[:MaxPhotos]
	}
	return out, nil
}

type rawAsset struct {
	ID            string `json:"id"`
	Type          string `json:"type"`
	LocalDateTime string `json:"localDateTime"`
	FileCreatedAt string `json:"fileCreatedAt"`
}

func (s *Service) assets(ctx context.Context, l loaded) ([]asset, error) {
	s.mu.Lock()
	c, ok := s.lists[l.ID]
	s.mu.Unlock()
	if ok && s.now().Sub(c.at) < listTTL && s.hostListed(l.Host) {
		return c.assets, nil
	}
	list, err := s.list(ctx, l.base, l.key)
	if err != nil {
		return nil, err
	}
	s.mu.Lock()
	if s.lists == nil {
		s.lists = map[string]listing{}
	}
	s.lists[l.ID] = listing{at: s.now(), assets: list}
	s.mu.Unlock()
	return list, nil
}

// ---- what a screen sees ----

func split(ids []string) (mine, others []string) {
	for _, id := range ids {
		if IsSource(id) {
			mine = append(mine, id)
		} else {
			others = append(others, id)
		}
	}
	return
}

// ScreenAlbums lists the authorised albums, ordinary ones and Immich sources, in the order given.
func (s *Service) ScreenAlbums(ctx context.Context, groupID string, ids []string) ([]albums.Album, error) {
	_, others := split(ids)
	plain, err := s.Albums.ScreenAlbums(ctx, groupID, others)
	if err != nil {
		return nil, err
	}
	byID := map[string]albums.Album{}
	for _, a := range plain {
		byID[a.ID] = a
	}
	out := []albums.Album{}
	for _, id := range ids {
		if !IsSource(id) {
			if a, ok := byID[id]; ok {
				out = append(out, a)
			}
			continue
		}
		l, err := s.load(ctx, groupID, id)
		if err != nil {
			if errors.Is(err, ErrNotFound) {
				continue
			}
			return nil, err
		}
		n := 0
		if list, err := s.assets(ctx, l); err == nil {
			n = len(list)
		}
		out = append(out, albums.Album{ID: l.ID, Name: l.Name, Photos: n})
	}
	return out, nil
}

// ScreenPhotos lists the pictures of the authorised albums and sources. A source
// that cannot be reached right now is left out rather than failing the screen.
func (s *Service) ScreenPhotos(ctx context.Context, groupID string, ids []string) ([]albums.Photo, error) {
	_, others := split(ids)
	plain, err := s.Albums.ScreenPhotos(ctx, groupID, others)
	if err != nil {
		return nil, err
	}
	by := map[string][]albums.Photo{}
	for _, p := range plain {
		by[p.AlbumID] = append(by[p.AlbumID], p)
	}
	out := []albums.Photo{}
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			continue
		}
		seen[id] = true
		if !IsSource(id) {
			out = append(out, by[id]...)
			continue
		}
		l, err := s.load(ctx, groupID, id)
		if err != nil {
			continue
		}
		list, err := s.assets(ctx, l)
		if err != nil {
			continue
		}
		for _, a := range list {
			p := albums.Photo{ID: l.ID + "." + a.ID, AlbumID: l.ID, BlobID: l.ID + "." + a.ID, Taken: a.Taken, Added: a.At}
			out = append(out, p)
		}
	}
	if len(out) > albums.MaxScreenPhotos {
		out = out[:albums.MaxScreenPhotos]
	}
	return out, nil
}

// ScreenPhotoFile returns one picture through the server. The source must be one
// the screen is authorised for and the picture must be in its current listing.
func (s *Service) ScreenPhotoFile(ctx context.Context, groupID string, ids []string, blobID string) (blobs.Blob, io.ReadCloser, error) {
	srcID, assetID, ok := strings.Cut(blobID, ".")
	if !ok || !IsSource(srcID) {
		return s.Albums.ScreenPhotoFile(ctx, groupID, ids, blobID)
	}
	authorised := false
	for _, id := range ids {
		if id == srcID {
			authorised = true
		}
	}
	if !authorised || !assetPattern.MatchString(assetID) {
		return blobs.Blob{}, nil, ErrNotFound
	}
	l, err := s.load(ctx, groupID, srcID)
	if err != nil {
		return blobs.Blob{}, nil, ErrNotFound
	}
	if !s.hostListed(l.Host) {
		s.purge(l.ID)
		return blobs.Blob{}, nil, ErrNotFound
	}
	list, err := s.assets(ctx, l)
	if err != nil {
		return blobs.Blob{}, nil, ErrNotFound
	}
	found := false
	for _, a := range list {
		if a.ID == assetID {
			found = true
		}
	}
	if !found {
		return blobs.Blob{}, nil, ErrNotFound
	}
	s.mu.Lock()
	c, hit := s.pics[blobID]
	s.mu.Unlock()
	if !hit {
		res, err := s.get(ctx, l.base, "/assets/"+assetID+"/thumbnail", l.key, url.Values{"size": {"preview"}})
		if err != nil {
			return blobs.Blob{}, nil, ErrNotFound
		}
		defer res.Body.Close()
		ct := res.Header.Get("Content-Type")
		if i := strings.Index(ct, ";"); i >= 0 {
			ct = ct[:i]
		}
		if ct != "image/jpeg" && ct != "image/webp" && ct != "image/png" {
			return blobs.Blob{}, nil, ErrNotFound
		}
		data, err := io.ReadAll(io.LimitReader(res.Body, MaxPictureBytes+1))
		if err != nil || len(data) > MaxPictureBytes {
			return blobs.Blob{}, nil, ErrNotFound
		}
		c = cached{ct: ct, data: data, at: s.now()}
		s.store(blobID, c)
	}
	return blobs.Blob{ID: blobID, ContentType: c.ct, Size: int64(len(c.data))}, io.NopCloser(strings.NewReader(string(c.data))), nil
}

// store keeps a picture, dropping the oldest until the cache is within its bounds.
func (s *Service) store(key string, c cached) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.pics == nil {
		s.pics = map[string]cached{}
	}
	if old, ok := s.pics[key]; ok {
		s.bytes -= len(old.data)
	}
	s.pics[key] = c
	s.bytes += len(c.data)
	for (s.bytes > maxCacheBytes || len(s.pics) > maxCacheEntries) && len(s.pics) > 1 {
		oldest, at := "", time.Time{}
		for k, v := range s.pics {
			if k != key && (oldest == "" || v.at.Before(at)) {
				oldest, at = k, v.at
			}
		}
		s.bytes -= len(s.pics[oldest].data)
		delete(s.pics, oldest)
	}
}
