package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/backupdest"
	"github.com/pretendgineering/famlogic/server/internal/identity"
)

// BackupDestinations manages where backups are copied to (spec 12.11).
type BackupDestinations interface {
	List(ctx context.Context) ([]backupdest.Destination, error)
	Create(ctx context.Context, actor string, in backupdest.Input) (backupdest.Destination, error)
	Update(ctx context.Context, id string, in backupdest.Input) (backupdest.Destination, error)
	Delete(ctx context.Context, id string) error
	Run(ctx context.Context, id string) (backupdest.Destination, error)
}

func backupDestinationJSON(d backupdest.Destination, now time.Time) BackupDestination {
	return BackupDestination{
		Id: d.ID, Name: d.Name, Kind: d.Kind, Path: d.Path, Keep: d.Keep, EveryHours: d.EveryHours, Enabled: d.Enabled,
		LastAttemptAt: d.LastAttemptAt, LastState: BackupDestinationLastState(d.LastState), LastError: d.LastError,
		LastTransferAt: d.LastTransferAt, LastTransferOk: d.LastTransferOK, LastVerifyAt: d.LastVerifyAt, LastVerifyOk: d.LastVerifyOK,
		LastGoodAt: d.LastGoodAt, LastFile: d.LastFile, Problem: d.Problem(now), HasSecret: d.HasSecret,
		Host: strp(d.Host), Port: intp(d.Port), Username: strp(d.Username), HostKeyFingerprint: strp(d.HostKey), Endpoint: strp(d.Endpoint), Region: strp(d.Region), Bucket: strp(d.Bucket),
	}
}

func strp(s string) *string {
	if s == "" {
		return nil
	}
	return &s
}

func intp(n int) *int {
	if n == 0 {
		return nil
	}
	return &n
}

func backupDestinationRoutes(mux *http.ServeMux, id Identity, b BackupDestinations) {
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, backupdest.ErrNotFound):
			writeError(w, http.StatusNotFound, err.Error())
		case errors.Is(err, backupdest.ErrInvalid):
			writeError(w, http.StatusBadRequest, err.Error())
		default:
			writeError(w, http.StatusInternalServerError, "something went wrong")
		}
	}
	input := func(w http.ResponseWriter, r *http.Request) (backupdest.Input, bool) {
		var in BackupDestinationInput
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(&in); err != nil {
			writeError(w, http.StatusBadRequest, "send a name and a folder")
			return backupdest.Input{}, false
		}
		out := backupdest.Input{Name: in.Name, Path: in.Path, Enabled: in.Enabled != nil && *in.Enabled}
		if in.Kind != nil {
			out.Kind = string(*in.Kind)
		}
		sv := func(p *string) string {
			if p == nil {
				return ""
			}
			return *p
		}
		out.Host, out.Username, out.Password, out.PrivateKey = sv(in.Host), sv(in.Username), sv(in.Password), sv(in.PrivateKey)
		out.Endpoint, out.Region, out.Bucket, out.AccessKeyID, out.SecretAccessKey = sv(in.Endpoint), sv(in.Region), sv(in.Bucket), sv(in.AccessKeyId), sv(in.SecretAccessKey)
		if in.Port != nil {
			out.Port = *in.Port
		}
		if in.Keep != nil {
			out.Keep = *in.Keep
		}
		if in.EveryHours != nil {
			out.EveryHours = *in.EveryHours
		}
		return out, true
	}
	mux.HandleFunc("GET /v1/server/backup-destinations", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		ds, err := b.List(r.Context())
		if err != nil {
			fail(w, err)
			return
		}
		out := BackupDestinationList{Destinations: []BackupDestination{}}
		for _, d := range ds {
			out.Destinations = append(out.Destinations, backupDestinationJSON(d, time.Now()))
		}
		writeJSON(w, http.StatusOK, out)
	}))
	mux.HandleFunc("POST /v1/server/backup-destinations", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		in, ok := input(w, r)
		if !ok {
			return
		}
		d, err := b.Create(r.Context(), p.AccountID, in)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, backupDestinationJSON(d, time.Now()))
	}))
	mux.HandleFunc("PATCH /v1/server/backup-destinations/{destinationId}", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		in, ok := input(w, r)
		if !ok {
			return
		}
		d, err := b.Update(r.Context(), r.PathValue("destinationId"), in)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, backupDestinationJSON(d, time.Now()))
	}))
	mux.HandleFunc("DELETE /v1/server/backup-destinations/{destinationId}", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		if err := b.Delete(r.Context(), r.PathValue("destinationId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	}))
	mux.HandleFunc("POST /v1/server/backup-destinations/{destinationId}/run", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		d, err := b.Run(r.Context(), r.PathValue("destinationId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, backupDestinationJSON(d, time.Now()))
	}))
}
