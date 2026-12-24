package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/policy"
	"github.com/pretendgineering/famlogic/server/internal/profiles"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

func apiContact(c profiles.Contact) Contact {
	out := Contact{Id: c.ID, Revision: c.Revision, Name: c.Name, Nickname: c.Nickname, Organization: c.Organization, Title: c.Title,
		Relationship: c.Relationship, Emergency: c.Emergency, Preferred: c.Preferred, Birthday: c.Birthday, Member: c.Member,
		Shared: c.Shared, Owner: c.Owner, Notes: c.Notes, HasNotes: c.HasNotes, Details: make([]ContactDetail, 0, len(c.Details)),
		Links: nonNil(c.Links)}
	if c.Photo != "" {
		photo, rev := c.Photo, c.PhotoRev
		out.Photo, out.PhotoRevision = &photo, &rev
	}
	if c.Emoji != "" {
		e := c.Emoji
		out.Emoji = &e
	}
	for _, d := range c.Details {
		d := d
		out.Details = append(out.Details, ContactDetail{Id: &d.ID, Kind: ContactDetailKind(d.Kind), Label: &d.Label, Value: d.Value})
	}
	aud := TaskAudience{Kind: TaskAudienceKind(c.Audience.Kind)}
	if len(c.Audience.IDs) > 0 {
		ids := c.Audience.IDs
		aud.Ids = &ids
	}
	out.Audience = aud
	return out
}

func apiContacts(in []profiles.Contact) []Contact {
	out := make([]Contact, 0, len(in))
	for _, c := range in {
		out = append(out, apiContact(c))
	}
	return out
}

func contactInput(in ContactRequest) profiles.ContactInput {
	c := profiles.ContactInput{Name: in.Name, ChangeID: in.ChangeId}
	set := func(dst *string, v *string) {
		if v != nil {
			*dst = *v
		}
	}
	set(&c.Nickname, in.Nickname)
	set(&c.Organization, in.Organization)
	set(&c.Title, in.Title)
	set(&c.Relationship, in.Relationship)
	set(&c.Birthday, in.Birthday)
	set(&c.Member, in.Member)
	set(&c.Notes, in.Notes)
	set(&c.Preferred, in.Preferred)
	c.Emoji = in.Emoji
	if in.Emergency != nil {
		c.Emergency = *in.Emergency
	}
	if in.Shared != nil {
		c.Shared = *in.Shared
	}
	if in.Confirm != nil {
		c.Confirm = *in.Confirm
	}
	if in.Links != nil {
		c.Links = *in.Links
	}
	if in.Details != nil {
		for _, d := range *in.Details {
			x := profiles.ContactDetail{Kind: string(d.Kind), Value: d.Value}
			if d.Label != nil {
				x.Label = *d.Label
			}
			c.Details = append(c.Details, x)
		}
	}
	if in.Audience != nil {
		aud := audienceOf(*in.Audience)
		c.Audience = &aud
	}
	return c
}

func requestOf(c profiles.ContactInput) ContactRequest {
	r := ContactRequest{Name: c.Name, Nickname: &c.Nickname, Organization: &c.Organization, Title: &c.Title, Relationship: &c.Relationship,
		Birthday: &c.Birthday, Emergency: &c.Emergency}
	ds := make([]ContactDetail, 0, len(c.Details))
	for _, d := range c.Details {
		d := d
		ds = append(ds, ContactDetail{Kind: ContactDetailKind(d.Kind), Label: &d.Label, Value: d.Value})
	}
	r.Details = &ds
	return r
}

// ContactService is what the contact routes need.
type ContactService interface {
	Contacts(ctx context.Context, a records.Actor) ([]profiles.Contact, error)
	GetContact(ctx context.Context, a records.Actor, id string) (profiles.Contact, error)
	CreateContact(ctx context.Context, a records.Actor, in profiles.ContactInput) (profiles.Contact, []profiles.Contact, error)
	EditContact(ctx context.Context, a records.Actor, id string, base int, in profiles.ContactInput) (profiles.Contact, error)
	ShareContact(ctx context.Context, a records.Actor, id string, aud policy.Audience) (profiles.Contact, error)
	DeleteContact(ctx context.Context, a records.Actor, id string) error
	SetContactPhoto(ctx context.Context, a records.Actor, id string, base int, blobID, changeID string) (profiles.Contact, error)
	ExportVCard(ctx context.Context, a records.Actor, id string, withNotes bool) (string, error)
	PreviewImport(ctx context.Context, a records.Actor, text string) ([]profiles.ImportItem, error)
	ImportContacts(ctx context.Context, a records.Actor, text string, picks []int, shared, addDuplicates bool, changeID string) ([]profiles.Contact, []string, error)
}

