// Package albums holds FamLogic photo albums (spec 06AY): named albums, each with
// its own audience, holding photos that are stored files attached to a photo
// record. An album and a photo are records in the "media" family, so reading
// and writing follow the group's permissions, and a photo always follows its
// album's audience. A paired screen shows only the albums its group admin
// authorised for it, and only if they are shared with the whole group.
package albums

import (
	"context"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "media"

const (
	kindAlbum = "album"
	kindPhoto = "photo"
	// MaxNameLength and MaxCaptionLength are in characters.
	MaxNameLength    = 80
	MaxCaptionLength = 200
	// MaxScreenPhotos is the most photos one screen is told about at a time.
	MaxScreenPhotos = 500
)

// Errors.
var (
	ErrBad        = errors.New("that album item is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Actor is who is acting, in one group.
type Actor = records.Actor

// Files is what albums need from the file store.
type Files interface {
	Info(ctx context.Context, a records.Actor, id string) (blobs.Blob, error)
	Attach(ctx context.Context, a records.Actor, id, recordID string) error
	OpenAttachedFor(ctx context.Context, groupID, recordID, id string) (blobs.Blob, io.ReadCloser, error)
}

// Service holds the albums.
type Service struct {
	Records *records.Service
	Files   Files
	Now     func() time.Time
}

// Album is an album as its reader sees it.
type Album struct {
	ID       string
	Revision int
	Name     string
	Owner    string
	Private  bool
	Audience policy.Audience
	Photos   int
	// CanAdd and CanRemove say what this member may do here; the server still checks every request.
	CanAdd    bool
	CanRemove bool
}

// AlbumInput is a new album. With no audience it is private to its maker.
type AlbumInput struct {
	Name     string
	Audience *policy.Audience
	ChangeID string
}

// Photo is one photo in an album.
type Photo struct {
	ID        string
	Revision  int
	AlbumID   string
	BlobID    string
	Caption   string
	Taken     string // a date, empty when unknown
	Author    string
	Added     time.Time
	CanRemove bool
}

// PhotoInput adds an uploaded file (purpose "album_photo") to an album.
type PhotoInput struct {
	AlbumID  string
	BlobID   string
	Caption  string
	Taken    string
	ChangeID string
}

func str(m map[string]any, k string) string { v, _ := m[k].(string); return v }
func chars(s string) int                    { return len([]rune(s)) }

func classFor(a *policy.Audience) (string, policy.Audience) {
	if a == nil || a.Kind == policy.AudiencePrivate || a.Kind == "" {
		return records.ClassPrivate, policy.Audience{Kind: policy.AudiencePrivate}
	}
	return records.ClassShared, *a
}

func albumOf(r records.Record) Album {
	a := Album{ID: r.ID, Revision: r.Revision, Name: str(r.Payload, "name"), Owner: r.OwnerID, Private: r.Class == records.ClassPrivate, Audience: r.Audience}
	if a.Private {
		a.Audience = policy.Audience{Kind: policy.AudiencePrivate}
	}
	return a
}

func photoOf(r records.Record) Photo {
	return Photo{ID: r.ID, Revision: r.Revision, AlbumID: str(r.Payload, "album"), BlobID: str(r.Payload, "blob"), Caption: str(r.Payload, "caption"),
		Taken: str(r.Payload, "taken"), Author: r.OwnerID, Added: r.CreatedAt}
}

type can struct{ shared, personal, own, others bool }

func (s *Service) can(ctx context.Context, a Actor) (can, error) {
	var c can
	for _, x := range []struct {
		p      *bool
		action string
	}{{&c.shared, "create_shared"}, {&c.personal, "create_personal"}, {&c.own, "delete_own"}, {&c.others, "delete_shared"}} {
		ok, err := s.Records.Allowed(ctx, a, Family, x.action)
		if err != nil {
			return c, err
		}
		*x.p = ok
	}
	return c, nil
}

// Can reports whether this member may make a shared album and a private one.
func (s *Service) Can(ctx context.Context, a Actor) (shared, private bool, err error) {
	c, err := s.can(ctx, a)
	return c.shared, c.personal, err
}

// CreateAlbum makes an album. A shared one needs create_shared, a private one create_personal.
func (s *Service) CreateAlbum(ctx context.Context, a Actor, in AlbumInput) (Album, error) {
	name := strings.TrimSpace(in.Name)
	if name == "" || chars(name) > MaxNameLength {
		return Album{}, fmt.Errorf("%w: an album name is 1 to %d characters", ErrBad, MaxNameLength)
	}
	if in.ChangeID == "" {
		return Album{}, fmt.Errorf("%w: a change id is required", ErrBad)
	}
	class, aud := classFor(in.Audience)
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: class, Audience: aud, ChangeID: in.ChangeID,
		Payload: map[string]any{"kind": kindAlbum, "name": name}})
	if err != nil {
		return Album{}, err
	}
	al := albumOf(res.Record)
	al.CanAdd, al.CanRemove = true, true
	return al, nil
}

// Albums lists the albums this member may read, oldest first, with how many photos each holds.
func (s *Service) Albums(ctx context.Context, a Actor) ([]Album, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	c, err := s.can(ctx, a)
	if err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, err
	}
	count := map[string]int{}
	for _, r := range recs {
		if str(r.Payload, "kind") == kindPhoto {
			count[str(r.Payload, "album")]++
		}
	}
	var out []Album
	for i := len(recs) - 1; i >= 0; i-- {
		if str(recs[i].Payload, "kind") != kindAlbum {
			continue
		}
		al := albumOf(recs[i])
		al.Photos = count[al.ID]
		al.CanAdd = (al.Private && c.personal) || (!al.Private && c.shared)
		al.CanRemove = (al.Owner == me && c.own) || c.others
		out = append(out, al)
	}
	return out, nil
}

