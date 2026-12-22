package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/groups"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// PollService is the shared polls service the routes use.
type PollService interface {
	Create(ctx context.Context, a records.Actor, in polls.Input) (polls.Poll, error)
	Get(ctx context.Context, a records.Actor, id string) (polls.Poll, error)
	OnHost(ctx context.Context, a records.Actor, kind, hostID string) ([]polls.Poll, error)
	CanMake(ctx context.Context, a records.Actor) bool
	Vote(ctx context.Context, a records.Actor, pollID string, choices []string) (polls.Poll, error)
	AddOption(ctx context.Context, a records.Actor, pollID, text, changeID string) (polls.Poll, error)
	Close(ctx context.Context, a records.Actor, pollID, changeID string) (polls.Poll, error)
	Send(ctx context.Context, a records.Actor, pollID, destination, optionID string, params polls.SendParams) (polls.Poll, error)
	Delete(ctx context.Context, a records.Actor, id string) error
}

func sentTo(in []string) []string {
	if in == nil {
		return []string{}
	}
	return in
}

func apiPoll(p polls.Poll) Poll {
	out := Poll{Id: p.ID, Revision: p.Revision, HostKind: p.HostKind, HostId: p.HostID, Owner: p.Owner, Question: p.Question, Multiple: p.Multiple, Anonymous: p.Anonymous,
		Results: PollResults(p.Results), AllowAdd: p.AllowAdd, Closed: p.Closed, Created: p.Created, Voted: p.Voted, MyChoices: p.MyChoices,
		ResultsVisible: p.ResultsVisible, VoterCount: p.VoterCount, CanVote: p.CanVote, CanClose: p.CanClose, SentTo: sentTo(p.SentTo), Options: make([]PollOption, 0, len(p.Options))}
	if out.MyChoices == nil {
		out.MyChoices = []string{}
	}
	if t, err := time.Parse(time.RFC3339, p.Closes); err == nil {
		out.Closes = &t
	}
	if t, err := time.Parse(time.RFC3339, p.ClosedAt); err == nil {
		out.ClosedAt = &t
	}
	for _, o := range p.Options {
		po := PollOption{Id: o.ID, Text: o.Text, AddedBy: o.AddedBy, Votes: o.Votes}
		if len(o.Voters) > 0 {
			v := o.Voters
			po.Voters = &v
		}
		out.Options = append(out.Options, po)
	}
	return out
}

func pollRoutes(mux *http.ServeMux, id Identity, gs Groups, ps PollService) {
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
		case errors.Is(err, polls.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such poll")
		case errors.Is(err, polls.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, polls.ErrAlreadySent):
			writeError(w, http.StatusConflict, "this poll's result has already been sent there")
		case errors.Is(err, polls.ErrClosed):
			writeError(w, http.StatusConflict, "this poll has closed")
		case errors.As(err, &res), errors.Is(err, polls.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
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
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}

	route("GET "+g+"/polls", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		host := r.URL.Query().Get("hostId")
		if host == "" {
			writeError(w, http.StatusBadRequest, "say which host with hostId")
			return
		}
		list, err := ps.OnHost(r.Context(), a, r.URL.Query().Get("hostKind"), host)
		if err != nil {
			fail(w, err)
			return
		}
		out := PollList{Polls: make([]Poll, 0, len(list)), CanMake: ps.CanMake(r.Context(), a)}
		for _, p := range list {
			out.Polls = append(out.Polls, apiPoll(p))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+g+"/polls", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in CreatePollRequest
		if !decode(w, r, &in) {
			return
		}
		pi := polls.Input{HostID: in.HostId, Question: in.Question, Options: in.Options, ChangeID: in.ChangeId}
		if in.HostKind != nil {
			pi.HostKind = *in.HostKind
		}
		if in.Multiple != nil {
			pi.Multiple = *in.Multiple
		}
		if in.Anonymous != nil {
			pi.Anonymous = *in.Anonymous
		}
		if in.AllowAdd != nil {
			pi.AllowAdd = *in.AllowAdd
		}
		if in.Results != nil {
			pi.Results = string(*in.Results)
		}
		if in.Closes != nil {
			pi.Closes = in.Closes.UTC().Format(time.RFC3339)
		}
		p, err := ps.Create(r.Context(), a, pi)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiPoll(p))
	})
	route("GET "+g+"/polls/{pollId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		p, err := ps.Get(r.Context(), a, r.PathValue("pollId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiPoll(p))
	})
	route("DELETE "+g+"/polls/{pollId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ps.Delete(r.Context(), a, r.PathValue("pollId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("PUT "+g+"/polls/{pollId}/vote", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in PollVoteRequest
		if !decode(w, r, &in) {
			return
		}
		p, err := ps.Vote(r.Context(), a, r.PathValue("pollId"), in.Choices)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiPoll(p))
	})
	route("POST "+g+"/polls/{pollId}/options", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddPollOptionRequest
		if !decode(w, r, &in) {
			return
		}
		p, err := ps.AddOption(r.Context(), a, r.PathValue("pollId"), in.Text, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiPoll(p))
	})
	route("POST "+g+"/polls/{pollId}/close", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ClosePollRequest
		if !decode(w, r, &in) {
			return
		}
		p, err := ps.Close(r.Context(), a, r.PathValue("pollId"), in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiPoll(p))
	})
	route("POST "+g+"/polls/{pollId}/send", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in SendPollRequest
		if !decode(w, r, &in) {
			return
		}
		str := func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		}
		p, err := ps.Send(r.Context(), a, r.PathValue("pollId"), string(in.Destination), str(in.OptionId), polls.SendParams{
			Day: str(in.Day), Slot: str(in.Slot), CalendarID: str(in.CalendarId), Start: str(in.Start), End: str(in.End), Zone: str(in.Zone)})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiPoll(p))
	})
}
