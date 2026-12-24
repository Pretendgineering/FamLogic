package api

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"strconv"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/blobs"
	"github.com/pretendgineering/famlogic/server/internal/chat"
	"github.com/pretendgineering/famlogic/server/internal/identity"
	"github.com/pretendgineering/famlogic/server/internal/polls"
	"github.com/pretendgineering/famlogic/server/internal/records"
)

// ChatService is conversations and messages as the routes use them.
type ChatService interface {
	List(ctx context.Context, a records.Actor) ([]chat.Conversation, error)
	Start(ctx context.Context, a records.Actor, in chat.StartInput) (chat.Conversation, error)
	Send(ctx context.Context, a records.Actor, conv, text string) (chat.Message, error)
	SendWith(ctx context.Context, a records.Actor, conv, text string, files []string) (chat.Message, error)
	OpenAttachment(ctx context.Context, a records.Actor, messageID, fileID string) (blobs.Blob, io.ReadCloser, error)
	Messages(ctx context.Context, a records.Actor, conv string, limit int) ([]chat.Message, error)
	Supervision(ctx context.Context, a records.Actor) (chat.SupervisionView, error)
	SetSupervision(ctx context.Context, a records.Actor, who string, on bool) (chat.Interval, error)
	ApproveContact(ctx context.Context, a records.Actor, who, contact string, approve bool) error
	Edit(ctx context.Context, a records.Actor, id, text string) (chat.Message, error)
	Delete(ctx context.Context, a records.Actor, id string, everyone bool) error
	Versions(ctx context.Context, a records.Actor, id string) ([]chat.Version, error)
	React(ctx context.Context, a records.Actor, id, emoji string, on bool) (chat.Message, error)
	MarkRead(ctx context.Context, a records.Actor, conv string) error
	ReportMessage(ctx context.Context, a records.Actor, id, reason string) (chat.Report, error)
	Reports(ctx context.Context, a records.Actor) ([]chat.Report, error)
	Review(ctx context.Context, a records.Actor, id string) (chat.Review, error)
	Resolve(ctx context.Context, a records.Actor, id string, remove bool) (chat.Report, error)
	Moderators(ctx context.Context, a records.Actor) ([]chat.Person, error)
	Windows(ctx context.Context, group string) (chat.Settings, error)
	SetWindows(ctx context.Context, a records.Actor, in chat.Settings) (chat.Settings, error)
	FileKindsList(ctx context.Context, a records.Actor) ([]chat.FileKinds, error)
	SetFileKinds(ctx context.Context, a records.Actor, who string, images, pdfs bool) error
	SetVoice(ctx context.Context, a records.Actor, who string, on bool) error
	RemovePerson(ctx context.Context, a records.Actor, convID, who string) error
	CreatePoll(ctx context.Context, a records.Actor, convID string, in polls.Input) (chat.Message, polls.Poll, error)
	SupervisedPolls(ctx context.Context, a records.Actor, convID string) ([]chat.SupervisedPoll, error)
	AddPeople(ctx context.Context, a records.Actor, convID string, with []string) (chat.Conversation, error)
	Leave(ctx context.Context, a records.Actor, convID string) error
	ScheduleWith(ctx context.Context, a records.Actor, in chat.ScheduleInput) (chat.Scheduled, error)
	Scheduled(ctx context.Context, a records.Actor) ([]chat.Scheduled, error)
	EditScheduledWith(ctx context.Context, a records.Actor, id string, in chat.ScheduleInput) (chat.Scheduled, error)
	CancelScheduled(ctx context.Context, a records.Actor, id string) error
	SendHeld(ctx context.Context, a records.Actor, id string) (chat.Message, error)
	PinMessage(ctx context.Context, a records.Actor, in chat.PinInput) (string, error)
	Unpin(ctx context.Context, a records.Actor, pinID string) error
	Pins(ctx context.Context, a records.Actor, convID string) ([]chat.Pin, error)
	Block(ctx context.Context, a records.Actor, who string, block bool) error
	Blocked(ctx context.Context, a records.Actor) ([]chat.Person, error)
	SetModerator(ctx context.Context, a records.Actor, who string, on bool) error
}

