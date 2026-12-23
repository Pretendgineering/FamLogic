package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// ProfileService is the profile service the routes use.
type ProfileService interface {
	ContactService
	List(ctx context.Context, a records.Actor) ([]profiles.Person, error)
	Get(ctx context.Context, a records.Actor, id string) (profiles.Detail, error)
	Create(ctx context.Context, a records.Actor, in profiles.CreateInput) (profiles.Person, error)
	Edit(ctx context.Context, a records.Actor, id string, base int, in profiles.EditInput, changeID string) (profiles.Person, error)
	Link(ctx context.Context, a records.Actor, id string, base int, member, changeID string) (profiles.Person, error)
	SetPhoto(ctx context.Context, a records.Actor, id string, base int, blobID, changeID string) (profiles.Person, error)
	Delete(ctx context.Context, a records.Actor, id string) error
	AddSection(ctx context.Context, a records.Actor, personID string, in profiles.SectionInput) (profiles.Section, error)
	EditSection(ctx context.Context, a records.Actor, id string, base int, in profiles.SectionEdit, changeID string) (profiles.Section, error)
	SetAudience(ctx context.Context, a records.Actor, id string, aud policy.Audience) (profiles.Section, error)
	DeleteSection(ctx context.Context, a records.Actor, id string) error
	AddVaccine(ctx context.Context, a records.Actor, personID string, in profiles.VaccineInput) (profiles.Vaccine, error)
	Vaccines(ctx context.Context, a records.Actor, personID string) ([]profiles.Vaccine, error)
	EditVaccine(ctx context.Context, a records.Actor, id string, base int, in profiles.VaccineEdit, changeID string) (profiles.Vaccine, error)
	DeleteVaccine(ctx context.Context, a records.Actor, id string) error
	CreateCareCard(ctx context.Context, a records.Actor, profileID string, in profiles.CareInput) (profiles.CareCard, string, error)
	CareCards(ctx context.Context, a records.Actor, profileID string) ([]profiles.CareCard, error)
	RevokeCareCard(ctx context.Context, a records.Actor, id string) (profiles.CareCard, error)
	CareCardAccess(ctx context.Context, a records.Actor, id string) ([]time.Time, error)
	PreviewCareCard(ctx context.Context, a records.Actor, id string) (profiles.CareView, error)
	OpenCareCard(ctx context.Context, secret string) (profiles.CareView, error)
	SetMemorial(ctx context.Context, a records.Actor, id string, base int, memorial bool, changeID string) (profiles.Person, error)
	LogCare(ctx context.Context, a records.Actor, profileID, kind, note string, confirm bool, changeID string) (profiles.CareEntry, *profiles.CareEntry, error)
	CareLog(ctx context.Context, a records.Actor, profileID string, limit int) ([]profiles.CareEntry, error)
	RecordVisit(ctx context.Context, a records.Actor, profileID string, in profiles.Visit, changeID string) (profiles.VisitResult, error)
}

func apiCareEntry(e profiles.CareEntry) PetCareEntry {
	return PetCareEntry{Id: e.ID, Kind: PetCareEntryKind(e.Kind), Note: e.Note, By: e.By, At: e.At}
}

func apiCareCard(c profiles.CareCard, now time.Time) CareCard {
	out := CareCard{Id: c.ID, ProfileId: c.ProfileID, Recipient: c.Recipient, Template: c.Template, AllowPrint: c.AllowPrint, CreatedBy: c.CreatedBy,
		CreatedAt: c.CreatedAt, ExpiresAt: c.ExpiresAt, Live: c.Live(now), Opened: c.Opened, Picks: make([]CareCardPick, 0, len(c.Picks))}
	if !c.RevokedAt.IsZero() {
		out.RevokedAt = c.RevokedAt.Format(time.RFC3339)
	}
	if !c.LastOpened.IsZero() {
		out.LastOpened = c.LastOpened.Format(time.RFC3339)
	}
	for _, p := range c.Picks {
		out.Picks = append(out.Picks, CareCardPick{Section: p.Section, Fields: nonNil(p.Fields)})
	}
	return out
}

