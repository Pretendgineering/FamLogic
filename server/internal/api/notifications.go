package api

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/notify"
)

// Outbox is the calling device's notification outbox.
type Outbox interface {
	Next(ctx context.Context, deviceID string, limit int) ([]notify.Item, error)
	Confirm(ctx context.Context, deviceID string, ids []string) (int, error)
	Pending(ctx context.Context, deviceID string) (int, error)
}

// shown is what a device may be told about an alert at its preview level: hidden gives only the group,
// sender adds the category and full adds the record. The same rule as the Web Push payload.
func shown(it notify.Item) NotificationItem {
	n := NotificationItem{Id: it.ID, GroupId: it.GroupID, Priority: NotificationItemPriority(it.Priority), CreatedAt: it.CreatedAt}
	switch notify.PreviewOf(it.Category, it.Priority, it.Preview) {
	case "full":
		n.Category, n.RecordRef = &it.Category, &it.RecordRef
	case "sender":
		n.Category = &it.Category
	}
	if n.Category != nil && it.Count > 0 {
		c := it.Count
		n.Count = &c
	}
	return n
}

func notificationRoutes(mux *http.ServeMux, id Identity, out Outbox) {
	mux.HandleFunc("GET /v1/notifications", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		limit := 50
		if v := r.URL.Query().Get("limit"); v != "" {
			n, err := strconv.Atoi(v)
			if err != nil || n < 1 || n > 100 {
				writeError(w, http.StatusBadRequest, "limit is 1 to 100")
				return
			}
			limit = n
		}
		items, err := out.Next(r.Context(), p.DeviceID, limit)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		list := NotificationList{Items: []NotificationItem{}}
		for _, it := range items {
			list.Items = append(list.Items, shown(it))
		}
		writeJSON(w, http.StatusOK, list)
	}))
	mux.HandleFunc("POST /v1/notifications/confirm", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		var in NotificationConfirm
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, maxBody)).Decode(&in); err != nil || len(in.Ids) == 0 || len(in.Ids) > 100 {
			writeError(w, http.StatusBadRequest, "send between 1 and 100 ids")
			return
		}
		n, err := out.Confirm(r.Context(), p.DeviceID, in.Ids)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		writeJSON(w, http.StatusOK, NotificationConfirmed{Confirmed: n})
	}))
}
