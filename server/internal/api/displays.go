package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/albums"
	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/board"
	"github.com/pretendgineering/famlogic/server/internal/calendar"
	"github.com/pretendgineering/famlogic/server/internal/cameras"
	"github.com/pretendgineering/famlogic/server/internal/displays"
	"github.com/pretendgineering/famlogic/server/internal/feed"
	"github.com/pretendgineering/famlogic/server/internal/homelayout"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/maintenance"
	"github.com/pretendgineering/famlogic/server/internal/meals"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
	"github.com/pretendgineering/famlogic/server/internal/timelines"
	"github.com/pretendgineering/famlogic/server/internal/wakeclock"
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
	StartPairing(ctx context.Context) (displays.Pairing, error)
	Claim(ctx context.Context, pairingID, secret string) (string, error)
	Approve(ctx context.Context, a records.Actor, displayID, code string) error
	Unpair(ctx context.Context, a records.Actor, displayID string) error
	Screen(ctx context.Context, token string) (displays.Screen, error)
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
	if p.Theme != "" {
		t := p.Theme
		out.Theme = &t
	}
	if a := p.Appearance; a != nil {
		out.Appearance = &DisplayAppearance{Scheme: a.Scheme}
		if a.Scheme == "day" {
			from, until := a.LightFrom, a.LightUntil
			out.Appearance.LightFrom, out.Appearance.LightUntil = &from, &until
		}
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
	out := DisplayViewer{Modules: m, AddGroceries: v.AddGroceries, Timers: v.Timers}
	if v.Identify {
		id := true
		out.Identify = &id
	}
	if v.IdentifyComplete {
		c := true
		out.IdentifyComplete = &c
	}
	if len(v.IdentifyPeople) > 0 {
		ppl := append([]string{}, v.IdentifyPeople...)
		out.IdentifyPeople = &ppl
	}
	if v.IdentifySeconds > 0 {
		n := v.IdentifySeconds
		out.IdentifySeconds = &n
	}
	if len(v.Albums) > 0 {
		al := append([]string{}, v.Albums...)
		out.Albums = &al
	}
	return out
}

func apiDisplay(d displays.Display) Display {
	return Display{Id: d.ID, Name: d.Name, Room: d.Room, ProfileId: optional(d.ProfileID), Viewer: apiDisplayViewer(d.Viewer), CanEdit: d.CanEdit, Paired: d.Paired, LastSeenAt: optionalTime(d.LastSeenAt)}
}

// screenNotices is the part of the display service that sends messages and quiet time to screens.
type screenNotices interface {
	SendMessage(ctx context.Context, a records.Actor, text string, screens []string, minutes int) (displays.Notice, error)
	StartQuiet(ctx context.Context, a records.Actor, screens []string, minutes int) (displays.Notice, error)
	CancelNotice(ctx context.Context, a records.Actor, id string) error
	ActiveNotices(ctx context.Context, a records.Actor) ([]displays.Notice, error)
	ScreenNotices(ctx context.Context, groupID, displayID string) ([]displays.Notice, error)
}

func apiDisplayNotice(n displays.Notice) DisplayNotice {
	out := DisplayNotice{Id: n.ID, Kind: n.Kind, DisplayIds: append([]string{}, n.DisplayIDs...), EndsAt: n.EndsAt}
	if n.Text != "" {
		t := n.Text
		out.Text = &t
	}
	if n.SentBy != "" {
		b := n.SentBy
		out.SentBy = &b
	}
	return out
}

