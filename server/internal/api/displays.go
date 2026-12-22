package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/displays"
	"github.com/pretendgineering/famlogic/server/internal/homelayout"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// DisplayService is the Family Display the routes use.
type DisplayService interface {
	SaveProfile(ctx context.Context, a records.Actor, in displays.Input) (displays.Profile, error)
	GetProfile(ctx context.Context, a records.Actor, id string) (displays.Profile, error)
	ListProfiles(ctx context.Context, a records.Actor) ([]displays.Profile, error)
	DuplicateProfile(ctx context.Context, a records.Actor, id, name string) (displays.Profile, error)
	RetireProfile(ctx context.Context, a records.Actor, id string) error
	Preview(ctx context.Context, a records.Actor, profileID, displayID string) (displays.Preview, error)
	SaveDisplay(ctx context.Context, a records.Actor, in displays.DisplayInput) (displays.Display, error)
	GetDisplay(ctx context.Context, a records.Actor, id string) (displays.Display, error)
	ListDisplays(ctx context.Context, a records.Actor) ([]displays.Display, error)
	RetireDisplay(ctx context.Context, a records.Actor, id string) error
}

func fromHomeItems(in []HomeItem) []homelayout.Item {
	out := make([]homelayout.Item, 0, len(in))
	for _, it := range in {
		out = append(out, homelayout.Item{ID: it.Id, Tile: it.Tile, W: it.W, H: it.H, Col: it.Col, Row: it.Row})
	}
	return out
}

func toHomeItems(in []homelayout.Item) []HomeItem {
	out := make([]HomeItem, 0, len(in))
	for _, it := range in {
		out = append(out, HomeItem{Id: it.ID, Tile: it.Tile, W: it.W, H: it.H, Col: it.Col, Row: it.Row})
	}
	return out
}

func apiDisplayProfile(p displays.Profile) DisplayProfile {
	out := DisplayProfile{
		Id: p.ID, Name: p.Name, Version: p.Version, CanEdit: p.CanEdit, Orientation: p.Orientation, TextScale: p.TextScale,
		Pages:    make([]DisplayPage, 0, len(p.Pages)),
		Rotation: DisplayRotation{Enabled: p.Rotation.Enabled, Seconds: p.Rotation.Seconds},
		Schedule: make([]DisplayRule, 0, len(p.Schedule)),
		Dimming:  DisplayDimming{DimAfterMinutes: p.Dimming.DimAfterMinutes, NightStart: p.Dimming.NightStart, NightEnd: p.Dimming.NightEnd, NightMode: p.Dimming.NightMode},
		Timeline: DisplayTimelineBar{Enabled: p.Timeline.Enabled, TimelineId: optional(p.Timeline.TimelineID), Edge: p.Timeline.Edge, Size: p.Timeline.Size, Ticks: p.Timeline.Ticks},
	}
	for _, pg := range p.Pages {
		out.Pages = append(out.Pages, DisplayPage{Id: pg.ID, Name: pg.Name, Columns: pg.Columns, PageRows: pg.PageRows, Items: toHomeItems(pg.Items)})
	}
	for _, r := range p.Schedule {
		out.Schedule = append(out.Schedule, DisplayRule{Id: r.ID, Days: append([]int{}, r.Days...), Start: r.Start, End: r.End, PageId: r.PageID})
	}
	return out
}

func apiDisplayViewer(v displays.Viewer) DisplayViewer {
	m := v.Modules
	if m == nil {
		m = []string{}
	}
	return DisplayViewer{Modules: m, AddGroceries: v.AddGroceries, Timers: v.Timers}
}

func apiDisplay(d displays.Display) Display {
	return Display{Id: d.ID, Name: d.Name, Room: d.Room, ProfileId: optional(d.ProfileID), Viewer: apiDisplayViewer(d.Viewer), CanEdit: d.CanEdit}
}

