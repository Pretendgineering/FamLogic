package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/rewards"
)

// RewardService is the star ledger and reward catalog the routes use.
type RewardService interface {
	Catalog(ctx context.Context, a records.Actor, withRetired bool) ([]rewards.Item, error)
	AddItem(ctx context.Context, a records.Actor, title string, cost int, approval string) (rewards.Item, error)
	RetireItem(ctx context.Context, a records.Actor, id string) error
	Balance(ctx context.Context, a records.Actor, member string) (string, int, error)
	Ledger(ctx context.Context, a records.Actor, member string, limit int) ([]rewards.Entry, error)
	Adjust(ctx context.Context, a records.Actor, member string, amount int, reason, changeID string) (rewards.Entry, error)
	Reverse(ctx context.Context, a records.Actor, entryID, reason string) (rewards.Entry, error)
	Redeem(ctx context.Context, a records.Actor, itemID, changeID string) (rewards.Request, error)
	Requests(ctx context.Context, a records.Actor, status string) ([]rewards.Request, error)
	Approve(ctx context.Context, a records.Actor, id string) (rewards.Request, error)
	Decline(ctx context.Context, a records.Actor, id, reason string) (rewards.Request, error)
	Cancel(ctx context.Context, a records.Actor, id string) (rewards.Request, error)
	HabitSettings(ctx context.Context, a records.Actor) (rewards.HabitSettings, error)
	SetHabitSettings(ctx context.Context, a records.Actor, in rewards.HabitSettings) (rewards.HabitSettings, error)
	Habits(ctx context.Context, a records.Actor) ([]rewards.Habit, error)
	AddHabit(ctx context.Context, a records.Actor, title, kind string, points int, explanation string) (rewards.Habit, error)
	RetireHabit(ctx context.Context, a records.Actor, id string) error
	RecordHabit(ctx context.Context, a records.Actor, habitID, member, reason, changeID string) (rewards.Entry, error)
}

func apiEntry(e rewards.Entry) RewardEntry {
	return RewardEntry{Id: e.ID, MemberId: e.MemberID, Amount: e.Amount, Kind: RewardEntryKind(e.Kind), Reason: optional(e.Reason), Actor: e.Actor,
		ReversesId: optional(e.ReversesID), ReversedBy: optional(e.ReversedBy), HabitId: optional(e.HabitID), HabitTitle: optional(e.HabitTitle), At: e.At}
}

func apiRequest(r rewards.Request) RewardRequest {
	return RewardRequest{Id: r.ID, MemberId: r.MemberID, ItemId: r.ItemID, Title: r.Title, Cost: r.Cost, Status: RewardRequestStatus(r.Status),
		DecidedBy: optional(r.DecidedBy), DecidedAt: optional(r.DecidedAt), Note: optional(r.Note), At: r.At}
}

func apiItem(i rewards.Item) RewardItem {
	return RewardItem{Id: i.ID, Title: i.Title, Cost: i.Cost, Approval: RewardItemApproval(i.Approval), Retired: i.Retired}
}

func apiHabit(h rewards.Habit) Habit {
	return Habit{Id: h.ID, Title: h.Title, Kind: HabitKind(h.Kind), Points: h.Points, Explanation: optional(h.Explanation), Retired: h.Retired}
}

