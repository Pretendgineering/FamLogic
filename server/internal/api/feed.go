package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// FeedService is the Family Feed service the routes use.
type FeedService interface {
	CreatePost(ctx context.Context, a records.Actor, in feed.PostInput) (feed.Post, error)
	Posts(ctx context.Context, a records.Actor, before time.Time, limit int) ([]feed.Post, error)
	DeletePost(ctx context.Context, a records.Actor, id string) error
	CanPost(ctx context.Context, a records.Actor) (bool, error)
	CanInteract(ctx context.Context, a records.Actor) (bool, error)
	Activity(ctx context.Context, a records.Actor, before int64, limit int) (feed.ActivityPage, error)
	AddComment(ctx context.Context, a records.Actor, postID, text, changeID string) (feed.Comment, error)
	Comments(ctx context.Context, a records.Actor, postID string) ([]feed.Comment, error)
	DeleteComment(ctx context.Context, a records.Actor, id string) error
	React(ctx context.Context, a records.Actor, postID, kind string) error
	Unreact(ctx context.Context, a records.Actor, postID, kind string) error
}

func apiFeedComment(c feed.Comment) FeedComment {
	return FeedComment{Id: c.ID, PostId: c.PostID, Author: c.Author, Text: c.Text, Posted: c.Posted, CanRemove: c.CanRemove}
}

func apiFeedPost(p feed.Post) FeedPost {
	out := FeedPost{AuthorName: optString(p.AuthorName), Id: p.ID, Revision: p.Revision, Author: p.Author, Text: p.Text, Pinned: p.Pinned, Posted: p.Posted, CanRemove: p.CanRemove, Comments: p.Comments, Reactions: make([]FeedReaction, 0, len(p.Reactions))}
	for _, r := range p.Reactions {
		out.Reactions = append(out.Reactions, FeedReaction{Kind: FeedReactionKind(r.Kind), Count: r.Count, Mine: r.Mine})
	}
	if p.Expires != "" {
		if t, err := time.Parse(time.RFC3339, p.Expires); err == nil {
			out.Expires = &t
		}
	}
	return out
}