func displayRoutes(mux *http.ServeMux, id Identity, gs Groups, ds DisplayService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, displays.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such display or profile")
		case errors.Is(err, displays.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, displays.ErrConflict):
			writeError(w, http.StatusConflict, err.Error())
		case errors.Is(err, displays.ErrBad), errors.Is(err, records.ErrBadInput):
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
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	profileInput := func(w http.ResponseWriter, r *http.Request) (displays.Input, bool) {
		var in SaveDisplayProfileRequest
		if !decode(w, r, &in) {
			return displays.Input{}, false
		}
		x := displays.Input{Name: in.Name, Body: displays.Body{
			Orientation: in.Orientation, TextScale: in.TextScale,
			Rotation: displays.Rotation{Enabled: in.Rotation.Enabled, Seconds: in.Rotation.Seconds},
			Dimming:  displays.Dimming{DimAfterMinutes: in.Dimming.DimAfterMinutes, NightStart: in.Dimming.NightStart, NightEnd: in.Dimming.NightEnd, NightMode: in.Dimming.NightMode},
			Timeline: displays.TimelineBar{Enabled: in.Timeline.Enabled, Edge: in.Timeline.Edge, Size: in.Timeline.Size, Ticks: in.Timeline.Ticks},
			Pages:    []displays.Page{}, Schedule: []displays.Rule{},
		}}
		if in.Timeline.TimelineId != nil {
			x.Timeline.TimelineID = *in.Timeline.TimelineId
		}
		if in.Version != nil {
			x.Version = *in.Version
		}
		for _, p := range in.Pages {
			x.Pages = append(x.Pages, displays.Page{ID: p.Id, Name: p.Name, Columns: p.Columns, PageRows: p.PageRows, Items: fromHomeItems(p.Items)})
		}
		for _, rl := range in.Schedule {
			x.Schedule = append(x.Schedule, displays.Rule{ID: rl.Id, Days: rl.Days, Start: rl.Start, End: rl.End, PageID: rl.PageId})
		}
		return x, true
	}
	displayInput := func(w http.ResponseWriter, r *http.Request) (displays.DisplayInput, bool) {
		var in SaveDisplayRequest
		if !decode(w, r, &in) {
			return displays.DisplayInput{}, false
		}
		x := displays.DisplayInput{Name: in.Name, Viewer: displays.Viewer{Modules: in.Viewer.Modules, AddGroceries: in.Viewer.AddGroceries, Timers: in.Viewer.Timers}}
		if in.Room != nil {
			x.Room = *in.Room
		}
		if in.ProfileId != nil {
			x.ProfileID = *in.ProfileId
		}
		return x, true
	}

	pb := "/v1/groups/{groupId}/display-profiles"
	route("GET "+pb, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ds.ListProfiles(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := DisplayProfileList{Profiles: make([]DisplayProfile, 0, len(list))}
		for _, p := range list {
			out.Profiles = append(out.Profiles, apiDisplayProfile(p))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+pb, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := profileInput(w, r)
		if !ok {
			return
		}
		x.ID, x.Version = "", 0
		p, err := ds.SaveProfile(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiDisplayProfile(p))
	})
	route("GET "+pb+"/{profileId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		p, err := ds.GetProfile(r.Context(), a, r.PathValue("profileId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiDisplayProfile(p))
	})
	route("PUT "+pb+"/{profileId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := profileInput(w, r)
		if !ok {
			return
		}
		x.ID = r.PathValue("profileId")
		p, err := ds.SaveProfile(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiDisplayProfile(p))
	})
	route("DELETE "+pb+"/{profileId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ds.RetireProfile(r.Context(), a, r.PathValue("profileId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+pb+"/{profileId}/duplicate", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in DuplicateDisplayProfileRequest
		if !decode(w, r, &in) {
			return
		}
		p, err := ds.DuplicateProfile(r.Context(), a, r.PathValue("profileId"), in.Name)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiDisplayProfile(p))
	})
	route("GET "+pb+"/{profileId}/preview", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		pv, err := ds.Preview(r.Context(), a, r.PathValue("profileId"), r.URL.Query().Get("displayId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := DisplayPreview{DisplayId: optional(pv.DisplayID), Viewer: apiDisplayViewer(pv.Viewer), Profile: apiDisplayProfile(pv.Profile), Pages: make([]DisplayPreviewPage, 0, len(pv.Pages))}
		for _, pg := range pv.Pages {
			pp := DisplayPreviewPage{Id: pg.ID, Name: pg.Name, Columns: pg.Columns, PageRows: pg.PageRows, Items: toHomeItems(pg.Items), Hidden: make([]DisplayHiddenTile, 0, len(pg.Hidden))}
			for _, h := range pg.Hidden {
				pp.Hidden = append(pp.Hidden, DisplayHiddenTile{ItemId: h.ItemID, Tile: h.Tile, Reason: h.Reason})
			}
			out.Pages = append(out.Pages, pp)
		}
		writeJSON(w, http.StatusOK, out)
	})

	db := "/v1/groups/{groupId}/displays"
	route("GET "+db, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := ds.ListDisplays(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := DisplayList{Displays: make([]Display, 0, len(list))}
		for _, d := range list {
			out.Displays = append(out.Displays, apiDisplay(d))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+db, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := displayInput(w, r)
		if !ok {
			return
		}
		d, err := ds.SaveDisplay(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiDisplay(d))
	})
	route("GET "+db+"/{displayId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		d, err := ds.GetDisplay(r.Context(), a, r.PathValue("displayId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiDisplay(d))
	})
	route("PUT "+db+"/{displayId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		x, ok := displayInput(w, r)
		if !ok {
			return
		}
		x.ID = r.PathValue("displayId")
		d, err := ds.SaveDisplay(r.Context(), a, x)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiDisplay(d))
	})
	route("DELETE "+db+"/{displayId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ds.RetireDisplay(r.Context(), a, r.PathValue("displayId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
