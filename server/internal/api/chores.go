package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/chores"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/rewards"
)

// ChoreService is the chore service the routes use.
type ChoreService interface {
	Configure(ctx context.Context, a records.Actor, taskID string, in chores.Settings) (chores.Settings, error)
	Settings(ctx context.Context, a records.Actor, taskID string) (chores.Settings, error)
	Retire(ctx context.Context, a records.Actor, taskID string) error
	List(ctx context.Context, a records.Actor, tab string, mine bool) ([]chores.Occurrence, error)
	Get(ctx context.Context, a records.Actor, id string) (chores.Occurrence, error)
	Complete(ctx context.Context, a records.Actor, id string, in chores.CompleteInput) (chores.Occurrence, error)
	Undo(ctx context.Context, a records.Actor, id string) (chores.Occurrence, error)
	Skip(ctx context.Context, a records.Actor, id, reason string) (chores.Occurrence, error)
	Claim(ctx context.Context, a records.Actor, id string) (chores.Occurrence, error)
	Release(ctx context.Context, a records.Actor, id string) (chores.Occurrence, error)
	Preview(ctx context.Context, a records.Actor, taskID string, count int) ([]chores.PreviewEntry, error)
	Substitute(ctx context.Context, a records.Actor, taskID, key, member string) error
	AddAbsence(ctx context.Context, a records.Actor, member, from, until, reason string) (chores.Absence, error)
	RemoveAbsence(ctx context.Context, a records.Actor, id string) error
	AwayHousehold(ctx context.Context, a records.Actor, from, until, reason string, except []string) (int, error)
	ReturnEarly(ctx context.Context, a records.Actor, id, day string) error
	Absences(ctx context.Context, a records.Actor) ([]chores.Absence, error)
	Pending(ctx context.Context, a records.Actor) ([]chores.PendingCredit, error)
	Fairness(ctx context.Context, a records.Actor, weekOf, measure string) (chores.Fairness, error)
	SetFairnessMeasure(ctx context.Context, a records.Actor, measure string) (string, error)
	Offer(ctx context.Context, a records.Actor, occID, recipient string, amount int, note, changeID string) (chores.Trade, error)
	Trades(ctx context.Context, a records.Actor) ([]chores.Trade, error)
	AcceptTrade(ctx context.Context, a records.Actor, id string) (chores.Trade, error)
	DeclineTrade(ctx context.Context, a records.Actor, id string) (chores.Trade, error)
	WithdrawTrade(ctx context.Context, a records.Actor, id string) (chores.Trade, error)
	ApproveTrade(ctx context.Context, a records.Actor, id string) (chores.Trade, error)
	RejectTrade(ctx context.Context, a records.Actor, id, reason string) (chores.Trade, error)
	ReverseTrade(ctx context.Context, a records.Actor, id, reason string) (chores.Trade, error)
	ApproveCompletion(ctx context.Context, a records.Actor, id string) (chores.Occurrence, error)
	DeclineCompletion(ctx context.Context, a records.Actor, id, reason string) (chores.Occurrence, error)
}

