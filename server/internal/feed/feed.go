// Package feed is the Family Feed (spec 06M, 06N). A member post is a shared
// record in the "feed" family, so who can read, post and remove follows the
// group's permissions; nothing is copied anywhere else.
package feed

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Family is the record family and the permission area.
const Family = "feed"

// MaxPostLength is the longest post text, in characters.
const MaxPostLength = 4000

// Errors.
var (
	ErrBad        = errors.New("that post is not valid")
	ErrNotAllowed = records.ErrNotAllowed
	ErrNotFound   = records.ErrNotFound
)

// Actor is who is acting, in one group.
type Actor = records.Actor

// Service holds the feed.
type Service struct {
	Records *records.Service
	Now     func() time.Time
	// DB holds the per-group Feed settings; without it every group keeps the default window.
	DB *sql.DB
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now().UTC()
	}
	return time.Now().UTC()
}

// Post is a member post as its reader sees it.
type Post struct {
	ID       string
	Revision int
	Author   string // the author's membership id
	// AuthorName is the author's first name; set only for a shared screen, which is never told who the author is by id.
	AuthorName string
	Text       string
	Pinned     bool
	Expires    string // RFC 3339, empty when it does not expire
	Posted     time.Time
	// CanRemove says whether this member may remove the post: their own, or anyone's with delete_shared.
	CanRemove bool
	// Comments is how many comments the post has; Reactions says how many people left each reaction.
	Comments  int
	Reactions []ReactionCount
}

// PostInput is a new post. Pinned and Expires need the same permission as
// posting; an expiry must be in the future.
type PostInput struct {
	Text     string
	Pinned   bool
	Expires  string
	ChangeID string
}

// CreatePost adds a post for the whole group, visible to every member who can
// read the feed. A post for fewer people is a later task.
func (s *Service) CreatePost(ctx context.Context, a Actor, in PostInput) (Post, error) {
	text := strings.TrimSpace(in.Text)
	if text == "" || len([]rune(text)) > MaxPostLength {
		return Post{}, fmt.Errorf("%w: write between 1 and %d characters", ErrBad, MaxPostLength)
	}
	if in.Expires != "" {
		t, err := time.Parse(time.RFC3339, in.Expires)
		if err != nil || !t.After(s.now()) {
			return Post{}, fmt.Errorf("%w: an expiry must be a time in the future", ErrBad)
		}
	}
	if in.ChangeID == "" {
		return Post{}, fmt.Errorf("%w: a change id is required", ErrBad)
	}
	res, err := s.Records.Create(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassShared,
		Audience: policy.Audience{Kind: policy.AudienceEveryone}, ChangeID: in.ChangeID,
		Payload: map[string]any{"kind": "post", "text": text, "pinned": in.Pinned, "expires": in.Expires}})
	if err != nil {
		return Post{}, err
	}
	p := postOf(res.Record)
	p.CanRemove = true // the author may always remove their own post
	return p, nil
}

func postOf(r records.Record) Post {
	p := r.Payload
	str := func(k string) string { v, _ := p[k].(string); return v }
	pinned, _ := p["pinned"].(bool)
	return Post{ID: r.ID, Revision: r.Revision, Author: r.OwnerID, Text: str("text"), Pinned: pinned, Expires: str("expires"), Posted: r.CreatedAt}
}

// Posts lists the posts this member may read, pinned first and then newest
// first. A post past its expiry is left out; it stays stored until retention
// removes it. Before and Limit page through older posts.
func (s *Service) Posts(ctx context.Context, a Actor, before time.Time, limit int) ([]Post, error) {
	if limit <= 0 || limit > 100 {
		limit = 50
	}
	out, err := s.readable(ctx, a, before)
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return out[i].Posted.After(out[j].Posted)
	})
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

// readable is every post this member may read that has not expired (older than before when given),
// in no particular order.
func (s *Service) readable(ctx context.Context, a Actor, before time.Time) ([]Post, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	now := s.now()
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, err
	}
	own, err := s.Records.Allowed(ctx, a, Family, "delete_own")
	if err != nil {
		return nil, err
	}
	others, err := s.Records.Allowed(ctx, a, Family, "delete_shared")
	if err != nil {
		return nil, err
	}
	comments, reactions := tally(recs, me)
	var out []Post
	for _, r := range recs {
		if k, _ := r.Payload["kind"].(string); k != "post" {
			continue
		}
		p := postOf(r)
		p.CanRemove = (p.Author == me && own) || others
		p.Comments, p.Reactions = comments[p.ID], reactions[p.ID]
		if p.Expires != "" {
			if t, err := time.Parse(time.RFC3339, p.Expires); err == nil && !t.After(now) {
				continue
			}
		}
		if !before.IsZero() && !p.Posted.Before(before) {
			continue
		}
		out = append(out, p)
	}
	return out, nil
}

// CanPost reports whether this member may post to the feed.
func (s *Service) CanPost(ctx context.Context, a Actor) (bool, error) {
	return s.Records.Allowed(ctx, a, Family, "create_shared")
}

// DeletePost removes a post. Its author can always remove it; anyone else
// needs the delete_shared permission on the feed, which Records checks.
func (s *Service) DeletePost(ctx context.Context, a Actor, id string) error {
	return s.Records.Delete(ctx, a, id)
}

// MaxScreenPosts is the most posts a shared screen is told about.
const MaxScreenPosts = 20

// ScreenPosts lists the group's current posts for a shared screen, pinned first and then
// newest first. It runs with no account, so the caller must already have checked that the
// screen may show the feed. A screen is told the author's first name only, never who the
// author is by id, and sees no comments, reactions or removal rights. Private posts,
// posts for fewer than the whole group and expired posts never reach it.
func (s *Service) ScreenPosts(ctx context.Context, groupID string) ([]Post, error) {
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return nil, err
	}
	names, err := s.firstNames(ctx, groupID)
	if err != nil {
		return nil, err
	}
	now := s.now()
	var out []Post
	for _, r := range recs {
		if k, _ := r.Payload["kind"].(string); k != "post" || r.Class == records.ClassPrivate || r.Audience.Kind != policy.AudienceEveryone {
			continue
		}
		p := postOf(r)
		if p.Expires != "" {
			if t, err := time.Parse(time.RFC3339, p.Expires); err == nil && !t.After(now) {
				continue
			}
		}
		p.AuthorName = names[p.Author]
		p.Author = ""
		out = append(out, p)
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Pinned != out[j].Pinned {
			return out[i].Pinned
		}
		return out[i].Posted.After(out[j].Posted)
	})
	if len(out) > MaxScreenPosts {
		out = out[:MaxScreenPosts]
	}
	return out, nil
}

// firstNames maps each current member's id to the first word of their display name.
func (s *Service) firstNames(ctx context.Context, groupID string) (map[string]string, error) {
	rows, err := s.Records.DB.QueryContext(ctx, `SELECT id, display_name FROM memberships WHERE group_id = ?`, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, name string
		if err := rows.Scan(&id, &name); err != nil {
			return nil, err
		}
		if f := strings.Fields(name); len(f) > 0 {
			out[id] = f[0]
		}
	}
	return out, rows.Err()
}