func apiChatReport(r chat.Report) ChatReport {
	var talk *[]string
	if r.Reviewers != nil {
		talk = &r.TalkTo
	}
	return ChatReport{Id: r.ID, MessageId: r.MessageID, Conversation: r.Conversation, Reporter: r.Reporter, Reason: r.Reason, CreatedAt: r.CreatedAt, State: r.State, ResolvedBy: r.ResolvedBy, ResolvedAt: r.ResolvedAt, Reviewers: r.Reviewers, TalkTo: talk}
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
	return ChatConversation{Id: c.ID, Kind: c.Kind, Title: c.Title, Participants: ps, Mine: c.Mine, ViaSupervision: c.ViaSupervision, Supervised: c.Supervised, SupervisedBy: by, CreatedAt: c.CreatedAt, LastAt: c.LastAt, Unread: &c.Unread, CanRemove: &c.CanRemove}
}

func apiChatInterval(i chat.Interval) ChatInterval {
	return ChatInterval{Id: i.ID, Supervised: ChatPerson{MembershipId: i.Supervised.MembershipID, Name: i.Supervised.Name}, Guardian: ChatPerson{MembershipId: i.Guardian.MembershipID, Name: i.Guardian.Name}, StartAt: i.StartAt, EndAt: i.EndAt}
}

func apiChatMessage(m chat.Message) ChatMessage {
	rs := make([]ChatReaction, 0, len(m.Reactions))
	for _, r := range m.Reactions {
		rs = append(rs, ChatReaction{Emoji: r.Emoji, Count: r.Count, Mine: r.Mine})
	}
	ats := make([]ChatAttachment, 0, len(m.Attachments))
	for _, at := range m.Attachments {
		ats = append(ats, ChatAttachment{Id: at.ID, Name: at.Name, ContentType: at.ContentType, Size: at.Size})
	}
	return ChatMessage{Id: m.ID, SenderId: m.SenderID, Sender: m.Sender, Kind: m.Kind, Text: m.Text, SentAt: m.SentAt, Mine: m.Mine, Edited: &m.Edited, EditedAt: &m.EditedAt, Deleted: &m.Deleted, Reactions: &rs, Attachments: &ats}
}

func apiChatScheduled(x chat.Scheduled) ChatScheduled {
	out := ChatScheduled{Id: x.ID, ConversationId: x.ConversationID, Text: x.Text, SendAt: x.SendAt, State: x.State}
	if x.Reason != "" {
		out.Reason = &x.Reason
	}
	if x.Repeat != "" {
		out.Repeat = &x.Repeat
		if x.RepeatUntil != "" {
			out.RepeatUntil = &x.RepeatUntil
		}
	}
	if len(x.Files) > 0 {
		fs := make([]ChatAttachment, 0, len(x.Files))
		for _, f := range x.Files {
			fs = append(fs, ChatAttachment{Id: f.ID, Name: f.Name, ContentType: f.ContentType, Size: f.Size})
		}
		out.Files = &fs
	}
	return out
}

// scheduleInput reads what the caller said about a scheduled message.
func scheduleInput(in ChatScheduleNew, conv string) chat.ScheduleInput {
	out := chat.ScheduleInput{ConversationID: conv, Text: in.Text, SendAt: in.SendAt}
	if in.AttachmentIds != nil {
		out.Files = *in.AttachmentIds
	}
	if in.Repeat != nil {
		out.Repeat = *in.Repeat
	}
	if in.RepeatUntil != nil {
		out.RepeatUntil = *in.RepeatUntil
	}
	return out
}