func contactRoutes(mux *http.ServeMux, id Identity, gs Groups, cs ContactService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		var res *policy.ResolutionError
		switch {
		case errors.Is(err, profiles.ErrNotFound):
			writeError(w, http.StatusNotFound, "no such contact")
		case errors.Is(err, profiles.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.As(err, &res), errors.Is(err, profiles.ErrBad), errors.Is(err, records.ErrBadInput), errors.Is(err, records.ErrReserved):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	dup := func(w http.ResponseWriter, sim []profiles.Contact) {
		writeJSON(w, http.StatusConflict, ContactDuplicate{Error: "a contact like this is already visible", Similar: apiContacts(sim)})
	}
	decode := func(w http.ResponseWriter, r *http.Request, v any) bool {
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4<<20)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	base := "/v1/groups/{groupId}/"
	mux.HandleFunc("GET "+base+"contacts", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		list, err := cs.Contacts(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ContactList{Contacts: apiContacts(list)})
	}))
	mux.HandleFunc("POST "+base+"contacts", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ContactRequest
		if !decode(w, r, &in) {
			return
		}
		c, sim, err := cs.CreateContact(r.Context(), a, contactInput(in))
		if errors.Is(err, profiles.ErrDuplicate) {
			dup(w, sim)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiContact(c))
	}))
	mux.HandleFunc("PUT "+base+"contacts/{contactId}/photo", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in SetProfilePhotoRequest
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<20)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return
		}
		c, err := cs.SetContactPhoto(r.Context(), a, r.PathValue("contactId"), in.BaseRevision, in.BlobId, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiContact(c))
	}))
	mux.HandleFunc("GET "+base+"contacts/{contactId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		c, err := cs.GetContact(r.Context(), a, r.PathValue("contactId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiContact(c))
	}))
	mux.HandleFunc("PATCH "+base+"contacts/{contactId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in EditContactRequest
		if !decode(w, r, &in) {
			return
		}
		c, err := cs.EditContact(r.Context(), a, r.PathValue("contactId"), in.BaseRevision, contactInput(in.Contact))
		if errors.Is(err, profiles.ErrDuplicate) {
			dup(w, nil)
			return
		}
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiContact(c))
	}))
	mux.HandleFunc("DELETE "+base+"contacts/{contactId}", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		if err := cs.DeleteContact(r.Context(), a, r.PathValue("contactId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("PUT "+base+"contacts/{contactId}/audience", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ProfileAudienceRequest
		if !decode(w, r, &in) {
			return
		}
		c, err := cs.ShareContact(r.Context(), a, r.PathValue("contactId"), audienceOf(in.Audience))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiContact(c))
	}))
	mux.HandleFunc("GET "+base+"contacts/{contactId}/vcard", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		text, err := cs.ExportVCard(r.Context(), a, r.PathValue("contactId"), r.URL.Query().Get("notes") == "true")
		if err != nil {
			fail(w, err)
			return
		}
		w.Header().Set("Content-Type", "text/vcard; charset=utf-8")
		w.Header().Set("Cache-Control", "no-store")
		_, _ = w.Write([]byte(text))
	}))
	mux.HandleFunc("POST "+base+"contacts-import/preview", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, false)
		if !ok {
			return
		}
		var in VcardRequest
		if !decode(w, r, &in) {
			return
		}
		items, err := cs.PreviewImport(r.Context(), a, in.Vcard)
		if err != nil {
			fail(w, err)
			return
		}
		out := ContactImportPreview{Items: make([]ContactImportItem, 0, len(items))}
		for _, it := range items {
			out.Items = append(out.Items, ContactImportItem{Contact: requestOf(it.Contact), Similar: apiContacts(it.Similar)})
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST "+base+"contacts-import", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		a, ok := resolve(w, r, p, true)
		if !ok {
			return
		}
		var in ImportContactsRequest
		if !decode(w, r, &in) {
			return
		}
		shared, add := in.Shared != nil && *in.Shared, in.AddDuplicates != nil && *in.AddDuplicates
		added, skipped, err := cs.ImportContacts(r.Context(), a, in.Vcard, in.Picks, shared, add, in.ChangeId)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ContactImportResult{Added: apiContacts(added), Skipped: nonNil(skipped)})
	}))
}
