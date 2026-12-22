package feed

import (
	"context"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/ids"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// Comments and reactions are records of the feed family, shared with everyone
// in the group like the posts they belong to. Adding or taking back one's own
// needs the feed's interact permission; removing someone else's comment needs
// delete_shared. Proposed (spec 06M names comments and emoji reactions only).

// MaxCommentLength is the longest comment, in characters.
const MaxCommentLength = 1000

// ReactionKinds are the reactions a person can leave, in the order shown. The
// web shows each as an emoji; the server keeps these names.
var ReactionKinds = []string{"like", "love", "laugh", "wow", "sad", "thanks"}

func validReaction(k string) bool {
	for _, x := range ReactionKinds {
		if x == k {
			return true
		}
	}
	return false
}

// Comment is a comment on a post as its reader sees it.
type Comment struct {
	ID        string
	PostID    string
	Author    string // membership id
	Text      string
	Posted    time.Time
	CanRemove bool
}

// ReactionCount is how many people left one reaction on a post, and whether
// the viewer is one of them.
type ReactionCount struct {
	Kind  string
	Count int
	Mine  bool
}

func everyone() policy.Audience { return policy.Audience{Kind: policy.AudienceEveryone} }

// post loads a post the viewer may read.
func (s *Service) post(ctx context.Context, a Actor, id string) (records.Record, error) {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return records.Record{}, err
	}
	if r.Family != Family || str(r.Payload, "kind") != "post" {
		return records.Record{}, ErrNotFound
	}
	return r, nil
}

func str(p map[string]any, k string) string { v, _ := p[k].(string); return v }

// AddComment comments on a post the viewer can read.
func (s *Service) AddComment(ctx context.Context, a Actor, postID, text, changeID string) (Comment, error) {
	text = strings.TrimSpace(text)
	if text == "" || len([]rune(text)) > MaxCommentLength {
		return Comment{}, fmt.Errorf("%w: write between 1 and %d characters", ErrBad, MaxCommentLength)
	}
	if changeID == "" {
		return Comment{}, fmt.Errorf("%w: a change id is required", ErrBad)
	}
	if _, err := s.post(ctx, a, postID); err != nil {
		return Comment{}, err
	}
	res, err := s.Records.CreateGranted(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassShared, Audience: everyone(),
		Payload: map[string]any{"kind": "comment", "post": postID, "text": text}, ChangeID: changeID}, "interact")
	if err != nil {
		return Comment{}, err
	}
	c := commentOf(res.Record)
	c.CanRemove = true
	return c, nil
}

func commentOf(r records.Record) Comment {
	return Comment{ID: r.ID, PostID: str(r.Payload, "post"), Author: r.CreatedBy, Text: str(r.Payload, "text"), Posted: r.CreatedAt}
}

// Comments lists the comments on a post, oldest first.
func (s *Service) Comments(ctx context.Context, a Actor, postID string) ([]Comment, error) {
	if _, err := s.post(ctx, a, postID); err != nil {
		return nil, err
	}
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return nil, err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return nil, err
	}
	others, err := s.Records.Allowed(ctx, a, Family, "delete_shared")
	if err != nil {
		return nil, err
	}
	mayOwn, err := s.Records.Allowed(ctx, a, Family, "interact")
	if err != nil {
		return nil, err
	}
	out := []Comment{}
	for _, r := range recs {
		if str(r.Payload, "kind") != "comment" || str(r.Payload, "post") != postID {
			continue
		}
		c := commentOf(r)
		c.CanRemove = (c.Author == me && mayOwn) || others
		out = append(out, c)
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Posted.Before(out[j].Posted) })
	return out, nil
}

// DeleteComment removes a comment: the author's own, or anyone's with
// delete_shared.
func (s *Service) DeleteComment(ctx context.Context, a Actor, id string) error {
	r, err := s.Records.Get(ctx, a, id)
	if err != nil {
		return err
	}
	if r.Family != Family || str(r.Payload, "kind") != "comment" {
		return ErrNotFound
	}
	return s.Records.DeleteOwnGranted(ctx, a, id, "interact")
}

// React adds the viewer's reaction to a post; doing it twice changes nothing.
func (s *Service) React(ctx context.Context, a Actor, postID, kind string) error {
	if !validReaction(kind) {
		return fmt.Errorf("%w: unknown reaction", ErrBad)
	}
	if _, err := s.post(ctx, a, postID); err != nil {
		return err
	}
	mine, err := s.myReaction(ctx, a, postID, kind)
	if err != nil || mine != "" {
		return err
	}
	_, err = s.Records.CreateGranted(ctx, a, records.CreateInput{Family: Family, Schema: 1, Class: records.ClassShared, Audience: everyone(),
		Payload: map[string]any{"kind": "reaction", "post": postID, "reaction": kind}, ChangeID: ids.New("react", s.now())}, "interact")
	return err
}

// Unreact takes the viewer's reaction back; doing it twice changes nothing.
func (s *Service) Unreact(ctx context.Context, a Actor, postID, kind string) error {
	if !validReaction(kind) {
		return fmt.Errorf("%w: unknown reaction", ErrBad)
	}
	if _, err := s.post(ctx, a, postID); err != nil {
		return err
	}
	id, err := s.myReaction(ctx, a, postID, kind)
	if err != nil || id == "" {
		return err
	}
	return s.Records.DeleteOwnGranted(ctx, a, id, "interact")
}

// myReaction is the id of the viewer's own reaction of this kind, or "".
func (s *Service) myReaction(ctx context.Context, a Actor, postID, kind string) (string, error) {
	recs, err := s.Records.List(ctx, a, Family)
	if err != nil {
		return "", err
	}
	me, err := s.Records.MembershipOf(ctx, a)
	if err != nil {
		return "", err
	}
	for _, r := range recs {
		if str(r.Payload, "kind") == "reaction" && str(r.Payload, "post") == postID && str(r.Payload, "reaction") == kind && r.CreatedBy == me {
			return r.ID, nil
		}
	}
	return "", nil
}

// tally counts comments and reactions per post in one pass over the records.
func tally(recs []records.Record, me string) (comments map[string]int, reactions map[string][]ReactionCount) {
	comments = map[string]int{}
	counts := map[string]map[string]*ReactionCount{}
	for _, r := range recs {
		post := str(r.Payload, "post")
		switch str(r.Payload, "kind") {
		case "comment":
			comments[post]++
		case "reaction":
			k := str(r.Payload, "reaction")
			if counts[post] == nil {
				counts[post] = map[string]*ReactionCount{}
			}
			c := counts[post][k]
			if c == nil {
				c = &ReactionCount{Kind: k}
				counts[post][k] = c
			}
			c.Count++
			if r.CreatedBy == me {
				c.Mine = true
			}
		}
	}
	reactions = map[string][]ReactionCount{}
	for post, m := range counts {
		for _, k := range ReactionKinds {
			if c := m[k]; c != nil {
				reactions[post] = append(reactions[post], *c)
			}
		}
	}
	return comments, reactions
}

// CanInteract reports whether this member may comment and react.
func (s *Service) CanInteract(ctx context.Context, a Actor) (bool, error) {
	return s.Records.Allowed(ctx, a, Family, "interact")
}
