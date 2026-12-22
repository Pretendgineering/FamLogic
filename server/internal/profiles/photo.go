package profiles

import (
	"context"
	"fmt"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// PhotoPurpose is what an uploaded profile or pet photo is called to the stored
// files service. A client crops the photo to a square first (pan, zoom, rotate)
// and uploads the result, so the server keeps exactly what every client shows.
const PhotoPurpose = "profile_photo"

// MaxPhotoBytes is the largest photo a card keeps. A cropped square is far
// smaller; this stops a full camera original being kept by mistake.
const MaxPhotoBytes = 2 << 20

// PhotoFiles is the part of the stored files service a card photo needs.
type PhotoFiles interface {
	Info(ctx context.Context, a records.Actor, id string) (blobs.Blob, error)
	Attach(ctx context.Context, a records.Actor, id, recordID string) error
	ForgetAttached(ctx context.Context, groupID, recordID, id string) error
}

// SetPhoto gives a card a photo, replaces it, or (with an empty blob id) takes
// it off. The file is one the actor just uploaded for this purpose. It is
// attached to the card, so whoever may read the card may read the photo, and the
// card's photo revision goes up so every client fetches the new one once. The
// replaced file is deleted. Same permission as editing the card.
func (s *Service) SetPhoto(ctx context.Context, a Actor, id string, base int, blobID, changeID string) (Person, error) {
	if s.Files == nil {
		return Person{}, fmt.Errorf("%w: photos are not available here", ErrBad)
	}
	p, me, err := s.card(ctx, a, id)
	if err != nil {
		return Person{}, err
	}
	if err := s.canEdit(ctx, a, me, p); err != nil {
		return Person{}, err
	}
	if changeID == "" {
		return Person{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	blobID = strings.TrimSpace(blobID)
	if blobID == p.Photo {
		return p, nil // nothing to change
	}
	if blobID != "" {
		b, err := s.Files.Info(ctx, a, blobID)
		if err != nil {
			return Person{}, fmt.Errorf("%w: that photo was not found", ErrBad)
		}
		if b.Purpose != PhotoPurpose || !strings.HasPrefix(b.ContentType, "image/") || b.Size > MaxPhotoBytes {
			return Person{}, fmt.Errorf("%w: a photo is an image of up to 2 MB, uploaded as a profile photo", ErrBad)
		}
		if err := s.Files.Attach(ctx, a, blobID, id); err != nil {
			return Person{}, fmt.Errorf("%w: that photo could not be attached", ErrBad)
		}
	}
	res, err := s.Records.UpdateGranted(ctx, a, id, base, map[string]any{"photo": blobID, "photo_rev": p.PhotoRev + 1}, changeID, "-")
	if err != nil {
		if blobID != "" {
			_ = s.Files.ForgetAttached(ctx, a.GroupID, id, blobID) // no orphan if the change was refused
		}
		return Person{}, err
	}
	if p.Photo != "" {
		_ = s.Files.ForgetAttached(ctx, a.GroupID, id, p.Photo)
	}
	return personOf(res.Record, me), nil
}

func num(p map[string]any, k string) float64 {
	switch v := p[k].(type) {
	case float64:
		return v
	case int:
		return float64(v)
	case int64:
		return float64(v)
	}
	return 0
}

// SetContactPhoto does for a contact what SetPhoto does for a card: attach the
// cropped square the actor just uploaded, replace the old one, or take it off. A
// contact is edited by its writer with edit_own and by anyone else with
// edit_shared, as for every record, and whoever may read the contact may read the
// photo.
func (s *Service) SetContactPhoto(ctx context.Context, a Actor, id string, base int, blobID, changeID string) (Contact, error) {
	if s.Files == nil {
		return Contact{}, fmt.Errorf("%w: photos are not available here", ErrBad)
	}
	if changeID == "" {
		return Contact{}, fmt.Errorf("%w: missing change id", ErrBad)
	}
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return Contact{}, err
	}
	if str(r.Payload, "type") != typeContact {
		return Contact{}, ErrNotFound
	}
	old := str(r.Payload, "photo")
	blobID = strings.TrimSpace(blobID)
	if blobID == old {
		return s.GetContact(ctx, a, id)
	}
	if blobID != "" {
		b, err := s.Files.Info(ctx, a, blobID)
		if err != nil {
			return Contact{}, fmt.Errorf("%w: that photo was not found", ErrBad)
		}
		if b.Purpose != PhotoPurpose || !strings.HasPrefix(b.ContentType, "image/") || b.Size > MaxPhotoBytes {
			return Contact{}, fmt.Errorf("%w: a photo is an image of up to 2 MB, uploaded as a profile photo", ErrBad)
		}
		if err := s.Files.Attach(ctx, a, blobID, id); err != nil {
			return Contact{}, fmt.Errorf("%w: that photo could not be attached", ErrBad)
		}
	}
	if _, err := s.Records.Update(ctx, a, id, base, map[string]any{"photo": blobID, "photo_rev": int(num(r.Payload, "photo_rev")) + 1}, changeID); err != nil {
		if blobID != "" {
			_ = s.Files.ForgetAttached(ctx, a.GroupID, id, blobID)
		}
		return Contact{}, err
	}
	if old != "" {
		_ = s.Files.ForgetAttached(ctx, a.GroupID, id, old)
	}
	return s.GetContact(ctx, a, id)
}