func (s *Service) album(ctx context.Context, a Actor, id string) (Album, records.Record, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "kind") != kindAlbum {
		return Album{}, records.Record{}, ErrNotFound
	}
	return albumOf(r), r, nil
}

// DeleteAlbum moves an album to the recycle bin. Only its maker, or someone
// allowed to remove shared items, can. Its photos go out of view with it.
func (s *Service) DeleteAlbum(ctx context.Context, a Actor, id string) error {
	if _, _, err := s.album(ctx, a, id); err != nil {
		return err
	}
	return s.Records.Delete(ctx, a, id)
}

// AddPhoto puts an uploaded picture in an album. The photo takes the album's
// audience. Only an image the person uploaded themselves, for this purpose, can be added.
func (s *Service) AddPhoto(ctx context.Context, a Actor, in PhotoInput) (Photo, error) {
	caption := strings.TrimSpace(in.Caption)
	if chars(caption) > MaxCaptionLength {
		return Photo{}, fmt.Errorf("%w: a caption is up to %d characters", ErrBad, MaxCaptionLength)
	}
	if in.Taken != "" {
		if _, err := time.Parse("2006-01-02", in.Taken); err != nil {
			return Photo{}, fmt.Errorf("%w: the date taken looks like 2026-12-25", ErrBad)
		}
	}
	if in.ChangeID == "" || in.BlobID == "" {
		return Photo{}, fmt.Errorf("%w: a change id and a file are required", ErrBad)
	}
	al, r, err := s.album(ctx, a, in.AlbumID)
	if err != nil {
		return Photo{}, err
	}
	b, err := s.Files.Info(ctx, a, in.BlobID)
	if err != nil {
		return Photo{}, ErrNotFound
	}
	if b.Purpose != "album_photo" || b.State != "pending" || !strings.HasPrefix(b.ContentType, "image/") {
		return Photo{}, fmt.Errorf("%w: upload a picture for an album first", ErrBad)
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: r.Class, Audience: al.Audience, ChangeID: in.ChangeID,
		Payload: map[string]any{"kind": kindPhoto, "album": al.ID, "blob": in.BlobID, "caption": caption, "taken": in.Taken}})
	if err != nil {
		return Photo{}, err
	}
	if err := s.Files.Attach(ctx, a, in.BlobID, res.Record.ID); err != nil {
		_ = s.Records.Delete(ctx, a, res.Record.ID)
		return Photo{}, err
	}
	p := photoOf(res.Record)
	p.CanRemove = true
	return p, nil
}

