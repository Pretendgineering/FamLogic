package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/board"
	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// BoardService is the Bulletin Board service the routes use.
type BoardService interface {
	CreateBoard(ctx context.Context, a records.Actor, in board.BoardInput) (board.Board, error)
	Boards(ctx context.Context, a records.Actor) ([]board.Board, error)
	DeleteBoard(ctx context.Context, a records.Actor, id string) error
	CreateNotice(ctx context.Context, a records.Actor, in board.NoticeInput) (board.Notice, error)
	Notices(ctx context.Context, a records.Actor, boardID string) ([]board.Notice, error)
	DeleteNotice(ctx context.Context, a records.Actor, id string) error
	Acknowledge(ctx context.Context, a records.Actor, noticeID string) error
	CanInteract(ctx context.Context, a records.Actor) (bool, error)
	CanMake(ctx context.Context, a records.Actor) (shared, private bool, err error)
}

// BoardTakenDownService lists the notices taken down in the last 30 days and puts them back.
type BoardTakenDownService interface {
	TakenDown(ctx context.Context, a records.Actor, boardID string) ([]board.Notice, error)
	PutBack(ctx context.Context, a records.Actor, id string) error
}

// BoardArchiveService lists the expired notices of a board. A board service that has it gets the archive route.
type BoardArchiveService interface {
	Archived(ctx context.Context, a records.Actor, boardID string) ([]board.Notice, error)
}

func apiBoard(b board.Board) Board {
	aud := CalendarAudience{Kind: CalendarAudienceKind(b.Audience.Kind)}
	if len(b.Audience.IDs) > 0 {
		ids := b.Audience.IDs
		aud.Ids = &ids
	}
	return Board{Id: b.ID, Revision: b.Revision, Name: b.Name, Owner: b.Owner, Private: b.Private, Audience: aud, CanPost: b.CanPost, CanRemove: b.CanRemove}
}

func apiNotice(n board.Notice) BoardNotice {
	out := BoardNotice{Id: n.ID, Revision: n.Revision, BoardId: n.BoardID, Author: n.Author, Title: n.Title, Text: n.Text, Priority: BoardNoticePriority(n.Priority), Pinned: n.Pinned, Posted: n.Posted, CanRemove: n.CanRemove, Required: n.Required, Acknowledged: n.Acknowledged, AcknowledgedBy: append([]string{}, n.AcknowledgedBy...)}
	if n.Expires != "" {
		if t, err := time.Parse(time.RFC3339, n.Expires); err == nil {
			out.Expires = &t
		}
	}
	if n.AckDeadline != "" {
		if t, err := time.Parse(time.RFC3339, n.AckDeadline); err == nil {
			out.AckDeadline = &t
		}
	}
	if n.Event != "" {
		ev, at, off := n.Event, BoardNoticeEventAt(n.EventAt), n.EventOffset
		out.Event, out.EventAt, out.EventOffsetMinutes = &ev, &at, &off
	}
	return out
}

func boardRoutes(mux *http.ServeMux, id Identity, gs Groups, bs BoardService) {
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
		case errors.Is(err, board.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such board or notice")
		case errors.Is(err, board.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, board.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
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
	const g = "/v1/groups/{groupId}"
	audience := func(in *CalendarAudience) *policy.Audience {
		if in == nil {
			return nil
		}
		a := policy.Audience{Kind: string(in.Kind)}
		if in.Ids != nil {
			a.IDs = *in.Ids
		}
		return &a
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}

	route("GET "+g+"/boards", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := bs.Boards(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		shared, private, err := bs.CanMake(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := BoardList{Boards: make([]Board, 0, len(list)), CanMakeShared: shared, CanMakePrivate: private}
		for _, x := range list {
			out.Boards = append(out.Boards, apiBoard(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/boards", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateBoardRequest
		if !decode(w, r, &in) {
			return
		}
		x, err := bs.CreateBoard(r.Context(), a, board.BoardInput{Name: in.Name, Audience: audience(in.Audience), ChangeID: in.ChangeId})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiBoard(x))
	})
	route("DELETE "+g+"/boards/{boardId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := bs.DeleteBoard(r.Context(), a, r.PathValue("boardId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+g+"/boards/{boardId}/notices", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := bs.Notices(r.Context(), a, r.PathValue("boardId"))
		if err != nil {
			fail(w, err)
			return
		}
		can, err := bs.CanInteract(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := BoardNoticeList{Notices: make([]BoardNotice, 0, len(list)), CanInteract: can}
		for _, n := range list {
			out.Notices = append(out.Notices, apiNotice(n))
		}
		writeJSON(w, http.StatusOK, out)
	})
	if ar, ok := bs.(BoardArchiveService); ok {
		route("GET "+g+"/boards/{boardId}/notices/archive", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			list, err := ar.Archived(r.Context(), a, r.PathValue("boardId"))
			if err != nil {
				fail(w, err)
				return
			}
			can, err := bs.CanInteract(r.Context(), a)
			if err != nil {
				fail(w, err)
				return
			}
			out := BoardNoticeList{Notices: make([]BoardNotice, 0, len(list)), CanInteract: can}
			for _, n := range list {
				out.Notices = append(out.Notices, apiNotice(n))
			}
			writeJSON(w, http.StatusOK, out)
		})
	}
	if td, ok := bs.(BoardTakenDownService); ok {
		route("GET "+g+"/boards/{boardId}/notices/taken-down", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			list, err := td.TakenDown(r.Context(), a, r.PathValue("boardId"))
			if err != nil {
				fail(w, err)
				return
			}
			can, err := bs.CanInteract(r.Context(), a)
			if err != nil {
				fail(w, err)
				return
			}
			out := BoardNoticeList{Notices: make([]BoardNotice, 0, len(list)), CanInteract: can}
			for _, n := range list {
				out.Notices = append(out.Notices, apiNotice(n))
			}
			writeJSON(w, http.StatusOK, out)
		})
		route("POST "+g+"/notices/{noticeId}/restore", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			if err := td.PutBack(r.Context(), a, r.PathValue("noticeId")); err != nil {
				fail(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
	}
	route("POST "+g+"/boards/{boardId}/notices", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreateBoardNoticeRequest
		if !decode(w, r, &in) {
			return
		}
		ni := board.NoticeInput{BoardID: r.PathValue("boardId"), Text: in.Text, ChangeID: in.ChangeId, Notify: in.Notify == nil || *in.Notify}
		if in.Title != nil {
			ni.Title = *in.Title
		}
		if in.Priority != nil {
			ni.Priority = string(*in.Priority)
		}
		if in.Pinned != nil {
			ni.Pinned = *in.Pinned
		}
		if in.Required != nil {
			ni.Required = *in.Required
		}
		if in.Expires != nil {
			ni.Expires = in.Expires.UTC().Format(time.RFC3339)
		}
		if in.AckDeadline != nil {
			ni.AckDeadline = in.AckDeadline.UTC().Format(time.RFC3339)
		}
		if in.Event != nil {
			ni.Event = *in.Event
		}
		if in.EventAt != nil {
			ni.EventAt = string(*in.EventAt)
		}
		if in.EventOffsetMinutes != nil {
			ni.EventOffset = *in.EventOffsetMinutes
		}
		n, err := bs.CreateNotice(r.Context(), a, ni)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiNotice(n))
	})
	route("PUT "+g+"/notices/{noticeId}/acknowledge", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := bs.Acknowledge(r.Context(), a, r.PathValue("noticeId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("DELETE "+g+"/notices/{noticeId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := bs.DeleteNotice(r.Context(), a, r.PathValue("noticeId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