func apiCareView(v profiles.CareView) CareCardView {
	out := CareCardView{Name: v.Name, Recipient: v.Recipient, ExpiresAt: v.ExpiresAt, AllowPrint: v.AllowPrint}
	if v.Hidden > 0 {
		h := v.Hidden
		out.Hidden = &h
	}
	out.Sections = make([]struct {
		Fields []struct {
			Label string `json:"label"`
			Value string `json:"value"`
		} `json:"fields"`
		Kind  ProfileKind `json:"kind"`
		Title string      `json:"title"`
	}, 0, len(v.Sections))
	for _, s := range v.Sections {
		sec := struct {
			Fields []struct {
				Label string `json:"label"`
				Value string `json:"value"`
			} `json:"fields"`
			Kind  ProfileKind `json:"kind"`
			Title string      `json:"title"`
		}{Kind: ProfileKind(s.Kind), Title: s.Title}
		for _, f := range s.Fields {
			sec.Fields = append(sec.Fields, struct {
				Label string `json:"label"`
				Value string `json:"value"`
			}{Label: f.Label, Value: f.Value})
		}
		out.Sections = append(out.Sections, sec)
	}
	return out
}

func apiProfile(p profiles.Person) Profile {
	return Profile{Id: p.ID, Revision: p.Revision, Name: p.Name, PreferredName: p.PreferredName, Pronouns: p.Pronouns, Birthday: p.Birthday,
		Emoji: p.Emoji, Color: p.Color, Member: p.Member, Species: p.Species, Memorial: p.Memorial, Photo: p.Photo, PhotoRevision: p.PhotoRev, Mine: p.Mine, CreatedAt: p.CreatedAt, UpdatedAt: p.UpdatedAt}
}

func apiVaccine(v profiles.Vaccine) ProfileVaccine {
	aud := TaskAudience{Kind: TaskAudienceKind(v.Audience.Kind)}
	if len(v.Audience.IDs) > 0 {
		ids := v.Audience.IDs
		aud.Ids = &ids
	}
	return ProfileVaccine{Id: v.ID, ProfileId: v.Person, Revision: v.Revision, Name: v.Name, GivenOn: v.GivenOn, DueOn: v.DueOn, Notes: v.Notes, Audience: aud, Owner: v.Owner}
}

func apiProfileSection(s profiles.Section) ProfileSection {
	out := ProfileSection{Id: s.ID, ProfileId: s.Person, Revision: s.Revision, Kind: ProfileKind(s.Kind), Title: s.Title, Sensitive: s.Sensitive,
		Owner: s.Owner, UpdatedAt: s.UpdatedAt, Fields: make([]ProfileField, 0, len(s.Fields))}
	aud := TaskAudience{Kind: TaskAudienceKind(s.Audience.Kind)}
	if len(s.Audience.IDs) > 0 {
		ids := s.Audience.IDs
		aud.Ids = &ids
	}
	out.Audience = aud
	for _, f := range s.Fields {
		out.Fields = append(out.Fields, ProfileField{Id: f.ID, Label: f.Label, Value: f.Value, UpdatedAt: f.UpdatedAt})
	}
	return out
}

func fieldInputs(in *[]ProfileFieldInput) []profiles.FieldInput {
	if in == nil {
		return nil
	}
	out := make([]profiles.FieldInput, 0, len(*in))
	for _, f := range *in {
		id := ""
		if f.Id != nil {
			id = *f.Id
		}
		out = append(out, profiles.FieldInput{ID: id, Label: f.Label, Value: f.Value})
	}
	return out
}

func audienceOf(a TaskAudience) policy.Audience {
	aud := policy.Audience{Kind: string(a.Kind)}
	if a.Ids != nil {
		aud.IDs = *a.Ids
	}
	return aud
}