func rewardRoutes(mux *http.ServeMux, id Identity, gs Groups, rs RewardService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, rewards.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such reward, request or entry")
		case errors.Is(err, rewards.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, rewards.ErrInsufficient), errors.Is(err, rewards.ErrDecided):
			writeError(w, http.StatusConflict, err.Error())
		case errors.As(err, &res), errors.Is(err, rewards.ErrBad), errors.Is(err, records.ErrBadInput):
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
	// route wraps a handler that needs the group actor.
	route := func(pattern string, write bool, h func(w http.ResponseWriter, r *http.Request, a records.Actor)) {
		mux.HandleFunc(pattern, authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
			a, ok := resolve(w, r, p, write)
			if !ok {
				return
			}
			h(w, r, a)
		}))
	}
	base := "/v1/groups/{groupId}/rewards"
	route("GET "+base+"/catalog", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := rs.Catalog(r.Context(), a, r.URL.Query().Get("retired") == "true")
		if err != nil {
			fail(w, err)
			return
		}
		out := RewardCatalog{Items: make([]RewardItem, 0, len(list))}
		for _, i := range list {
			out.Items = append(out.Items, apiItem(i))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/catalog", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddRewardRequest
		if !decode(w, r, &in) {
			return
		}
		approval := ""
		if in.Approval != nil {
			approval = string(*in.Approval)
		}
		i, err := rs.AddItem(r.Context(), a, in.Title, in.Cost, approval)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiItem(i))
	})
	route("DELETE "+base+"/catalog/{itemId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := rs.RetireItem(r.Context(), a, r.PathValue("itemId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/balance", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		m, b, err := rs.Balance(r.Context(), a, r.URL.Query().Get("member"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, RewardBalance{MemberId: m, Balance: b})
	})
	route("GET "+base+"/ledger", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		limit := 50
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil {
				writeError(w, http.StatusBadRequest, "limit is a number from 1 to 200")
				return
			}
			limit = n
		}
		member := r.URL.Query().Get("member")
		m, b, err := rs.Balance(r.Context(), a, member)
		if err != nil {
			fail(w, err)
			return
		}
		list, err := rs.Ledger(r.Context(), a, member, limit)
		if err != nil {
			fail(w, err)
			return
		}
		out := RewardLedger{MemberId: m, Balance: b, Entries: make([]RewardEntry, 0, len(list))}
		for _, e := range list {
			out.Entries = append(out.Entries, apiEntry(e))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/adjust", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AdjustStarsRequest
		if !decode(w, r, &in) {
			return
		}
		e, err := rs.Adjust(r.Context(), a, in.MemberId, in.Amount, in.Reason, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiEntry(e))
	})
	route("POST "+base+"/ledger/{entryId}/reverse", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ReverseEntryRequest
		if !decode(w, r, &in) {
			return
		}
		e, err := rs.Reverse(r.Context(), a, r.PathValue("entryId"), in.Reason)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiEntry(e))
	})
	route("GET "+base+"/requests", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := rs.Requests(r.Context(), a, r.URL.Query().Get("status"))
		if err != nil {
			fail(w, err)
			return
		}
		out := RewardRequestList{Requests: make([]RewardRequest, 0, len(list))}
		for _, q := range list {
			out.Requests = append(out.Requests, apiRequest(q))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/requests", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in RequestRewardRequest
		if !decode(w, r, &in) {
			return
		}
		q, err := rs.Redeem(r.Context(), a, in.ItemId, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiRequest(q))
	})
	route("POST "+base+"/requests/{requestId}/approve", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		q, err := rs.Approve(r.Context(), a, r.PathValue("requestId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRequest(q))
	})
	route("POST "+base+"/requests/{requestId}/decline", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in DeclineRequest
		if !decode(w, r, &in) {
			return
		}
		q, err := rs.Decline(r.Context(), a, r.PathValue("requestId"), in.Reason)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRequest(q))
	})
	route("POST "+base+"/requests/{requestId}/cancel", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		q, err := rs.Cancel(r.Context(), a, r.PathValue("requestId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiRequest(q))
	})
	hb := base + "/habits"
	route("GET "+hb+"/settings", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		v, err := rs.HabitSettings(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, HabitSettings{Enabled: v.Enabled, Deductions: v.Deductions})
	})
	route("PUT "+hb+"/settings", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in HabitSettings
		if !decode(w, r, &in) {
			return
		}
		v, err := rs.SetHabitSettings(r.Context(), a, rewards.HabitSettings{Enabled: in.Enabled, Deductions: in.Deductions})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, HabitSettings{Enabled: v.Enabled, Deductions: v.Deductions})
	})
	route("GET "+hb, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := rs.Habits(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := HabitList{Habits: make([]Habit, 0, len(list))}
		for _, h := range list {
			out.Habits = append(out.Habits, apiHabit(h))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+hb, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in AddHabitRequest
		if !decode(w, r, &in) {
			return
		}
		expl := ""
		if in.Explanation != nil {
			expl = *in.Explanation
		}
		h, err := rs.AddHabit(r.Context(), a, in.Title, string(in.Kind), in.Points, expl)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiHabit(h))
	})
	route("DELETE "+hb+"/{habitId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := rs.RetireHabit(r.Context(), a, r.PathValue("habitId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+hb+"/{habitId}/record", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in RecordHabitRequest
		if !decode(w, r, &in) {
			return
		}
		reason := ""
		if in.Reason != nil {
			reason = *in.Reason
		}
		e, err := rs.RecordHabit(r.Context(), a, r.PathValue("habitId"), in.MemberId, reason, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiEntry(e))
	})
}
