package maintenance

import (
	"context"
	"fmt"
	"sort"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

const typeDocument = "document"

// Document categories (06AE, IDEA-201).
var docCategories = map[string]bool{"manual": true, "warranty": true, "receipt": true, "photo": true, "scan": true, "link": true, "other": true}

// Attacher gives an uploaded file to a record (the stored files service).
type Attacher interface {
	Attach(ctx context.Context, a records.Actor, blobID, recordID string) error
}

// Document is a manual, warranty, receipt, scan, photo or web link kept with one
// or more assets. One file can serve several assets without being copied. A
// receipt is stored with the costs, so it is readable only by someone who may
// see costs (it follows Budget privacy); every other document is readable by
// anyone who may read the asset.
type Document struct {
	ID       string
	Revision int
	Assets   []string
	Title    string
	Category string
	Tags     []string
	URL      string // a web link, when the document is a link
	Blob     string // the stored file, when it is a file
	Notes    string
	Receipt  bool
}

// DocumentInput adds a document. Give a stored file (BlobID, already uploaded
// by the same person) or a web address, not both.
type DocumentInput struct {
	Assets          []string
	Title, Category string
	Tags            []string
	URL, BlobID     string
	Notes           string
	ChangeID        string
}

func documentOf(r records.Record) Document {
	return Document{ID: r.ID, Revision: r.Revision, Assets: strList(r.Payload["assets"]), Title: str(r.Payload, "title"), Category: str(r.Payload, "category"),
		Tags: strList(r.Payload["tags"]), URL: str(r.Payload, "url"), Blob: str(r.Payload, "blob"), Notes: str(r.Payload, "notes"), Receipt: r.Family == CostsFamily}
}

// AddDocument keeps a document with its assets.
func (s *Service) AddDocument(ctx context.Context, a Actor, in DocumentInput) (Document, error) {
	in.Title = strings.TrimSpace(in.Title)
	if in.Category == "" {
		in.Category = "other"
	}
	switch {
	case len(in.Assets) == 0 || len(in.Assets) > 20:
		return Document{}, fmt.Errorf("%w: name one asset, or up to 20", ErrBad)
	case in.Title == "" || !validText(in.Title, 120) || !docCategories[in.Category] || !validText(in.Notes, 1000) || len(in.Tags) > 20:
		return Document{}, fmt.Errorf("%w: give a title, and a category of manual, warranty, receipt, photo, scan, link or other", ErrBad)
	case (in.URL == "") == (in.BlobID == ""):
		return Document{}, fmt.Errorf("%w: give either a file or a web address", ErrBad)
	case in.URL != "" && !(strings.HasPrefix(in.URL, "https://") || strings.HasPrefix(in.URL, "http://")) || !validText(in.URL, 2000):
		return Document{}, fmt.Errorf("%w: a web address starts with https://", ErrBad)
	case in.BlobID != "" && s.Files == nil:
		return Document{}, fmt.Errorf("%w: files are not available here", ErrBad)
	}
	seen := map[string]bool{}
	for _, id := range in.Assets {
		if seen[id] {
			return Document{}, fmt.Errorf("%w: an asset is listed twice", ErrBad)
		}
		seen[id] = true
		if _, err := s.asset(ctx, a, id); err != nil {
			return Document{}, err
		}
	}
	tags := []any{}
	for _, t := range in.Tags {
		if t = strings.ToLower(strings.TrimSpace(t)); t != "" && validText(t, 40) {
			tags = append(tags, t)
		}
	}
	family := Family
	if in.Category == "receipt" {
		family = CostsFamily // receipts follow the cost permission
	}
	r, err := s.create(ctx, a, family, map[string]any{"type": typeDocument, "assets": toAny(in.Assets), "title": in.Title, "category": in.Category, "tags": tags,
		"url": in.URL, "blob": in.BlobID, "notes": in.Notes}, in.ChangeID)
	if err != nil {
		return Document{}, err
	}
	if in.BlobID != "" {
		if err := s.Files.Attach(ctx, a, in.BlobID, r.ID); err != nil {
			_ = s.Records.Delete(ctx, a, r.ID) // no document without its file
			return Document{}, fmt.Errorf("%w: that file could not be attached", ErrBad)
		}
	}
	return documentOf(r), nil
}

func toAny(l []string) []any {
	out := make([]any, 0, len(l))
	for _, x := range l {
		out = append(out, x)
	}
	return out
}

// LinkDocument adds another asset to a document, so one manual serves two
// assets without a second copy. Linking twice does nothing.
func (s *Service) LinkDocument(ctx context.Context, a Actor, docID, assetID string, base int, changeID string) (Document, error) {
	if _, err := s.asset(ctx, a, assetID); err != nil {
		return Document{}, err
	}
	r, err := s.Records.Get(ctx, a, docID)
	if err != nil || str(r.Payload, "type") != typeDocument {
		return Document{}, ErrNotFound
	}
	cur := documentOf(r)
	for _, x := range cur.Assets {
		if x == assetID {
			return cur, nil
		}
	}
	res, err := s.Records.Update(ctx, a, docID, base, map[string]any{"assets": toAny(append(cur.Assets, assetID))}, changeID)
	if err != nil {
		return Document{}, err
	}
	return documentOf(res.Record), nil
}

// Documents lists the documents the actor may read, for one asset (when asset is
// given) or across all, filtered by a search of title, tags, category and notes.
func (s *Service) Documents(ctx context.Context, a Actor, asset, query string) ([]Document, error) {
	var recs []records.Record
	for _, fam := range []string{Family, CostsFamily} {
		rs, err := s.Records.List(ctx, a, fam)
		if err != nil {
			return nil, err
		}
		recs = append(recs, rs...)
	}
	q := strings.ToLower(strings.TrimSpace(query))
	out := []Document{}
	for _, r := range recs {
		if str(r.Payload, "type") != typeDocument {
			continue
		}
		d := documentOf(r)
		if asset != "" {
			found := false
			for _, x := range d.Assets {
				found = found || x == asset
			}
			if !found {
				continue
			}
		}
		if q != "" && !strings.Contains(strings.ToLower(d.Title+" "+d.Category+" "+d.Notes+" "+strings.Join(d.Tags, " ")), q) {
			continue
		}
		out = append(out, d)
	}
	sort.Slice(out, func(i, j int) bool {
		if x, y := strings.ToLower(out[i].Title), strings.ToLower(out[j].Title); x != y {
			return x < y
		}
		return out[i].ID < out[j].ID
	})
	return out, nil
}

// RemoveDocument puts a document in the recycle bin, where it can be restored.
// Its file goes only when the bin is emptied for good (the file sweep removes
// files whose record is gone). Receipts need the cost permission to remove.
func (s *Service) RemoveDocument(ctx context.Context, a Actor, docID string) error {
	r, err := s.Records.Get(ctx, a, docID)
	if err != nil || str(r.Payload, "type") != typeDocument {
		return ErrNotFound
	}
	return s.Records.Delete(ctx, a, docID)
}