func optional(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func apiChoreSettings(s chores.Settings) ChoreSettings {
	open, due, retired, skip := s.OpensBeforeMin, s.DueAfterMin, s.Retired, s.SkipUnavailable
	adv := ChoreSettingsAdvance(s.Advance)
	out := ChoreSettings{ChoreId: &s.ChoreID, Mode: ChoreSettingsMode(s.Mode), Members: nonNil(s.Members), Zone: s.Zone, Start: s.Start, Rule: s.Rule,
		OpensBeforeMinutes: &open, DueAfterMinutes: &due, Retired: &retired, UpdatedAt: &s.UpdatedAt, Advance: &adv, SkipUnavailable: &skip, OnlyKinds: &s.OnlyKinds, ExceptKinds: &s.ExceptKinds, Essential: &s.Essential}
	if s.BonusBase > 0 || s.BonusStep > 0 || s.BonusMax > 0 {
		b := ChoreBonus{Base: &s.BonusBase, Step: &s.BonusStep, EveryMinutes: &s.BonusEveryMin, Max: &s.BonusMax}
		out.Bonus = &b
	}
	em, ew, in := s.EffortMin, s.EffortWeight, chores.InSeason(s.SeasonFrom, s.SeasonTo, time.Now().UTC().Format("2006-01-02T15:04:05"))
	out.EffortMinutes, out.EffortWeight, out.InSeason = &em, &ew, &in
	out.SeasonFrom, out.SeasonTo = optional(s.SeasonFrom), optional(s.SeasonTo)
	st, ra := s.Stars, s.RequiresApproval
	out.Stars, out.RequiresApproval = &st, &ra
	fb := s.FallbackAfterMin
	out.FallbackAfterMinutes = &fb
	if len(s.Weights) > 0 {
		w := s.Weights
		out.Weights = &w
	}
	return out
}

func stateOf[T ~string](v string) *T {
	if v == "" {
		return nil
	}
	t := T(v)
	return &t
}

func bonusPtr(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func assignedVia(v string) *ChoreOccurrenceAssignedVia {
	if v == "" {
		return nil
	}
	a := ChoreOccurrenceAssignedVia(v)
	return &a
}

func apiOccurrence(o chores.Occurrence) ChoreOccurrence {
	out := ChoreOccurrence{Id: o.ID, ChoreId: o.ChoreID, Title: o.Title, Key: o.Key, Assignee: optional(o.Assignee), Mode: modePtr(o.Mode), Stars: bonusPtr(o.Stars), Bonus: bonusPtr(o.Bonus), AssignedVia: assignedVia(o.AssignedVia), SubstituteFor: optional(o.SubstituteFor), Status: ChoreOccurrenceStatus(o.Status),
		StartsAt: o.StartsAt, DueAt: o.DueAt, OpensAt: o.OpensAt, Note: optional(o.Note)}
	if o.Completion != nil {
		c := o.Completion
		out.Completion = &ChoreCompletion{Id: c.ID, Performers: nonNil(c.Performers), RecordedBy: c.RecordedBy, OnBehalf: c.OnBehalf, Note: optional(c.Note), At: c.At, BonusStars: bonusPtr(c.BonusStars), Stars: bonusPtr(c.Stars), StarsState: stateOf[ChoreCompletionStarsState](c.StarsState), BonusState: stateOf[ChoreCompletionBonusState](c.BonusState)}
	}
	if len(o.History) > 0 {
		h := make([]ChoreEntry, 0, len(o.History))
		for _, e := range o.History {
			h = append(h, ChoreEntry{At: e.At, By: e.By, Action: ChoreEntryAction(e.Action), Note: optional(e.Note)})
		}
		out.History = &h
	}
	return out
}

func apiTrade(t chores.Trade) ChoreTrade {
	return ChoreTrade{Id: t.ID, OccurrenceId: t.OccurrenceID, ChoreId: t.ChoreID, Title: t.Title, Offerer: t.Offerer, Recipient: t.Recipient, Amount: bonusPtr(t.Amount),
		Status: ChoreTradeStatus(t.Status), NeedsGuardian: t.NeedsGuardian, Note: optional(t.Note), CreatedAt: t.CreatedAt, ExpiresAt: t.ExpiresAt,
		DecidedBy: optional(t.DecidedBy), DecidedAt: optional(t.DecidedAt), Responsible: t.Responsible}
}

func choreRoutes(mux *http.ServeMux, id Identity, gs Groups, cs ChoreService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, chores.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such chore")
		case errors.Is(err, chores.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, chores.ErrTaken), errors.Is(err, chores.ErrClosed), errors.Is(err, rewards.ErrInsufficient):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, chores.ErrNotYet):
			writeError(w, http.StatusTooEarly, err.Error())
		case errors.As(err, &res), errors.Is(err, chores.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	reply := func(w http.ResponseWriter, o chores.Occurrence, err error) {
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiOccurrence(o))
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks/{taskId}/chore", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		s, err := cs.Settings(r.Context(), a, r.PathValue("taskId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChoreSettings(s))
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/tasks/{taskId}/chore", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ChoreSettings
		if !decode(w, r, &in) {
			return
		}
		set := chores.Settings{Mode: string(in.Mode), Members: in.Members, Zone: in.Zone, Start: in.Start, Rule: in.Rule}
		if in.OpensBeforeMinutes != nil {
			set.OpensBeforeMin = *in.OpensBeforeMinutes
		}
		if in.DueAfterMinutes != nil {
			set.DueAfterMin = *in.DueAfterMinutes
		}
		if in.Weights != nil {
			set.Weights = *in.Weights
		}
		if in.Advance != nil {
			set.Advance = string(*in.Advance)
		}
		set.SkipUnavailable = in.SkipUnavailable == nil || *in.SkipUnavailable
		if in.OnlyKinds != nil {
			set.OnlyKinds = *in.OnlyKinds
		}
		if in.ExceptKinds != nil {
			set.ExceptKinds = *in.ExceptKinds
		}
		set.Essential = in.Essential != nil && *in.Essential
		if b := in.Bonus; b != nil {
			if b.Base != nil {
				set.BonusBase = *b.Base
			}
			if b.Step != nil {
				set.BonusStep = *b.Step
			}
			if b.EveryMinutes != nil {
				set.BonusEveryMin = *b.EveryMinutes
			}
			if b.Max != nil {
				set.BonusMax = *b.Max
			}
		}
		if in.Stars != nil {
			set.Stars = *in.Stars
		}
		set.RequiresApproval = in.RequiresApproval != nil && *in.RequiresApproval
		if in.SeasonFrom != nil {
			set.SeasonFrom = *in.SeasonFrom
		}
		if in.SeasonTo != nil {
			set.SeasonTo = *in.SeasonTo
		}
		if in.EffortMinutes != nil {
			set.EffortMin = *in.EffortMinutes
		}
		if in.EffortWeight != nil {
			set.EffortWeight = *in.EffortWeight
		}
		if in.FallbackAfterMinutes != nil {
			set.FallbackAfterMin = *in.FallbackAfterMinutes
		}
		s, err := cs.Configure(r.Context(), a, r.PathValue("taskId"), set)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChoreSettings(s))
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/tasks/{taskId}/chore", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := cs.Retire(r.Context(), a, r.PathValue("taskId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/chores/occurrences", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := cs.List(r.Context(), a, r.URL.Query().Get("tab"), r.URL.Query().Get("mine") == "true")
		if err != nil {
			fail(w, err)
			return
		}
		out := ChoreOccurrenceList{Occurrences: make([]ChoreOccurrence, 0, len(list))}
		for _, o := range list {
			out.Occurrences = append(out.Occurrences, apiOccurrence(o))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/chores/occurrences/{occurrenceId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		o, err := cs.Get(r.Context(), a, r.PathValue("occurrenceId"))
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/complete", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CompleteChoreRequest
		if !decode(w, r, &in) {
			return
		}
		c := chores.CompleteInput{ChangeID: in.ChangeId}
		if in.Note != nil {
			c.Note = *in.Note
		}
		if in.Performers != nil {
			c.Performers = *in.Performers
		}
		o, err := cs.Complete(r.Context(), a, r.PathValue("occurrenceId"), c)
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/undo", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		o, err := cs.Undo(r.Context(), a, r.PathValue("occurrenceId"))
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/claim", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		o, err := cs.Claim(r.Context(), a, r.PathValue("occurrenceId"))
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/release", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		o, err := cs.Release(r.Context(), a, r.PathValue("occurrenceId"))
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/skip", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SkipChoreRequest
		if r.ContentLength != 0 && !decode(w, r, &in) {
			return
		}
		reason := ""
		if in.Reason != nil {
			reason = *in.Reason
		}
		o, err := cs.Skip(r.Context(), a, r.PathValue("occurrenceId"), reason)
		reply(w, o, err)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/tasks/{taskId}/chore/preview", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		count := 7
		if v := r.URL.Query().Get("count"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "count is a number from 1 to 60")
				return
			}
			count = n
		}
		list, err := cs.Preview(r.Context(), a, r.PathValue("taskId"), count)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChorePreview{Entries: make([]ChorePreviewEntry, 0, len(list))}
		for _, e := range list {
			out.Entries = append(out.Entries, ChorePreviewEntry{Key: e.Key, StartsAt: e.StartsAt, Assignee: optional(e.Assignee), Source: ChorePreviewEntrySource(e.Source)})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/tasks/{taskId}/chore/substitute", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ChoreSubstituteRequest
		if !decode(w, r, &in) {
			return
		}
		if err := cs.Substitute(r.Context(), a, r.PathValue("taskId"), in.OccurrenceKey, in.Member); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/chores/absences", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := cs.Absences(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChoreAbsenceList{Absences: make([]ChoreAbsence, 0, len(list))}
		for _, x := range list {
			out.Absences = append(out.Absences, ChoreAbsence{Id: x.ID, MemberId: x.MemberID, From: x.From, Until: x.Until, Reason: optional(x.Reason)})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/absences", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in AddChoreAbsenceRequest
		if !decode(w, r, &in) {
			return
		}
		reason := ""
		if in.Reason != nil {
			reason = *in.Reason
		}
		x, err := cs.AddAbsence(r.Context(), a, in.MemberId, in.From, in.Until, reason)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, ChoreAbsence{Id: x.ID, MemberId: x.MemberID, From: x.From, Until: x.Until, Reason: optional(x.Reason)})
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/chores/absences/{absenceId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := cs.RemoveAbsence(r.Context(), a, r.PathValue("absenceId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/absences/household", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in HouseholdAwayRequest
		if !decode(w, r, &in) {
			return
		}
		reason := ""
		if in.Reason != nil {
			reason = *in.Reason
		}
		var except []string
		if in.Except != nil {
			except = *in.Except
		}
		n, err := cs.AwayHousehold(r.Context(), a, in.From, in.Until, reason, except)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, HouseholdAwayResult{People: n})
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/absences/{absenceId}/return", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ReturnFromChoreAbsenceRequest
		if r.ContentLength != 0 && !decode(w, r, &in) {
			return
		}
		day := ""
		if in.Day != nil {
			day = *in.Day
		}
		if err := cs.ReturnEarly(r.Context(), a, r.PathValue("absenceId"), day); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/chores/pending", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := cs.Pending(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := PendingChoreCreditList{Credits: make([]PendingChoreCredit, 0, len(list))}
		for _, c := range list {
			out.Credits = append(out.Credits, PendingChoreCredit{OccurrenceId: c.OccurrenceID, ChoreId: c.ChoreID, Title: c.Title, CompletionId: c.CompletionID, Performers: nonNil(c.Performers),
				Stars: bonusPtr(c.Stars), StarsPending: c.StarsPending, Bonus: bonusPtr(c.Bonus), BonusPending: c.BonusPending, At: c.At})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/approve", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		o, err := cs.ApproveCompletion(r.Context(), a, r.PathValue("occurrenceId"))
		reply(w, o, err)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/decline", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in DeclineRequest
		if !decode(w, r, &in) {
			return
		}
		o, err := cs.DeclineCompletion(r.Context(), a, r.PathValue("occurrenceId"), in.Reason)
		reply(w, o, err)
	}))
	tradeReply := func(w http.ResponseWriter, status int, t chores.Trade, err error) {
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, status, apiTrade(t))
	}
	mux.HandleFunc("GET /v1/groups/{groupId}/chores/trades", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := cs.Trades(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChoreTradeList{Trades: make([]ChoreTrade, 0, len(list))}
		for _, t := range list {
			out.Trades = append(out.Trades, apiTrade(t))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/chores/occurrences/{occurrenceId}/trade", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in OfferChoreTradeRequest
		if !decode(w, r, &in) {
			return
		}
		amount, note := 0, ""
		if in.Amount != nil {
			amount = *in.Amount
		}
		if in.Note != nil {
			note = *in.Note
		}
		t, err := cs.Offer(r.Context(), a, r.PathValue("occurrenceId"), in.Recipient, amount, note, in.ChangeId)
		tradeReply(w, http.StatusCreated, t, err)
	}))
	simple := func(action string, do func(ctx context.Context, a records.Actor, id string) (chores.Trade, error)) {
		mux.HandleFunc("POST /v1/groups/{groupId}/chores/trades/{tradeId}/"+action, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, true)
			if !ok {
				return
			}
			t, err := do(r.Context(), a, r.PathValue("tradeId"))
			tradeReply(w, http.StatusOK, t, err)
		}))
	}
	simple("accept", cs.AcceptTrade)
	simple("decline", cs.DeclineTrade)
	simple("withdraw", cs.WithdrawTrade)
	simple("approve", cs.ApproveTrade)
	withReason := func(action string, do func(ctx context.Context, a records.Actor, id, reason string) (chores.Trade, error)) {
		mux.HandleFunc("POST /v1/groups/{groupId}/chores/trades/{tradeId}/"+action, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, true)
			if !ok {
				return
			}
			var in ReasonRequest
			if !decode(w, r, &in) {
				return
			}
			t, err := do(r.Context(), a, r.PathValue("tradeId"), in.Reason)
			tradeReply(w, http.StatusOK, t, err)
		}))
	}
	withReason("reject", cs.RejectTrade)
	withReason("reverse", cs.ReverseTrade)
	mux.HandleFunc("GET /v1/groups/{groupId}/chores/fairness", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		f, err := cs.Fairness(r.Context(), a, r.URL.Query().Get("week"), r.URL.Query().Get("measure"))
		if err != nil {
			fail(w, err)
			return
		}
		out := ChoreFairness{From: f.From, To: f.To, Measure: ChoreFairnessMeasure(f.Measure), Members: make([]ChoreShare, 0, len(f.Members))}
		for _, m := range f.Members {
			out.Members = append(out.Members, ChoreShare{MemberId: m.MemberID, Assigned: m.Assigned, Completed: m.Completed, Missed: m.Missed, Value: m.Value, ExcusedDays: m.ExcusedDays, AvailableDays: m.AvailableDays})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/chores/fairness/measure", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in FairnessMeasure
		if !decode(w, r, &in) {
			return
		}
		m, err := cs.SetFairnessMeasure(r.Context(), a, string(in.Measure))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, FairnessMeasure{Measure: FairnessMeasureMeasure(m)})
	}))
}

func modePtr(m string) *ChoreOccurrenceMode {
	if m == "" {
		return nil
	}
	v := ChoreOccurrenceMode(m)
	return &v
}
