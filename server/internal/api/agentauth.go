package api

import (
	"context"
	"net/http"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/agents"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// AgentAuth checks an agent credential on each use (see agents.Service.Authorize).
type AgentAuth interface {
	Authorize(ctx context.Context, secret, groupID, area, action string) (agents.Decision, error)
	Touch(ctx context.Context, credentialID string) error
}

// agentSession starts the session id of a request made with a credential.
const agentSession = "agent:"

// isAgent says whether a request was made with a credential rather than a person's own sign-in.
func isAgent(p identity.Principal) bool { return strings.HasPrefix(p.SessionID, agentSession) }

// agentOr is authed for a route an agent credential may also use. A person's own sign-in works exactly
// as before. A credential (its secret starts with agents.SecretPrefix) works only here, only for the
// one group it was made for, and only when it was given area and action and its maker still holds
// that right now. The handler then runs as the maker, so the route's own checks apply as well and the
// result is the intersection of the two. A route that does not use agentOr never accepts a credential.
//
// A credential that is unknown, revoked, paused, expired or whose maker's account is off gets the same
// plain refusal as a missing sign-in; one that exists but was not given this, or whose maker lost the
// right, gets "you cannot do that here". The reason is never shown to the caller.
func agentOr(id Identity, ag AgentAuth, area, action string, h func(http.ResponseWriter, *http.Request, identity.Principal)) http.HandlerFunc {
	session := authed(id, h)
	return func(w http.ResponseWriter, r *http.Request) {
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		token = strings.TrimSpace(token)
		if !ok || !strings.HasPrefix(token, agents.SecretPrefix) {
			session(w, r)
			return
		}
		if ag == nil {
			writeError(w, http.StatusUnauthorized, "not signed in")
			return
		}
		d, err := ag.Authorize(r.Context(), token, r.PathValue("groupId"), area, action)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		if !d.Allowed {
			switch d.Reason {
			case agents.DenyGroup, agents.DenyScope, agents.DenyMaker:
				writeError(w, http.StatusForbidden, "you cannot do that here")
			default:
				writeError(w, http.StatusUnauthorized, "not signed in")
			}
			return
		}
		_ = ag.Touch(r.Context(), d.CredentialID)
		r = r.WithContext(records.WithVia(r.Context(), "AI and API access: "+d.Name))
		h(w, r, identity.Principal{AccountID: d.AccountID, SessionID: agentSession + d.CredentialID})
	}
}