func profileRoutes(mux *http.ServeMux, id Identity, gs Groups, ps ProfileService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, profiles.ErrGone):
			writeError(w, http.StatusNotFound, "this care card is not available")
		case errors.Is(err, profiles.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such profile")
		case errors.Is(err, profiles.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, profiles.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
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
	mux.HandleFunc("GET /v1/groups/{groupId}/profiles", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ps.List(r.Context(), a)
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
	mux.HandleFunc("POST /v1/groups/{groupId}/profiles", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateProfileRequest
		if !decode(w, r, &in) {
			return
		}
		c := profiles.CreateInput{CardInput: profiles.CardInput{Name: in.Name}, ChangeID: in.ChangeId}
		if in.PreferredName != nil {
			c.PreferredName = *in.PreferredName
		}
		if in.Pronouns != nil {
			c.Pronouns = *in.Pronouns
		}
		if in.Birthday != nil {
			c.Birthday = *in.Birthday
		}
		if in.Emoji != nil {
			c.Emoji = *in.Emoji
		}
		if in.Color != nil {
			c.Color = *in.Color
		}
		if in.Member != nil {
			c.Member = *in.Member
		}
		if in.Species != nil {
			c.Species = *in.Species
		}
		pr, err := ps.Create(r.Context(), a, c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiProfile(pr))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/profiles/{profileId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		d, err := ps.Get(r.Context(), a, r.PathValue("profileId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := ProfileDetail{Profile: apiProfile(d.Person), Sections: make([]ProfileSection, 0, len(d.Sections))}
		for _, s := range d.Sections {
			out.Sections = append(out.Sections, apiProfileSection(s))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("PATCH /v1/groups/{groupId}/profiles/{profileId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in EditProfileRequest
		if !decode(w, r, &in) {
			return
		}
		e := profiles.EditInput{Name: in.Name, PreferredName: in.PreferredName, Pronouns: in.Pronouns, Birthday: in.Birthday, Emoji: in.Emoji, Color: in.Color, Species: in.Species}
		pr, err := ps.Edit(r.Context(), a, r.PathValue("profileId"), in.BaseRevision, e, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiProfile(pr))
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/profiles/{profileId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ps.Delete(r.Context(), a, r.PathValue("profileId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/profiles/{profileId}/photo", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SetProfilePhotoRequest
		if !decode(w, r, &in) {
			return
		}
		pr, err := ps.SetPhoto(r.Context(), a, r.PathValue("profileId"), in.BaseRevision, in.BlobId, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiProfile(pr))
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/profiles/{profileId}/link", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in LinkProfileRequest
		if !decode(w, r, &in) {
			return
		}
		pr, err := ps.Link(r.Context(), a, r.PathValue("profileId"), in.BaseRevision, in.Member, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiProfile(pr))
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/profiles/{profileId}/sections", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateProfileSectionRequest
		if !decode(w, r, &in) {
			return
		}
		c := profiles.SectionInput{Kind: string(in.Kind), Fields: fieldInputs(in.Fields), ChangeID: in.ChangeId}
		if in.Title != nil {
			c.Title = *in.Title
		}
		if in.Audience != nil {
			aud := audienceOf(*in.Audience)
			c.Audience = &aud
		}
		sec, err := ps.AddSection(r.Context(), a, r.PathValue("profileId"), c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiProfileSection(sec))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/profiles/{profileId}/vaccines", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		vs, err := ps.Vaccines(r.Context(), a, r.PathValue("profileId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := ProfileVaccineList{Vaccines: make([]ProfileVaccine, 0, len(vs))}
		for _, v := range vs {
			out.Vaccines = append(out.Vaccines, apiVaccine(v))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/profiles/{profileId}/vaccines", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateProfileVaccineRequest
		if !decode(w, r, &in) {
			return
		}
		c := profiles.VaccineInput{Name: in.Name, ChangeID: in.ChangeId}
		if in.GivenOn != nil {
			c.GivenOn = *in.GivenOn
		}
		if in.DueOn != nil {
			c.DueOn = *in.DueOn
		}
		if in.Notes != nil {
			c.Notes = *in.Notes
		}
		if in.Audience != nil {
			aud := audienceOf(*in.Audience)
			c.Audience = &aud
		}
		v, err := ps.AddVaccine(r.Context(), a, r.PathValue("profileId"), c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiVaccine(v))
	}))
	mux.HandleFunc("PATCH /v1/groups/{groupId}/profile-vaccines/{vaccineId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in EditProfileVaccineRequest
		if !decode(w, r, &in) {
			return
		}
		v, err := ps.EditVaccine(r.Context(), a, r.PathValue("vaccineId"), in.BaseRevision, profiles.VaccineEdit{Name: in.Name, GivenOn: in.GivenOn, DueOn: in.DueOn, Notes: in.Notes}, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiVaccine(v))
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/profile-vaccines/{vaccineId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ps.DeleteVaccine(r.Context(), a, r.PathValue("vaccineId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("PATCH /v1/groups/{groupId}/profile-sections/{sectionId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in EditProfileSectionRequest
		if !decode(w, r, &in) {
			return
		}
		e := profiles.SectionEdit{Title: in.Title}
		if in.Fields != nil {
			f := fieldInputs(in.Fields)
			e.Fields = &f
		}
		sec, err := ps.EditSection(r.Context(), a, r.PathValue("sectionId"), in.BaseRevision, e, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiProfileSection(sec))
	}))
	mux.HandleFunc("DELETE /v1/groups/{groupId}/profile-sections/{sectionId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := ps.DeleteSection(r.Context(), a, r.PathValue("sectionId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("PUT /v1/groups/{groupId}/profile-sections/{sectionId}/audience", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ProfileAudienceRequest
		if !decode(w, r, &in) {
			return
		}
		sec, err := ps.SetAudience(r.Context(), a, r.PathValue("sectionId"), audienceOf(in.Audience))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiProfileSection(sec))
	}))
	now := func() time.Time { return time.Now() }
	mux.HandleFunc("GET /v1/groups/{groupId}/profiles/{profileId}/care-cards", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ps.CareCards(r.Context(), a, r.PathValue("profileId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := CareCardList{Cards: make([]CareCard, 0, len(list))}
		for _, c := range list {
			out.Cards = append(out.Cards, apiCareCard(c, now()))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/profiles/{profileId}/care-cards", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in CreateCareCardRequest
		if !decode(w, r, &in) {
			return
		}
		c := profiles.CareInput{Recipient: in.Recipient, ExpiresAt: in.ExpiresAt}
		if in.Template != nil {
			c.Template = *in.Template
		}
		if in.AllowPrint != nil {
			c.AllowPrint = *in.AllowPrint
		}
		for _, pk := range in.Picks {
			c.Picks = append(c.Picks, profiles.Pick{Section: pk.Section, Fields: pk.Fields})
		}
		card, secret, err := ps.CreateCareCard(r.Context(), a, r.PathValue("profileId"), c)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, CreatedCareCard{Card: apiCareCard(card, now()), Secret: secret})
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/care-cards/{cardId}/preview", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		v, err := ps.PreviewCareCard(r.Context(), a, r.PathValue("cardId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiCareView(v))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/care-cards/{cardId}/access", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ps.CareCardAccess(r.Context(), a, r.PathValue("cardId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, CareCardAccessList{Openings: list})
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/care-cards/{cardId}/revoke", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		c, err := ps.RevokeCareCard(r.Context(), a, r.PathValue("cardId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiCareCard(c, now()))
	}))
	mux.HandleFunc("POST /v1/care-cards/open", func(w http.ResponseWriter, r *http.Request) {
		var in OpenCareCardRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<12)).Decode(&in); err != nil || in.Secret == "" {
			writeError(w, http.StatusBadRequest, "send the card's secret")
			return
		}
		v, err := ps.OpenCareCard(r.Context(), in.Secret)
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Cache-Control", "no-store")
		writeJSON(w, http.StatusOK, apiCareView(v))
	})
	mux.HandleFunc("PUT /v1/groups/{groupId}/profiles/{profileId}/memorial", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ProfileMemorialRequest
		if !decode(w, r, &in) {
			return
		}
		pr, err := ps.SetMemorial(r.Context(), a, r.PathValue("profileId"), in.BaseRevision, in.Memorial, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiProfile(pr))
	}))
	mux.HandleFunc("GET /v1/groups/{groupId}/profiles/{profileId}/care-log", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := ps.CareLog(r.Context(), a, r.PathValue("profileId"), 50)
		if err != nil {
			fail(w, err)
			return
		}
		out := PetCareList{Entries: make([]PetCareEntry, 0, len(list))}
		for _, e := range list {
			out.Entries = append(out.Entries, apiCareEntry(e))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/profiles/{profileId}/care-log", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in LogPetCareRequest
		if !decode(w, r, &in) {
			return
		}
		note, confirm := "", false
		if in.Note != nil {
			note = *in.Note
		}
		if in.Confirm != nil {
			confirm = *in.Confirm
		}
		e, recent, err := ps.LogCare(r.Context(), a, r.PathValue("profileId"), string(in.Kind), note, confirm, in.ChangeId)
		if errors.Is(err, profiles.ErrRecent) && recent != nil {
			re := apiCareEntry(*recent)
			writeJSON(w, http.StatusConflict, PetCareConflict{Error: "this was already logged a moment ago", Recent: &re})
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiCareEntry(e))
	}))
	mux.HandleFunc("POST /v1/groups/{groupId}/profiles/{profileId}/vet-visits", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in RecordVetVisitRequest
		if !decode(w, r, &in) {
			return
		}
		v := profiles.Visit{}
		if in.Note != nil {
			v.Note = *in.Note
		}
		if in.Contact != nil {
			v.Contact = *in.Contact
		}
		if n := in.Next; n != nil {
			nv := &profiles.NextVisit{Date: n.Date, Zone: n.Zone, Calendar: n.Calendar}
			if n.Time != nil {
				nv.Time = *n.Time
			}
			if n.RemindMinutes != nil {
				nv.RemindMinutes = *n.RemindMinutes
			}
			v.Next = nv
		}
		res, err := ps.RecordVisit(r.Context(), a, r.PathValue("profileId"), v, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		out := VetVisitResult{Entry: apiCareEntry(res.Entry)}
		if res.Event != "" {
			ev := res.Event
			out.Event = &ev
		}
		writeJSON(w, http.StatusCreated, out)
	}))
}
