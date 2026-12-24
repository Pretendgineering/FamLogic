package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/identity"
)

// Live reads the journal heads of a person's groups.
type Live interface {
	Heads(ctx context.Context, accountID string) (map[string]int64, error)
}

// eventRoutes serves GET /v1/events: one server-sent-events stream per device
// carrying only {group, seq} hints (spec 12.7), never record contents. The
// stream ends when the session or device is revoked, and stops hinting about a
// group the person has lost.
func eventRoutes(mux *http.ServeMux, id Identity, live Live, out Outbox, tick time.Duration) {
	if tick <= 0 {
		tick = time.Second
	}
	mux.HandleFunc("GET /v1/events", authed(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		fl, ok := w.(http.Flusher)
		if !ok {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		token, _ := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		token = strings.TrimSpace(token)
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-store")
		w.Header().Set("X-Accel-Buffering", "no")
		w.WriteHeader(http.StatusOK)
		fmt.Fprint(w, ": connected\n\n")
		fl.Flush()

		sent := map[string]int64{}
		noticed := 0
		beat := 0
		t := time.NewTicker(tick)
		defer t.Stop()
		for {
			// The device may have been revoked since the last look.
			if _, err := id.Authenticate(r.Context(), token); err != nil {
				return
			}
			heads, err := live.Heads(r.Context(), p.AccountID)
			if err != nil {
				return
			}
			for g, seq := range heads {
				if last, seen := sent[g]; !seen || seq != last {
					b, _ := json.Marshal(struct {
						Group string `json:"group"`
						Seq   int64  `json:"seq"`
					}{g, seq})
					fmt.Fprintf(w, "event: hint\ndata: %s\n\n", b)
					sent[g] = seq
				}
			}
			for g := range sent {
				if _, still := heads[g]; !still {
					delete(sent, g)
				}
			}
			if out != nil {
				if n, err := out.Pending(r.Context(), p.DeviceID); err == nil && n != noticed {
					fmt.Fprintf(w, "event: notice\ndata: {\"pending\":%d}\n\n", n)
					noticed = n
				}
			}
			if beat++; beat%15 == 0 {
				fmt.Fprint(w, ": keep-alive\n\n")
			}
			fl.Flush()
			select {
			case <-r.Context().Done():
				return
			case <-t.C:
			}
		}
	}))
}