// Photos lists an album's photos, newest first.
func (s *Service) Photos(ctx context.Context, a Actor, albumID string) ([]Photo, error) {
	if _, _, err := s.album(ctx, a, albumID); err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	c, err := s.can(ctx, a)
	if err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, err
	}
	var out []Photo
	for _, r := range recs {
		if str(r.Payload, "kind") != kindPhoto || str(r.Payload, "album") != albumID {
			continue
		}
		p := photoOf(r)
		p.CanRemove = (p.Author == me && c.own) || c.others
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Added.After(out[j].Added) })
	return out, nil
}

// DeletePhoto removes a photo from its album and moves it to the recycle bin. It
// stops showing at once, on screens too; the picture file stays so the photo can
// be restored, and is destroyed when the recycle bin is emptied.
func (s *Service) DeletePhoto(ctx context.Context, a Actor, id string) error {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil || r.Family != Family || str(r.Payload, "kind") != kindPhoto {
		return ErrNotFound
	}
	return s.Records.Delete(ctx, a, id)
}

// sharedAlbums is the albums among ids that are shared with the whole group.
func (s *Service) sharedAlbums(ctx context.Context, groupID string, ids []string) (map[string]Album, []records.Record, error) {
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return nil, nil, err
	}
	want := map[string]bool{}
	for _, id := range ids {
		want[id] = true
	}
	out := map[string]Album{}
	for _, r := range recs {
		if str(r.Payload, "kind") == kindAlbum && want[r.ID] && r.Class != records.ClassPrivate && r.Audience.Kind == policy.AudienceEveryone {
			al := albumOf(r)
			al.Owner = ""
			out[r.ID] = al
		}
	}
	return out, recs, nil
}

// ScreenAlbums lists the albums a shared screen is authorised to show, in the
// order given, leaving out any that is private, shared with fewer than the whole
// group, or gone. It runs with no account, so the caller must already have
// checked that the screen may show photos.
func (s *Service) ScreenAlbums(ctx context.Context, groupID string, ids []string) ([]Album, error) {
	have, recs, err := s.sharedAlbums(ctx, groupID, ids)
	if err != nil {
		return nil, err
	}
	count := map[string]int{}
	for _, r := range recs {
		if str(r.Payload, "kind") == kindPhoto {
			count[str(r.Payload, "album")]++
		}
	}
	out := []Album{}
	for _, id := range ids {
		if al, ok := have[id]; ok {
			al.Photos = count[id]
			out = append(out, al)
		}
	}
	return out, nil
}

// ScreenPhotos lists the photos in the authorised albums, album by album in the
// order given and newest first within each, at most MaxScreenPhotos. The author
// of a photo is left out.
func (s *Service) ScreenPhotos(ctx context.Context, groupID string, ids []string) ([]Photo, error) {
	have, recs, err := s.sharedAlbums(ctx, groupID, ids)
	if err != nil {
		return nil, err
	}
	by := map[string][]Photo{}
	for _, r := range recs {
		if str(r.Payload, "kind") != kindPhoto {
			continue
		}
		if _, ok := have[str(r.Payload, "album")]; !ok {
			continue
		}
		p := photoOf(r)
		p.Author = ""
		by[p.AlbumID] = append(by[p.AlbumID], p)
	}
	out := []Photo{}
	for _, id := range ids {
		l := by[id]
		sort.SliceStable(l, func(i, j int) bool { return l[i].Added.After(l[j].Added) })
		delete(by, id)
		out = append(out, l...)
	}
	if len(out) > MaxScreenPhotos {
		out = out[:MaxScreenPhotos]
	}
	return out, nil
}

// ScreenPhotoFile opens one picture for a shared screen, if the file belongs to
// a photo in an album the screen is authorised for. Anything else is "not found".
func (s *Service) ScreenPhotoFile(ctx context.Context, groupID string, ids []string, blobID string) (blobs.Blob, io.ReadCloser, error) {
	photos, err := s.ScreenPhotos(ctx, groupID, ids)
	if err != nil {
		return blobs.Blob{}, nil, err
	}
	for _, p := range photos {
		if p.BlobID == blobID {
			return s.Files.OpenAttachedFor(ctx, groupID, p.ID, blobID)
		}
	}
	return blobs.Blob{}, nil, ErrNotFound
}