func feedRoutes(mux *http.ServeMux, id Identity, gs Groups, fs FeedService) {
	resolve := func(w http.ResponseWriter, r *http.Request, p identity.Principal, write bool) (records.Actor, bool) {
		sum, err := gs.Switch(r.Context(), p.AccountID, r.PathValue("groupId"))
		if errors.Is(err, groups.ErrNotFound) {
			writeError(w, http.StatusNotFound, "no such group")
			return records.Actor{}, false
		}
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return records.Actor{}, false
		}
		if sum.Suspended || sum.DeletionState != "" {
			writeError(w, http.StatusForbidden, "you cannot use this group right now")
			return records.Actor{}, false
		}
		if write && sum.Archived {
			writeError(w, http.StatusConflict, "this group is archived and read-only")
			return records.Actor{}, false
		}
		return records.Actor{AccountID: p.AccountID, GroupID: sum.GroupID}, true
	}
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, feed.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such post")
		case errors.Is(err, feed.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, feed.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	route := func(pattern string, write bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	const g = "/v1/groups/{groupId}/feed/posts"

	route("GET /v1/groups/{groupId}/feed/activity", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var before int64
		if v := r.URL.Query().Get("before"); v != "" {
			n, err := atoi(v)
			if err != nil || n < 0 {
				writeError(w, http.StatusBadRequest, "before must be a number")
				return
			}
			before = int64(n)
		}
		limit := 0
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := atoi(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "limit must be a number")
				return
			}
			limit = n
		}
		page, err := fs.Activity(r.Context(), a, before, limit)
		if err != nil {
			fail(w, err)
			return
		}
		out := FeedActivityList{Items: make([]FeedActivity, 0, len(page.Items))}
		for _, it := range page.Items {
			out.Items = append(out.Items, FeedActivity{Seq: it.Seq, At: it.At, Kind: FeedActivityKind(it.Kind), RecordId: it.RecordID, Title: it.Title, Actor: it.Actor})
		}
		if page.Next > 0 {
			n := page.Next
			out.Next = &n
		}
		writeJSON(w, http.StatusOK, out)
	})

	route("GET "+g, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var before time.Time
		if v := r.URL.Query().Get("before"); v != "" {
			t, err := time.Parse(time.RFC3339Nano, v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "before must be a date and time")
				return
			}
			before = t
		}
		limit := 0
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := atoi(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "limit must be a number")
				return
			}
			limit = n
		}
		list, err := fs.Posts(r.Context(), a, before, limit)
		if err != nil {
			fail(w, err)
			return
		}
		can, err := fs.CanPost(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		talk, err := fs.CanInteract(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := FeedPostList{Posts: make([]FeedPost, 0, len(list)), CanPost: can, CanInteract: talk}
		for _, p := range list {
			out.Posts = append(out.Posts, apiFeedPost(p))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateFeedPostRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		pi := feed.PostInput{Text: in.Text, ChangeID: in.ChangeId}
		if in.Pinned != nil {
			pi.Pinned = *in.Pinned
		}
		if in.Expires != nil {
			pi.Expires = in.Expires.UTC().Format(time.RFC3339)
		}
		p, err := fs.CreatePost(r.Context(), a, pi)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiFeedPost(p))
	})
	route("GET "+g+"/{postId}/comments", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := fs.Comments(r.Context(), a, r.PathValue("postId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := FeedCommentList{Comments: make([]FeedComment, 0, len(list))}
		for _, c := range list {
			out.Comments = append(out.Comments, apiFeedComment(c))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/{postId}/comments", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateFeedCommentRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		c, err := fs.AddComment(r.Context(), a, r.PathValue("postId"), in.Text, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiFeedComment(c))
	})
	route("DELETE /v1/groups/{groupId}/feed/comments/{commentId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := fs.DeleteComment(r.Context(), a, r.PathValue("commentId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("PUT "+g+"/{postId}/reactions/{kind}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := fs.React(r.Context(), a, r.PathValue("postId"), r.PathValue("kind")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("DELETE "+g+"/{postId}/reactions/{kind}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := fs.Unreact(r.Context(), a, r.PathValue("postId"), r.PathValue("kind")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("DELETE "+g+"/{postId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := fs.DeletePost(r.Context(), a, r.PathValue("postId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func atoi(s string) (int, error) {
	n := 0
	if s == "" {
		return 0, errors.New("empty")
	}
	for _, c := range s {
		if c < '0' || c > '9' {
			return 0, errors.New("not a number")
		}
		n = n*10 + int(c-'0')
		if n > 1_000_000 {
			return 0, errors.New("too large")
		}
	}
	return n, nil
}

func optString(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

// FeedSettingsService is the per-group Feed settings as the routes use them.
type FeedSettingsService interface {
	Settings(ctx context.Context, a records.Actor) (feed.Settings, error)
	SetActivityDays(ctx context.Context, a records.Actor, days int) (feed.Settings, error)
}

// FeedKindSettingsService is the optional per-kind windows; a service without it leaves them out.
type FeedKindSettingsService interface {
	SetKindDays(ctx context.Context, a records.Actor, kinds map[string]int) (feed.Settings, error)
}

func apiFeedSettings(s feed.Settings) FeedSettings {
	out := FeedSettings{ActivityDays: s.ActivityDays, Options: append([]int{}, feed.ActivityWindows...), CanChange: s.CanChange}
	if len(s.KindDays) > 0 {
		k := map[string]int{}
		for kind, d := range s.KindDays {
			k[kind] = d
		}
		out.KindDays = &k
	}
	return out
}

func feedSettingsRoutes(mux *http.ServeMux, id Identity, gs Groups, fs FeedSettingsService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, feed.ErrNotAllowed), errors.Is(err, records.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, feed.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/feed/settings", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		s, err := fs.Settings(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiFeedSettings(s))
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/feed/settings", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SetFeedSettingsRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		s, err := fs.SetActivityDays(r.Context(), a, in.ActivityDays)
		if err != nil {
			fail(w, err)
			return
		}
		if ks, ok := fs.(FeedKindSettingsService); ok && in.KindDays != nil {
			if s, err = ks.SetKindDays(r.Context(), a, *in.KindDays); err != nil {
				fail(w, err)
				return
			}
		}
		writeJSON(w, http.StatusOK, apiFeedSettings(s))
	}))
}

// FeedMemoriesService is the Memories side of the Feed: the person's own look back at earlier years.
type FeedMemoriesService interface {
	Memories(ctx context.Context, a records.Actor, date, zone string) (feed.MemoryList, error)
	MemorySettings(ctx context.Context, a records.Actor) (feed.MemorySettings, error)
	SetMemorySettings(ctx context.Context, a records.Actor, in feed.MemorySettings) (feed.MemorySettings, error)
}

func apiFeedMemorySettings(m feed.MemorySettings) FeedMemorySettings {
	nz := func(v []string) []string {
		if v == nil {
			return []string{}
		}
		return v
	}
	return FeedMemorySettings{Enabled: m.Enabled, HiddenPosts: nz(m.HiddenPosts), HiddenPeople: nz(m.HiddenPeople), HiddenDates: nz(m.HiddenDates)}
}

func feedMemoriesRoutes(mux *http.ServeMux, id Identity, gs Groups, fs FeedMemoriesService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, feed.ErrNotAllowed), errors.Is(err, records.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, feed.ErrBad):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/feed/memories", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		m, err := fs.Memories(r.Context(), a, r.URL.Query().Get("date"), r.URL.Query().Get("zone"))
		if err != nil {
			fail(w, err)
			return
		}
		out := FeedMemories{Enabled: m.Enabled, Posts: make([]FeedPost, 0, len(m.Posts))}
		for _, post := range m.Posts {
			out.Posts = append(out.Posts, apiFeedPost(post))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/feed/memories/settings", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		m, err := fs.MemorySettings(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiFeedMemorySettings(m))
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/feed/memories/settings", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in FeedMemorySettings
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		m, err := fs.SetMemorySettings(r.Context(), a, feed.MemorySettings{Enabled: in.Enabled, HiddenPosts: in.HiddenPosts, HiddenPeople: in.HiddenPeople, HiddenDates: in.HiddenDates})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiFeedMemorySettings(m))
	}))
}