func chatRoutes(mux *http.ServeMux, id Identity, gs Groups, cs ChatService) {
	resolve := groupActor(gs)
	fail := func(w http.ResponseWriter, err error) {
		switch {
		case errors.Is(err, chat.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, chat.ErrTooLate):
			writeError(w, http.StatusConflict, "it is too late to change that message")
		case errors.Is(err, chat.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, records.ErrNotAllowed):
			writeError(w, http.StatusForbidden, "you cannot do that here")
		case errors.Is(err, records.ErrNotFound):
			writeError(w, http.StatusNotFound, "not found")
		case errors.Is(err, polls.ErrBad), errors.Is(err, chat.ErrBad), errors.Is(err, records.ErrBadInput):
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
	route("POST "+base+"/conversations/{conversationId}/people", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatAddPeople
		if !decode(w, r, &in) {
			return
		}
		c, err := cs.AddPeople(r.Context(), a, r.PathValue("conversationId"), in.With)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChatConversation(c))
	})
	route("DELETE "+base+"/conversations/{conversationId}/people/{membershipId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.RemovePerson(r.Context(), a, r.PathValue("conversationId"), r.PathValue("membershipId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/conversations/{conversationId}/leave", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.Leave(r.Context(), a, r.PathValue("conversationId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/conversations/{conversationId}/polls", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatPollNew
		if !decode(w, r, &in) {
			return
		}
		pi := polls.Input{Question: in.Question, Options: in.Options, ChangeID: in.ChangeId}
		if in.Multiple != nil {
			pi.Multiple = *in.Multiple
		}
		if in.Anonymous != nil {
			pi.Anonymous = *in.Anonymous
		}
		if in.AllowAdd != nil {
			pi.AllowAdd = *in.AllowAdd
		}
		if in.Results != nil {
			pi.Results = string(*in.Results)
		}
		if in.Closes != nil {
			pi.Closes = in.Closes.UTC().Format(time.RFC3339)
		}
		m, p, err := cs.CreatePoll(r.Context(), a, r.PathValue("conversationId"), pi)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, ChatPollMade{Message: apiChatMessage(m), Poll: apiPoll(p)})
	})
	route("GET "+base+"/conversations/{conversationId}/polls", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.SupervisedPolls(r.Context(), a, r.PathValue("conversationId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatSupervisedPollList{Polls: make([]ChatSupervisedPoll, 0, len(list))}
		for _, x := range list {
			out.Polls = append(out.Polls, ChatSupervisedPoll{MessageId: x.MessageID, SentAt: x.SentAt, Poll: apiPoll(x.Poll)})
		}
		writeJSON(w, http.StatusOK, out)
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
		var files []string
		if in.AttachmentIds != nil {
			files = *in.AttachmentIds
		}
		m, err := cs.SendWith(r.Context(), a, r.PathValue("conversationId"), in.Text, files)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiChatMessage(m))
	})
	route("PATCH "+base+"/messages/{messageId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatEdit
		if !decode(w, r, &in) {
			return
		}
		m, err := cs.Edit(r.Context(), a, r.PathValue("messageId"), in.Text)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChatMessage(m))
	})
	route("DELETE "+base+"/messages/{messageId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		who := r.URL.Query().Get("scope")
		if who != "me" && who != "everyone" {
			writeError(w, http.StatusBadRequest, "say scope=me or scope=everyone")
			return
		}
		if err := cs.Delete(r.Context(), a, r.PathValue("messageId"), who == "everyone"); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/messages/{messageId}/versions", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		vs, err := cs.Versions(r.Context(), a, r.PathValue("messageId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatVersionList{Versions: make([]ChatVersion, 0, len(vs))}
		for _, v := range vs {
			out.Versions = append(out.Versions, ChatVersion{Text: v.Text, ReplacedAt: v.ReplacedAt})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+base+"/messages/{messageId}/reactions", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatReact
		if !decode(w, r, &in) {
			return
		}
		m, err := cs.React(r.Context(), a, r.PathValue("messageId"), in.Emoji, in.Active)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChatMessage(m))
	})
	route("POST "+base+"/conversations/{conversationId}/read", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.MarkRead(r.Context(), a, r.PathValue("conversationId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/messages/{messageId}/report", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatReportRequest
		if !decode(w, r, &in) {
			return
		}
		rep, err := cs.ReportMessage(r.Context(), a, r.PathValue("messageId"), in.Reason)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiChatReport(rep))
	})
	route("GET "+base+"/reports", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		list, err := cs.Reports(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatReportList{Reports: make([]ChatReport, 0, len(list))}
		for _, x := range list {
			out.Reports = append(out.Reports, apiChatReport(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("GET "+base+"/reports/{reportId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		rv, err := cs.Review(r.Context(), a, r.PathValue("reportId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatReview{Report: apiChatReport(rv.Report), Sender: rv.Sender, SentAt: rv.SentAt, Text: rv.Text, Deleted: rv.Deleted, Held: rv.Held, Versions: make([]ChatVersion, 0, len(rv.Versions)), Reads: make([]ChatReviewRead, 0, len(rv.Reads))}
		for _, v := range rv.Versions {
			out.Versions = append(out.Versions, ChatVersion{Text: v.Text, ReplacedAt: v.ReplacedAt})
		}
		for _, x := range rv.Reads {
			out.Reads = append(out.Reads, ChatReviewRead{Reviewer: x.Reviewer, At: x.At})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/reports/{reportId}/resolve", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatResolve
		if !decode(w, r, &in) {
			return
		}
		rep, err := cs.Resolve(r.Context(), a, r.PathValue("reportId"), in.Remove)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChatReport(rep))
	})
	route("GET "+base+"/moderators", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		ms, err := cs.Moderators(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatModeratorList{Moderators: make([]ChatPerson, 0, len(ms))}
		for _, p := range ms {
			out.Moderators = append(out.Moderators, ChatPerson{MembershipId: p.MembershipID, Name: p.Name})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+base+"/moderators/{membershipId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatModeratorSet
		if !decode(w, r, &in) {
			return
		}
		if err := cs.SetModerator(r.Context(), a, r.PathValue("membershipId"), in.Reviewer); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/messages/{messageId}/attachments/{fileId}", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		b, rc, err := cs.OpenAttachment(r.Context(), a, r.PathValue("messageId"), r.PathValue("fileId"))
		if err != nil {
			fail(w, err)
			return
		}
		defer rc.Close()
		h := w.Header()
		h.Set("Content-Type", b.ContentType)
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("Content-Security-Policy", "default-src 'none'; sandbox")
		h.Set("Cache-Control", "private, no-store")
		h.Set("Content-Length", strconv.FormatInt(b.Size, 10))
		disp := "attachment"
		if blobs.Inline(b.ContentType) {
			disp = "inline"
		}
		h.Set("Content-Disposition", disp+"; filename="+strconv.Quote(safeFilename(b.Name)))
		w.WriteHeader(http.StatusOK)
		if _, err := io.Copy(w, rc); err != nil {
			panic(http.ErrAbortHandler)
		}
	})
	route("GET "+base+"/conversations/{conversationId}/pins", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		ps, err := cs.Pins(r.Context(), a, r.PathValue("conversationId"))
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatPinList{Pins: make([]ChatPin, 0, len(ps))}
		for _, p := range ps {
			pin := ChatPin{Id: p.ID, Message: apiChatMessage(p.Message), Shared: p.Shared, PinnedBy: p.PinnedBy, CreatedAt: p.CreatedAt}
			if p.ExpiresAt != "" {
				pin.ExpiresAt = &p.ExpiresAt
			}
			out.Pins = append(out.Pins, pin)
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/pins", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatPinNew
		if !decode(w, r, &in) {
			return
		}
		exp := ""
		if in.ExpiresAt != nil {
			exp = *in.ExpiresAt
		}
		id, err := cs.PinMessage(r.Context(), a, chat.PinInput{MessageID: in.MessageId, Shared: in.Shared, ExpiresAt: exp})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, ChatPinCreated{Id: id})
	})
	route("DELETE "+base+"/pins/{pinId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.Unpin(r.Context(), a, r.PathValue("pinId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/scheduled", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		ss, err := cs.Scheduled(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatScheduledList{Scheduled: make([]ChatScheduled, 0, len(ss))}
		for _, x := range ss {
			out.Scheduled = append(out.Scheduled, apiChatScheduled(x))
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("POST "+base+"/scheduled", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatScheduleNew
		if !decode(w, r, &in) {
			return
		}
		conv := ""
		if in.ConversationId != nil {
			conv = *in.ConversationId
		}
		x, err := cs.ScheduleWith(r.Context(), a, scheduleInput(in, conv))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiChatScheduled(x))
	})
	route("PUT "+base+"/scheduled/{scheduledId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatScheduleNew
		if !decode(w, r, &in) {
			return
		}
		x, err := cs.EditScheduledWith(r.Context(), a, r.PathValue("scheduledId"), scheduleInput(in, ""))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, apiChatScheduled(x))
	})
	route("DELETE "+base+"/scheduled/{scheduledId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		if err := cs.CancelScheduled(r.Context(), a, r.PathValue("scheduledId")); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("POST "+base+"/scheduled/{scheduledId}/send", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		m, err := cs.SendHeld(r.Context(), a, r.PathValue("scheduledId"))
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusCreated, apiChatMessage(m))
	})
	route("GET "+base+"/settings", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		st, err := cs.Windows(r.Context(), a.GroupID)
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ChatSettings{EditMinutes: st.EditMinutes, DeleteMinutes: st.DeleteMinutes})
	})
	route("PUT "+base+"/settings", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatSettings
		if !decode(w, r, &in) {
			return
		}
		st, err := cs.SetWindows(r.Context(), a, chat.Settings{EditMinutes: in.EditMinutes, DeleteMinutes: in.DeleteMinutes})
		if err != nil {
			fail(w, err)
			return
		}
		writeJSON(w, http.StatusOK, ChatSettings{EditMinutes: st.EditMinutes, DeleteMinutes: st.DeleteMinutes})
	})
	route("GET "+base+"/file-kinds", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		ks, err := cs.FileKindsList(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatFileKindsList{Members: make([]ChatFileKinds, 0, len(ks))}
		for _, k := range ks {
			out.Members = append(out.Members, ChatFileKinds{MembershipId: k.MembershipID, Name: k.Name, Images: k.Images, Pdfs: k.PDFs, Voice: &k.Voice})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+base+"/file-kinds/{membershipId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatFileKindsSet
		if !decode(w, r, &in) {
			return
		}
		if err := cs.SetFileKinds(r.Context(), a, r.PathValue("membershipId"), in.Images, in.Pdfs); err != nil {
			fail(w, err)
			return
		}
		if in.Voice != nil {
			if err := cs.SetVoice(r.Context(), a, r.PathValue("membershipId"), *in.Voice); err != nil {
				fail(w, err)
				return
			}
		}
		w.WriteHeader(http.StatusNoContent)
	})
	route("GET "+base+"/blocks", false, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		ps, err := cs.Blocked(r.Context(), a)
		if err != nil {
			fail(w, err)
			return
		}
		out := ChatBlockList{Blocked: make([]ChatPerson, 0, len(ps))}
		for _, p := range ps {
			out.Blocked = append(out.Blocked, ChatPerson{MembershipId: p.MembershipID, Name: p.Name})
		}
		writeJSON(w, http.StatusOK, out)
	})
	route("PUT "+base+"/blocks/{membershipId}", true, func(w http.ResponseWriter, r *http.Request, a records.Actor) {
		var in ChatBlockSet
		if !decode(w, r, &in) {
			return
		}
		if err := cs.Block(r.Context(), a, r.PathValue("membershipId"), in.Blocked); err != nil {
			fail(w, err)
			return
		}
		w.WriteHeader(http.StatusNoContent)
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
		if in.Supervised {
			setAuditAction(w, "chat.supervision.on")
		} else {
			setAuditAction(w, "chat.supervision.off")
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
