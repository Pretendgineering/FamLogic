package api

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/pretendgineering/famlogic/server/internal/chat"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// ChatService is conversations and messages as the routes use them.
type ChatService interface {
	List(ctx context.Context, a records.Actor) ([]chat.Conversation, error)
	Start(ctx context.Context, a records.Actor, in chat.StartInput) (chat.Conversation, error)
	Send(ctx context.Context, a records.Actor, conv, text string) (chat.Message, error)
	Messages(ctx context.Context, a records.Actor, conv string, limit int) ([]chat.Message, error)
	Supervision(ctx context.Context, a records.Actor) (chat.SupervisionView, error)
	SetSupervision(ctx context.Context, a records.Actor, who string, on bool) (chat.Interval, error)
	ApproveContact(ctx context.Context, a records.Actor, who, contact string, approve bool) error
}

func apiChatConversation(c chat.Conversation) ChatConversation {
	ps := make([]ChatPerson, 0, len(c.Participants))
	for _, p := range c.Participants {
		ps = append(ps, ChatPerson{MembershipId: p.MembershipID, Name: p.Name})
	}
	by := c.SupervisedBy
	if by == nil {
		by = []string{}
	}
	return ChatConversation{Id: c.ID, Kind: c.Kind, Title: c.Title, Participants: ps, Mine: c.Mine, ViaSupervision: c.ViaSupervision, Supervised: c.Supervised, SupervisedBy: by, CreatedAt: c.CreatedAt, LastAt: c.LastAt}
}

func apiChatInterval(i chat.Interval) ChatInterval {
	return ChatInterval{Id: i.ID, Supervised: ChatPerson{MembershipId: i.Supervised.MembershipID, Name: i.Supervised.Name}, Guardian: ChatPerson{MembershipId: i.Guardian.MembershipID, Name: i.Guardian.Name}, StartAt: i.StartAt, EndAt: i.EndAt}
}

func apiChatMessage(m chat.Message) ChatMessage {
	return ChatMessage{Id: m.ID, SenderId: m.SenderID, Sender: m.Sender, Kind: m.Kind, Text: m.Text, SentAt: m.SentAt, Mine: m.Mine}
}

func chatRoutes(mux *http.ServeMux, id Identity, gs Groups, cs ChatService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, chat.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, chat.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, chat.ErrBad), errors.Is(err, records.ErrBadInput):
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
		if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1<<16)).Decode(v); err != nil {
			writeError(w, http.StatusBadRequest, "send valid JSON with the fields the contract names")
			return false
		}
		return true
	}
	base := "/v1/groups/{groupId}/chat"
	route("GET "+base+"/conversations", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.List(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatConversationList{Conversations: make([]ChatConversation, 0, len(list))}
		for _, c := range list {
			out.Conversations = append(out.Conversations, apiChatConversation(c))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/conversations", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatStart
		if !decode(w, r, &in) {
			return
		}
		c, err := cs.Start(r.Context(), a, chat.StartInput{Title: derefString(in.Title), With: in.With})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiChatConversation(c))
	})
	route("GET "+base+"/conversations/{conversationId}/messages", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		limit, _ := strconv.Atoi(r.URL.Query().Get("limit"))
		list, err := cs.Messages(r.Context(), a, r.PathValue("conversationId"), limit)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatMessageList{Messages: make([]ChatMessage, 0, len(list))}
		for _, m := range list {
			out.Messages = append(out.Messages, apiChatMessage(m))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/conversations/{conversationId}/messages", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatSend
		if !decode(w, r, &in) {
			return
		}
		m, err := cs.Send(r.Context(), a, r.PathValue("conversationId"), in.Text)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiChatMessage(m))
	})
	route("GET "+base+"/supervision", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		v, err := cs.Supervision(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatSupervision{Mine: make([]ChatInterval, 0, len(v.Mine)), Of: make([]ChatInterval, 0, len(v.Of))}
		for _, i := range v.Mine {
			out.Mine = append(out.Mine, apiChatInterval(i))
		}
		for _, i := range v.Of {
			out.Of = append(out.Of, apiChatInterval(i))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+base+"/supervision/{membershipId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatSupervisionSet
		if !decode(w, r, &in) {
			return
		}
		i, err := cs.SetSupervision(r.Context(), a, r.PathValue("membershipId"), in.Supervised)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChatInterval(i))
	})
	route("PUT "+base+"/contacts", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatContactSet
		if !decode(w, r, &in) {
			return
		}
		if err := cs.ApproveContact(r.Context(), a, in.MembershipId, in.ContactId, in.Approved); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
}