func displayRoutes(mux *http.ServeMux, id Identity, gs Groups, ds DisplayService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, displays.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such display or profile")
		case errors.Is(err, displays.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, displays.ErrNoCode):
			writeError(w, http.StatusBadRequest, "that code does not work")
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
		if in.Theme != nil {
			x.Theme = *in.Theme
		}
		if in.Appearance != nil {
			x.Appearance = &displays.Appearance{Scheme: in.Appearance.Scheme}
			if in.Appearance.LightFrom != nil {
				x.Appearance.LightFrom = *in.Appearance.LightFrom
			}
			if in.Appearance.LightUntil != nil {
				x.Appearance.LightUntil = *in.Appearance.LightUntil
			}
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
		if in.Viewer.Albums != nil {
			x.Viewer.Albums = *in.Viewer.Albums
		}
		if in.Viewer.Identify != nil {
			x.Viewer.Identify = *in.Viewer.Identify
		}
		if in.Viewer.IdentifyComplete != nil {
			x.Viewer.IdentifyComplete = *in.Viewer.IdentifyComplete
		}
		if in.Viewer.IdentifyPeople != nil {
			x.Viewer.IdentifyPeople = *in.Viewer.IdentifyPeople
		}
		if in.Viewer.IdentifySeconds != nil {
			x.Viewer.IdentifySeconds = *in.Viewer.IdentifySeconds
		}
		if in.Room != nil {
			x.Room = *in.Room
		}
		if in.ProfileId != nil {
			x.ProfileID = *in.ProfileId
		}
		return x, true
	}

	if nt, ok := ds.(screenNotices); ok {
		const nb = "/v1/groups/{groupId}/display-notices"
		route("GET "+nb, false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			list, err := nt.ActiveNotices(r.Context(), a)
			if err != nil {
				fail(w, err)
				return
			}
			out := DisplayNoticeList{Notices: make([]DisplayNotice, 0, len(list))}
			for _, n := range list {
				out.Notices = append(out.Notices, apiDisplayNotice(n))
			}
			writeJSON(w, http.StatusOK, out)
		})
		route("POST "+nb, true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			var in SendDisplayNoticeRequest
			if !decode(w, r, &in) {
				return
			}
			var screens []string
			if in.DisplayIds != nil {
				screens = *in.DisplayIds
			}
			var n displays.Notice
			var err error
			switch in.Kind {
			case "message":
				text := ""
				if in.Text != nil {
					text = *in.Text
				}
				n, err = nt.SendMessage(r.Context(), a, text, screens, in.Minutes)
			case "quiet":
				n, err = nt.StartQuiet(r.Context(), a, screens, in.Minutes)
			default:
				writeError(w, http.StatusBadRequest, "send a message or start quiet time")
				return
			}
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusCreated, apiDisplayNotice(n))
		})
		route("DELETE "+nb+"/{noticeId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
			if err := nt.CancelNotice(r.Context(), a, r.PathValue("noticeId")); err != nil {
				fail(w, err)
				return
			}
			w.WriteHeader(http.StatusNoContent)
		})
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
	route("POST "+db+"/{displayId}/pairing", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in PairDisplayRequest
		if !decode(w, r, &in) {
			return
		}
		if err := ds.Approve(r.Context(), a, r.PathValue("displayId"), in.Code); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("DELETE "+db+"/{displayId}/pairing", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := ds.Unpair(r.Context(), a, r.PathValue("displayId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}

func optionalTime(s string) *time.Time {
	if s == "" {
		return nil
	}
	t, err := time.Parse(time.RFC3339Nano, s)
	if err != nil {
		return nil
	}
	return &t
}

func apiScreen(sc displays.Screen) DisplayScreen {
	out := DisplayScreen{
		Display: DisplayScreened{Id: sc.Display.ID, Name: sc.Display.Name, Room: sc.Display.Room},
		Viewer:  apiDisplayViewer(sc.Viewer), At: sc.At,
	}
	if sc.Profile != nil {
		p := apiDisplayProfile(displays.Profile{ID: sc.Profile.ID, Version: sc.Profile.Version, Body: sc.Profile.Body})
		out.Profile = &DisplayScreenProfile{
			Id: p.Id, Version: p.Version, Orientation: p.Orientation, TextScale: p.TextScale,
			Pages: p.Pages, Rotation: p.Rotation, Schedule: p.Schedule, Dimming: p.Dimming, Timeline: p.Timeline, Appearance: p.Appearance, Theme: p.Theme,
		}
	}
	return out
}

// screenCameras is what a screen needs from the cameras service.
type screenCameras interface {
	ScreenCameras(ctx context.Context, groupID, displayID string) ([]cameras.ScreenCamera, error)
	ScreenSnapshot(ctx context.Context, groupID, displayID, cameraID string) (cameras.Snapshot, error)
}

// ScreenReaders are the services a screen may read from. Each is held as `any`,
// and a route exists only for a service that has its Screen methods.
type ScreenReaders struct {
	Calendar, Meals, Board, Wake, People, Tasks, Maintenance, Albums, Timelines, Feed, Identity, Cameras any
}

// displayScreenRoutes serves the screens themselves. They sign in with no
// account: a code, then a token that reaches only GET /v1/display/screen.
func displayScreenRoutes(mux *http.ServeMux, ds DisplayService, rd ScreenReaders) {
	cal, ml := rd.Calendar, rd.Meals
	// screenOf resolves the screen's own token. Every refusal is the same one.
	screenOf := func(w http.ResponseWriter, r *http.Request) (displays.Screen, bool) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			writeError(w, http.StatusUnauthorized, "this screen is not paired")
			return displays.Screen{}, false
		}
		sc, err := ds.Screen(r.Context(), strings.TrimSpace(token))
		switch {
		case errors.Is(err, displays.ErrNotPaired):
			writeError(w, http.StatusUnauthorized, "this screen is not paired")
			return displays.Screen{}, false
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return displays.Screen{}, false
		}
		return sc, true
	}
	// A screen's reads answer in the same shapes as the account routes, but only
	// for a module the screen's viewer permissions include, and only the part a
	// wall may show. A module the screen may not show is not found.
	if c, ok := cal.(interface {
		ScreenInstances(ctx context.Context, groupID string, from, to time.Time) ([]calendar.Instance, error)
	}); ok {
		mux.HandleFunc("GET /v1/display/calendar/occurrences", func(w http.ResponseWriter, r *http.Request) {
			sc, ok := screenOf(w, r)
			if !ok {
				return
			}
			if !sc.Shows("calendar") {
				writeError(w, http.StatusNotFound, "this screen does not show the calendar")
				return
			}
			from, err1 := time.Parse(time.RFC3339, r.URL.Query().Get("from"))
			to, err2 := time.Parse(time.RFC3339, r.URL.Query().Get("to"))
			if err1 != nil || err2 != nil {
				writeError(w, http.StatusBadRequest, "from and to must look like 2026-12-25T00:00:00Z")
				return
			}
			list, err := c.ScreenInstances(r.Context(), sc.GroupID, from, to)
			if err != nil {
				if errors.Is(err, calendar.ErrBad) {
					writeError(w, http.StatusBadRequest, err.Error())
				} else {
					writeError(w, http.StatusInternalServerError, "something went wrong")
				}
				return
			}
			out := CalendarOccurrences{Occurrences: make([]CalendarOccurrence, 0, len(list))}
			for _, i := range list {
				out.Occurrences = append(out.Occurrences, CalendarOccurrence{EventId: i.EventID, CalendarId: i.CalendarID, OccurrenceKey: i.OccurrenceKey, Title: i.Title, Notes: "",
					Location: "", Zone: i.Zone, Start: i.Start, End: i.End, AllDay: i.AllDay, Recurring: i.Recurring, Moved: i.Moved})
			}
			writeJSON(w, http.StatusOK, out)
		})
	}
	if m, ok := ml.(interface {
		ScreenWeek(ctx context.Context, groupID, from string, days int) ([]meals.Entry, error)
	}); ok {
		mux.HandleFunc("GET /v1/display/meals", func(w http.ResponseWriter, r *http.Request) {
			sc, ok := screenOf(w, r)
			if !ok {
				return
			}
			if !sc.Shows("meals") {
				writeError(w, http.StatusNotFound, "this screen does not show the meal plan")
				return
			}
			from := r.URL.Query().Get("from")
			if from == "" {
				from = time.Now().Format("2006-01-02")
			}
			days, err := strconv.Atoi(r.URL.Query().Get("days"))
			if err != nil {
				days = 7
			}
			list, err := m.ScreenWeek(r.Context(), sc.GroupID, from, days)
			if err != nil {
				if errors.Is(err, meals.ErrBad) {
					writeError(w, http.StatusBadRequest, err.Error())
				} else {
					writeError(w, http.StatusInternalServerError, "something went wrong")
				}
				return
			}
			out := MealList{Meals: make([]Meal, 0, len(list))}
			for _, e := range list {
				out.Meals = append(out.Meals, apiMeal(e))
			}
			writeJSON(w, http.StatusOK, out)
		})
	}
	// guard resolves the token, then checks the module, so a module the screen
	// may not show is not found.
	guard := func(module string, h func(w http.ResponseWriter, r *http.Request, sc displays.Screen)) http.HandlerFunc {
		return func(w http.ResponseWriter, r *http.Request) {
			sc, ok := screenOf(w, r)
			if !ok {
				return
			}
			if !sc.Shows(module) {
				writeError(w, http.StatusNotFound, "this screen does not show that")
				return
			}
			h(w, r, sc)
		}
	}
	fail := func(w http.ResponseWriter, err error) {
		if errors.Is(err, board.ErrNotFound) || errors.Is(err, albums.ErrNotFound) || errors.Is(err, wakeclock.ErrNotFound) {
			writeError(w, http.StatusNotFound, "not found")
			return
		}
		writeError(w, http.StatusInternalServerError, "something went wrong")
	}
	if b, ok := rd.Board.(interface {
		ScreenBoards(ctx context.Context, groupID string) ([]board.Board, error)
		ScreenNotices(ctx context.Context, groupID, boardID string) ([]board.Notice, error)
	}); ok {
		mux.HandleFunc("GET /v1/display/boards", guard("board", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			list, err := b.ScreenBoards(r.Context(), sc.GroupID)
			if err != nil {
				fail(w, err)
				return
			}
			out := BoardList{Boards: make([]Board, 0, len(list))}
			for _, x := range list {
				out.Boards = append(out.Boards, apiBoard(x))
			}
			writeJSON(w, http.StatusOK, out)
		}))
		if an, ok := rd.Board.(interface {
			ScreenAnnouncements(ctx context.Context, groupID string) ([]board.Notice, error)
		}); ok {
			mux.HandleFunc("GET /v1/display/announcements", guard("board", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
				list, err := an.ScreenAnnouncements(r.Context(), sc.GroupID)
				if err != nil {
					fail(w, err)
					return
				}
				out := BoardNoticeList{Notices: make([]BoardNotice, 0, len(list))}
				for _, n := range list {
					out.Notices = append(out.Notices, apiNotice(n))
				}
				writeJSON(w, http.StatusOK, out)
			}))
		}
		mux.HandleFunc("GET /v1/display/boards/{boardId}/notices", guard("board", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			list, err := b.ScreenNotices(r.Context(), sc.GroupID, r.PathValue("boardId"))
			if err != nil {
				fail(w, err)
				return
			}
			out := BoardNoticeList{Notices: make([]BoardNotice, 0, len(list))}
			for _, n := range list {
				out.Notices = append(out.Notices, apiNotice(n))
			}
			writeJSON(w, http.StatusOK, out)
		}))
	}
	if wk, ok := rd.Wake.(interface {
		ScreenSchedules(ctx context.Context, groupID string) ([]wakeclock.Schedule, error)
		ScreenNow(ctx context.Context, groupID, id string) (wakeclock.State, error)
	}); ok {
		mux.HandleFunc("GET /v1/display/wake-schedules", guard("wakeclock", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			list, err := wk.ScreenSchedules(r.Context(), sc.GroupID)
			if err != nil {
				fail(w, err)
				return
			}
			out := WakeScheduleList{Schedules: make([]WakeSchedule, 0, len(list))}
			for _, x := range list {
				out.Schedules = append(out.Schedules, apiWake(x))
			}
			writeJSON(w, http.StatusOK, out)
		}))
		mux.HandleFunc("GET /v1/display/wake-schedules/{scheduleId}/now", guard("wakeclock", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			st, err := wk.ScreenNow(r.Context(), sc.GroupID, r.PathValue("scheduleId"))
			if err != nil {
				fail(w, err)
				return
			}
			at, _ := time.Parse(time.RFC3339, st.ChangeAt)
			writeJSON(w, http.StatusOK, WakeState{ScheduleId: st.ScheduleID, Label: st.Label, Icon: st.Icon, Color: st.Color, State: WakeStateState(st.State), Symbol: WakeStateSymbol(st.Symbol), Words: st.Words, Zone: st.Zone, Minute: st.Minute, ChangeAt: at})
		}))
	}
	if tk, ok := rd.Tasks.(interface {
		ScreenChecklists(ctx context.Context, groupID string) ([]tasks.Task, error)
	}); ok {
		// Checklists and shopping lists are the same records, so either module opens this route.
		mux.HandleFunc("GET /v1/display/checklists", func(w http.ResponseWriter, r *http.Request) {
			sc, ok := screenOf(w, r)
			if !ok {
				return
			}
			if !sc.Shows("tasks") && !sc.Shows("shopping") {
				writeError(w, http.StatusNotFound, "this screen does not show that")
				return
			}
			list, err := tk.ScreenChecklists(r.Context(), sc.GroupID)
			if err != nil {
				fail(w, err)
				return
			}
			out := TaskList{Tasks: make([]Task, 0, len(list))}
			for _, t := range list {
				out.Tasks = append(out.Tasks, apiTask(t, tasks.Waiting{}))
			}
			writeJSON(w, http.StatusOK, out)
		})
	}
	if mt, ok := rd.Maintenance.(interface {
		ScreenDue(ctx context.Context, groupID string) ([]maintenance.DueItem, error)
	}); ok {
		mux.HandleFunc("GET /v1/display/maintenance/due", guard("maintenance", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			list, err := mt.ScreenDue(r.Context(), sc.GroupID)
			if err != nil {
				fail(w, err)
				return
			}
			out := make([]MaintenanceDueItem, 0, len(list))
			for _, it := range list {
				x := MaintenanceDueItem{AssetId: it.AssetID, AssetName: it.AssetName, RuleId: it.Due.Rule.ID, Title: it.Due.Rule.Title, Overdue: it.Due.Overdue, Soon: it.Due.Soon, Unit: it.Unit}
				if it.Due.DueOn != "" {
					d := it.Due.DueOn
					x.DueOn = &d
				}
				if it.Due.DueAtTotal > 0 {
					rem := it.Due.Remaining
					x.Remaining = &rem
				}
				out = append(out, x)
			}
			writeJSON(w, http.StatusOK, MaintenanceDueList{Items: out})
		}))
	}
	if tl, ok := rd.Timelines.(interface {
		ScreenTimeline(ctx context.Context, groupID, id string) (timelines.Timeline, error)
	}); ok {
		following, _ := rd.Timelines.(interface {
			ScreenFollowing(ctx context.Context, groupID, screenID string, at time.Time) (string, error)
		})
		// The day bar is set in the screen's own profile or by a Timeline given to this screen,
		// so this answers with one of those and nothing else; there is no way to ask for another one.
		mux.HandleFunc("GET /v1/display/timeline", func(w http.ResponseWriter, r *http.Request) {
			sc, ok := screenOf(w, r)
			if !ok {
				return
			}
			if sc.Profile == nil || !sc.Profile.Timeline.Enabled || sc.Profile.Timeline.TimelineID == "" {
				writeError(w, http.StatusNotFound, "this screen has no day bar")
				return
			}
			// A Timeline given to this screen for today wins over the one its profile names.
			id := sc.Profile.Timeline.TimelineID
			if following != nil {
				if got, err := following.ScreenFollowing(r.Context(), sc.GroupID, sc.Display.ID, sc.At); err == nil && got != "" {
					id = got
				}
			}
			t, err := tl.ScreenTimeline(r.Context(), sc.GroupID, id)
			if errors.Is(err, timelines.ErrNotFound) {
				writeError(w, http.StatusNotFound, "this screen has no day bar")
				return
			}
			if err != nil {
				fail(w, err)
				return
			}
			writeJSON(w, http.StatusOK, apiTimeline(t))
		})
	}
	if si, ok := rd.Identity.(screenIdentity); ok {
		if tk, ok := rd.Tasks.(myDayLister); ok {
			screenIdentityRoutes(mux, si, tk, screenOf)
		}
	}
	if fd, ok := rd.Feed.(interface {
		ScreenPosts(ctx context.Context, groupID string) ([]feed.Post, error)
	}); ok {
		// The feed shows who posted by first name only, never by id, with no comments or reactions.
		mux.HandleFunc("GET /v1/display/feed/posts", guard("feed", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			list, err := fd.ScreenPosts(r.Context(), sc.GroupID)
			if err != nil {
				fail(w, err)
				return
			}
			out := FeedPostList{Posts: make([]FeedPost, 0, len(list))}
			for _, x := range list {
				out.Posts = append(out.Posts, apiFeedPost(x))
			}
			writeJSON(w, http.StatusOK, out)
		}))
	}
	if al, ok := rd.Albums.(screenAlbums); ok {
		// A screen sees only the albums authorised for it in its own settings, and only
		// ones shared with the whole group; taking one off the list stops it at once.
		mux.HandleFunc("GET /v1/display/albums", guard("photos", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			list, err := al.ScreenAlbums(r.Context(), sc.GroupID, sc.Viewer.Albums)
			if err != nil {
				fail(w, err)
				return
			}
			out := AlbumList{Albums: make([]Album, 0, len(list))}
			for _, x := range list {
				out.Albums = append(out.Albums, apiAlbum(x))
			}
			writeJSON(w, http.StatusOK, out)
		}))
		mux.HandleFunc("GET /v1/display/photos", guard("photos", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			// One tile may name one album, but only one this screen is already given; any
			// other id is ignored and the tile plays everything the screen may show.
			ids := sc.Viewer.Albums
			if one := r.URL.Query().Get("album"); one != "" && slices.Contains(ids, one) {
				ids = []string{one}
			}
			list, err := al.ScreenPhotos(r.Context(), sc.GroupID, ids)
			if err != nil {
				fail(w, err)
				return
			}
			out := AlbumPhotoList{Photos: make([]AlbumPhoto, 0, len(list))}
			for _, p := range list {
				out.Photos = append(out.Photos, apiAlbumPhoto(p))
			}
			writeJSON(w, http.StatusOK, out)
		}))
		mux.HandleFunc("GET /v1/display/photos/{fileId}/file", guard("photos", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			b, rc, err := al.ScreenPhotoFile(r.Context(), sc.GroupID, sc.Viewer.Albums, r.PathValue("fileId"))
			if err != nil {
				if errors.Is(err, albums.ErrNotFound) || errors.Is(err, blobs.ErrNotFound) {
					writeError(w, http.StatusNotFound, "not found")
					return
				}
				writeError(w, http.StatusInternalServerError, "something went wrong")
				return
			}
			serveScreenPicture(w, b, rc)
		}))
	}
	if cm, ok := rd.Cameras.(screenCameras); ok {
		// A screen shows a camera only when an admin granted that one screen that one camera, and only
		// if its own settings list cameras too. Both the list and the picture come from the grant, so
		// taking it back stops the next picture. The picture is never kept.
		mux.HandleFunc("GET /v1/display/cameras", guard("cameras", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			list, err := cm.ScreenCameras(r.Context(), sc.GroupID, sc.Display.ID)
			if err != nil {
				cameraFail(w, err)
				return
			}
			out := ScreenCameraList{Cameras: make([]ScreenCamera, 0, len(list))}
			for _, c := range list {
				out.Cameras = append(out.Cameras, ScreenCamera{Id: c.ID, Name: c.Name})
			}
			writeJSON(w, http.StatusOK, out)
		}))
		mux.HandleFunc("GET /v1/display/cameras/{cameraId}/snapshot", guard("cameras", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			snap, err := cm.ScreenSnapshot(r.Context(), sc.GroupID, sc.Display.ID, r.PathValue("cameraId"))
			if err != nil {
				cameraFail(w, err)
				return
			}
			h := w.Header()
			h.Set("Content-Type", snap.ContentType)
			h.Set("X-Content-Type-Options", "nosniff")
			h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
			h.Set("Cache-Control", "private, no-store")
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write(snap.Data)
		}))
	}
	if pp, ok := rd.People.(interface {
		ScreenPeople(ctx context.Context, groupID string) ([]profiles.Person, error)
	}); ok {
		mux.HandleFunc("GET /v1/display/profiles", guard("profiles", func(w http.ResponseWriter, r *http.Request, sc displays.Screen) {
			list, err := pp.ScreenPeople(r.Context(), sc.GroupID)
			if err != nil {
				fail(w, err)
				return
			}
			out := ProfileList{Profiles: make([]Profile, 0, len(list))}
			for _, x := range list {
				out.Profiles = append(out.Profiles, apiProfile(x))
			}
			writeJSON(w, http.StatusOK, out)
		}))
	}

	if nt, ok := ds.(screenNotices); ok {
		// What is on now for this screen: messages and quiet time addressed to it or to every screen.
		mux.HandleFunc("GET /v1/display/notices", func(w http.ResponseWriter, r *http.Request) {
			sc, ok := screenOf(w, r)
			if !ok {
				return
			}
			list, err := nt.ScreenNotices(r.Context(), sc.GroupID, sc.Display.ID)
			if err != nil {
				fail(w, err)
				return
			}
			out := ScreenNoticeList{Notices: make([]ScreenNotice, 0, len(list))}
			for _, n := range list {
				x := ScreenNotice{Id: n.ID, Kind: n.Kind, EndsAt: n.EndsAt}
				if n.Text != "" {
					t := n.Text
					x.Text = &t
				}
				out.Notices = append(out.Notices, x)
			}
			writeJSON(w, http.StatusOK, out)
		})
	}

	mux.HandleFunc("POST /v1/display-pairing", func(w http.ResponseWriter, r *http.Request) {
		p, err := ds.StartPairing(r.Context())
		switch {
		case errors.Is(err, displays.ErrBusy):
			writeError(w, http.StatusTooManyRequests, err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusCreated, DisplayPairing{Id: p.ID, Code: p.Code[:4] + " " + p.Code[4:], Secret: p.Secret, ExpiresAt: p.ExpiresAt})
		}
	})
	mux.HandleFunc("POST /v1/display-pairing/{pairingId}/claim", func(w http.ResponseWriter, r *http.Request) {
		var in ClaimDisplayPairingRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send the secret")
			return
		}
		tok, err := ds.Claim(r.Context(), r.PathValue("pairingId"), in.Secret)
		switch {
		case errors.Is(err, displays.ErrNotApproved):
			writeJSON(w, http.StatusOK, DisplayClaim{Status: "waiting"})
		case errors.Is(err, displays.ErrNoCode):
			writeError(w, http.StatusUnauthorized, err.Error())
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusOK, DisplayClaim{Status: "paired", Token: &tok})
		}
	})
	mux.HandleFunc("GET /v1/display/screen", func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			writeError(w, http.StatusUnauthorized, "this screen is not paired")
			return
		}
		sc, err := ds.Screen(r.Context(), strings.TrimSpace(token))
		switch {
		case errors.Is(err, displays.ErrNotPaired):
			writeError(w, http.StatusUnauthorized, "this screen is not paired")
		case err != nil:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		default:
			writeJSON(w, http.StatusOK, apiScreen(sc))
		}
	})
}
