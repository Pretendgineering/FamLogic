package api

import (
	"context"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/pretendgineering/famlogic/server/internal/audit"
	"github.com/pretendgineering/famlogic/server/internal/identity"
)

// AuditService is the audit log the console reads.
type AuditService interface {
	AuditWriter
	List(ctx context.Context, f audit.Filter) ([]audit.Row, error)
	Check(ctx context.Context) (rows int, brokenAt string, err error)
}

func auditRoutes(mux *http.ServeMux, id Identity, as AuditService) {
	// Reading the log is itself something done with Server Admin Mode, so it is recorded like the rest.
	mux.HandleFunc("GET /v1/server/audit", elevatedOnly(id, func(w http.ResponseWriter, r *http.Request, p identity.Principal) {
		q := r.URL.Query()
		limit, _ := strconv.Atoi(q.Get("limit"))
		list, err := as.List(r.Context(), audit.Filter{Actor: q.Get("actor"), Subject: q.Get("subject"), Action: q.Get("action"), Limit: limit})
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		rows, broken, err := as.Check(r.Context())
		if err != nil {
			writeError(w, http.StatusInternalServerError, "something went wrong")
			return
		}
		out := AuditLog{Entries: make([]AuditEntry, 0, len(list)), Chain: AuditChain{Rows: rows, Intact: broken == ""}}
		if broken != "" {
			out.Chain.BrokenAt = &broken
		}
		for _, x := range list {
			e := AuditEntry{Id: x.ID, At: x.At, Action: x.Action, Late: x.Late}
			if x.Group != "" {
				e.GroupId = &x.Group
			}
			if x.Actor != "" {
				e.Actor = &x.ActorName
			}
			if x.Subject != "" {
				e.Subject = &x.SubjectName
			}
			if x.Target != "" {
				e.Target = &x.Target
			}
			if x.Detail != "" {
				e.Detail = &x.Detail
			}
			out.Entries = append(out.Entries, e)
		}
		writeJSON(w, http.StatusOK, out)
	}))
}

// auditedRoutes lists the changes and reads that are put on the record once they succeed. The words are fixed so a reader meets the same
// ones every time. Each entry says what was done, by whom and to which ids, never what was inside: the detail is the route, not the body.
// pathNames finds the ids in a route pattern, so every id in the path becomes part of the entry's target.
var pathNames = regexp.MustCompile(`\{(\w+)\}`)

var auditedRoutes = map[string]string{
	"DELETE /v1/server/backup-destinations/{destinationId}":                                  "delete.deleteBackupDestination",
	"DELETE /v1/server/webhook-hosts/{host}":                                                 "delete.removeWebhookHost",
	"DELETE /v1/groups/{groupId}/meetings/{meetingId}":                                       "delete.deleteMeeting",
	"DELETE /v1/groups/{groupId}/dietary-tags/{tagId}":                                       "delete.deleteDietaryTag",
	"DELETE /v1/groups/{groupId}/maintenance/assets/{assetId}/fuel/{fillId}":                 "delete.removeFillUp",
	"DELETE /v1/groups/{groupId}/maintenance/assets/{assetId}/documents/{documentId}":        "delete.removeMaintenanceDocument",
	"DELETE /v1/groups/{groupId}/profiles/{profileId}":                                       "delete.deleteProfile",
	"DELETE /v1/groups/{groupId}/profile-vaccines/{vaccineId}":                               "delete.deleteProfileVaccine",
	"DELETE /v1/groups/{groupId}/profile-sections/{sectionId}":                               "delete.deleteProfileSection",
	"DELETE /v1/groups/{groupId}/contacts/{contactId}":                                       "delete.deleteContact",
	"DELETE /v1/groups/{groupId}/day-profiles/kinds/{profileId}":                             "delete.retireDayProfile",
	"DELETE /v1/groups/{groupId}/day-profiles/assignments/{assignmentId}":                    "delete.removeDayAssignment",
	"DELETE /v1/groups/{groupId}/checklist-templates/{templateId}":                           "delete.retireChecklistTemplate",
	"DELETE /v1/groups/{groupId}/snoozes/{snoozeId}":                                         "delete.cancelReminderSnooze",
	"DELETE /v1/groups/{groupId}/tasks/{taskId}":                                             "delete.deleteTask",
	"DELETE /v1/groups/{groupId}/feed/comments/{commentId}":                                  "delete.deleteFeedComment",
	"DELETE /v1/groups/{groupId}/feed/posts/{postId}":                                        "delete.deleteFeedPost",
	"DELETE /v1/groups/{groupId}/polls/{pollId}":                                             "delete.deletePoll",
	"DELETE /v1/groups/{groupId}/boards/{boardId}":                                           "delete.deleteBoard",
	"DELETE /v1/groups/{groupId}/notices/{noticeId}":                                         "delete.deleteBoardNotice",
	"DELETE /v1/groups/{groupId}/calendars/{calendarId}":                                     "delete.deleteCalendar",
	"DELETE /v1/groups/{groupId}/proposals/{proposalId}":                                     "delete.withdrawCalendarProposal",
	"DELETE /v1/groups/{groupId}/events/{eventId}/guests/{linkId}":                           "delete.revokeGuestLink",
	"DELETE /v1/groups/{groupId}/calendar/feeds/{feedId}":                                    "delete.revokeCalendarFeed",
	"DELETE /v1/groups/{groupId}/events/{eventId}":                                           "delete.deleteCalendarEvent",
	"DELETE /v1/groups/{groupId}/tasks/{taskId}/chore":                                       "delete.retireChore",
	"DELETE /v1/groups/{groupId}/chores/absences/{absenceId}":                                "delete.removeChoreAbsence",
	"DELETE /v1/groups/{groupId}/rewards/catalog/{itemId}":                                   "delete.retireReward",
	"DELETE /v1/groups/{groupId}/rewards/habits/{habitId}":                                   "delete.retireHabit",
	"DELETE /v1/groups/{groupId}/routines/{routineId}":                                       "delete.retireRoutine",
	"DELETE /v1/groups/{groupId}/wake-schedules/{scheduleId}":                                "delete.retireWakeSchedule",
	"DELETE /v1/groups/{groupId}/blobs/{blobId}":                                             "delete.deleteBlob",
	"DELETE /v1/groups/{groupId}/timelines/{timelineId}":                                     "delete.retireTimeline",
	"DELETE /v1/groups/{groupId}/recipes/{recipeId}":                                         "delete.retireRecipe",
	"DELETE /v1/groups/{groupId}/trips/{tripId}":                                             "delete.removeTrip",
	"DELETE /v1/groups/{groupId}/trips/{tripId}/stops/{stopId}":                              "delete.removeTripStop",
	"DELETE /v1/groups/{groupId}/trips/{tripId}/bookings/{bookingId}":                        "delete.removeTripBooking",
	"DELETE /v1/groups/{groupId}/trips/{tripId}/calendar":                                    "delete.removeTripFromCalendar",
	"DELETE /v1/groups/{groupId}/meals/{mealId}":                                             "delete.removeMeal",
	"DELETE /v1/groups/{groupId}/pantry/{itemId}":                                            "delete.retirePantryItem",
	"DELETE /v1/groups/{groupId}/progress/{trackerId}":                                       "delete.archiveTracker",
	"DELETE /v1/groups/{groupId}/progress/{trackerId}/entries/{entryId}":                     "delete.removeTrackerEntry",
	"DELETE /v1/groups/{groupId}/timers/presets/{presetId}":                                  "delete.deleteTimerPreset",
	"DELETE /v1/groups/{groupId}/display-profiles/{profileId}":                               "delete.retireDisplayProfile",
	"DELETE /v1/groups/{groupId}/cameras/{cameraId}":                                         "delete.deleteCamera",
	"DELETE /v1/groups/{groupId}/cameras/frigate":                                            "delete.removeFrigate",
	"DELETE /v1/groups/{groupId}/immich-sources/{sourceId}":                                  "delete.deleteImmichSource",
	"DELETE /v1/server/outbound-hosts/{host}":                                                "delete.removeOutboundHost",
	"DELETE /v1/groups/{groupId}/shared-screen-pin":                                          "delete.clearScreenPin",
	"DELETE /v1/groups/{groupId}/albums/{albumId}":                                           "delete.deleteAlbum",
	"DELETE /v1/groups/{groupId}/album-photos/{photoId}":                                     "delete.deleteAlbumPhoto",
	"DELETE /v1/groups/{groupId}/displays/{displayId}/pairing":                               "delete.unpairDisplay",
	"DELETE /v1/groups/{groupId}/displays/{displayId}":                                       "delete.retireDisplay",
	"DELETE /v1/groups/{groupId}/launcher/devices/{deviceId}":                                "delete.retireLauncherDevice",
	"DELETE /v1/groups/{groupId}/places/{placeId}":                                           "delete.archivePlace",
	"DELETE /v1/groups/{groupId}/place-reminders/{reminderId}":                               "delete.removePlaceReminder",
	"DELETE /v1/groups/{groupId}/journeys/saved/{savedId}":                                   "delete.removeSavedJourney",
	"DELETE /v1/groups/{groupId}/privacy-zones/{zoneId}":                                     "delete.removePrivacyZone",
	"DELETE /v1/groups/{groupId}/safety/plans/{planId}":                                      "delete.removeSafetyPlan",
	"DELETE /v1/groups/{groupId}/safety/emergency":                                           "delete.removeMyEmergencyCard",
	"DELETE /v1/groups/{groupId}/chat/messages/{messageId}":                                  "delete.deleteChatMessage",
	"PUT /v1/groups/{groupId}/members/{membershipId}/admin":                                  "member.admin.set",
	"DELETE /v1/groups/{groupId}/members/{membershipId}":                                     "member.removed",
	"PUT /v1/groups/{groupId}/members/{membershipId}/suspension":                             "member.suspension.set",
	"DELETE /v1/groups/{groupId}/membership":                                                 "member.left",
	"POST /v1/groups/{groupId}/archive":                                                      "group.archived",
	"POST /v1/groups/{groupId}/deletion":                                                     "group.deletion.requested",
	"POST /v1/groups/{groupId}/deletion/approve":                                             "group.deletion.approved",
	"POST /v1/groups/{groupId}/deletion/cancel":                                              "group.deletion.cancelled",
	"POST /v1/groups/{groupId}/tasks/{taskId}/restore":                                       "task.restored",
	"POST /v1/groups/{groupId}/tasks/{taskId}/versions/{revision}/restore":                   "task.version.restored",
	"POST /v1/groups/{groupId}/events/{eventId}/restore":                                     "event.restored",
	"PUT /v1/groups/{groupId}/members/{membershipId}/preset":                                 "member.preset.set",
	"POST /v1/groups/{groupId}/members/{membershipId}/overrides/reset":                       "member.overrides.reset",
	"POST /v1/groups/{groupId}/presets":                                                      "preset.created",
	"PUT /v1/groups/{groupId}/presets/{presetId}":                                            "preset.changed",
	"POST /v1/me/totp/begin":                                                                 "signin.totp.begun",
	"POST /v1/me/totp/confirm":                                                               "signin.totp.on",
	"POST /v1/me/totp/disable":                                                               "signin.totp.off",
	"POST /v1/app-passwords":                                                                 "key.app-password.created",
	"DELETE /v1/app-passwords/{appPasswordId}":                                               "key.app-password.revoked",
	"POST /v1/pairing-codes":                                                                 "signin.pairing-code.created",
	"DELETE /v1/pairing-codes/{id}":                                                          "signin.pairing-code.revoked",
	"DELETE /v1/session/others":                                                              "signin.others-signed-out",
	"DELETE /v1/invitations/{invitationId}":                                                  "invitation.revoked",
	"POST /v1/groups/{groupId}/agent-credentials":                                            "key.agent.created",
	"POST /v1/groups/{groupId}/agent-credentials/{credentialId}/suspend":                     "key.agent.suspended",
	"POST /v1/groups/{groupId}/agent-credentials/{credentialId}/resume":                      "key.agent.resumed",
	"POST /v1/groups/{groupId}/agent-credentials/{credentialId}/revoke":                      "key.agent.revoked",
	"POST /v1/groups/{groupId}/agent-credentials/{credentialId}/webhooks":                    "key.webhook.created",
	"DELETE /v1/groups/{groupId}/agent-credentials/{credentialId}/webhooks/{webhookId}":      "key.webhook.deleted",
	"POST /v1/groups/{groupId}/agent-credentials/{credentialId}/webhooks/{webhookId}/resume": "key.webhook.resumed",
	"POST /v1/groups/{groupId}/chat/messages/{messageId}/report":                             "chat.report.made",
	"GET /v1/groups/{groupId}/chat/reports":                                                  "chat.reports.listed",
	"GET /v1/groups/{groupId}/chat/reports/{reportId}":                                       "chat.report.opened",
	"POST /v1/groups/{groupId}/chat/reports/{reportId}/resolve":                              "chat.report.resolved",
	"PUT /v1/groups/{groupId}/chat/supervision/{membershipId}":                               "chat.supervision.set",
	"GET /v1/groups/{groupId}/safety/emergency/{membershipId}":                               "emergency.card.opened",
	"GET /v1/groups/{groupId}/safety/emergency/shared":                                       "emergency.cards.listed",
	"POST /v1/groups/{groupId}/exports":                                                      "export.made",
	"PUT /v1/groups/{groupId}/cameras/{cameraId}/viewers/{membershipId}":                     "camera.view.granted",
	"DELETE /v1/groups/{groupId}/cameras/{cameraId}/viewers/{membershipId}":                  "camera.view.revoked",
	"PUT /v1/groups/{groupId}/cameras/{cameraId}/displays/{displayId}":                       "camera.display.granted",
	"DELETE /v1/groups/{groupId}/cameras/{cameraId}/displays/{displayId}":                    "camera.display.revoked",
	"POST /v1/groups/{groupId}/launcher/devices/{deviceId}/grants":                           "launcher.access.granted",
	"DELETE /v1/groups/{groupId}/launcher/devices/{deviceId}/grants":                         "launcher.access.revoked",
	"DELETE /v1/groups/{groupId}/location/history":                                           "location.history.deleted",
	"PUT /v1/groups/{groupId}/vault/editor":                                                  "vault.editor.set",
	"POST /v1/groups/{groupId}/vault/reviews/{reviewId}/resolve":                             "vault.review.resolved",
}

// AuditWriter takes entries for things done outside Server Admin Mode. These never refuse or slow the action: Record is tried once and kept
// for later if the log is unavailable, marked as written afterwards. Safety in particular never waits on the log.
type AuditWriter interface {
	RecordLater(ctx context.Context, e audit.Entry)
}

type statusWriter struct {
	http.ResponseWriter
	code   int
	action string // a route may name a more exact action once it knows what it did, for example supervision turned on or off
}

// setAuditAction lets a listed route say which action it really was. Nothing happens when the route is not audited.
func setAuditAction(w http.ResponseWriter, action string) {
	if sw, ok := w.(*statusWriter); ok {
		sw.action = action
	}
}

func (w *statusWriter) WriteHeader(c int) {
	if w.code == 0 {
		w.code = c
	}
	w.ResponseWriter.WriteHeader(c)
}

func (w *statusWriter) Write(b []byte) (int, error) {
	if w.code == 0 {
		w.code = http.StatusOK
	}
	return w.ResponseWriter.Write(b)
}

func (w *statusWriter) Flush() {
	if f, ok := w.ResponseWriter.(http.Flusher); ok {
		f.Flush()
	}
}

// auditing wraps the router: after a listed route succeeds it writes one entry. Who did it comes from the same sign-in the route used.
func auditing(mux *http.ServeMux, id Identity, w AuditWriter) http.Handler {
	return http.HandlerFunc(func(rw http.ResponseWriter, r *http.Request) {
		_, pattern := mux.Handler(r)
		action, ok := auditedRoutes[pattern]
		if !ok {
			mux.ServeHTTP(rw, r)
			return
		}
		sw := &statusWriter{ResponseWriter: rw}
		mux.ServeHTTP(sw, r)
		if sw.code < 200 || sw.code > 299 {
			return
		}
		token, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
		if !ok {
			return
		}
		p, err := id.Authenticate(context.WithoutCancel(r.Context()), strings.TrimSpace(token))
		if err != nil {
			return
		}
		if sw.action != "" {
			action = sw.action
		}
		var target []string
		for _, m := range pathNames.FindAllStringSubmatch(pattern, -1) {
			if m[1] != "groupId" {
				if v := r.PathValue(m[1]); v != "" {
					target = append(target, v)
				}
			}
		}
		w.RecordLater(context.WithoutCancel(r.Context()), audit.Entry{Group: r.PathValue("groupId"), Actor: p.AccountID, DeviceID: p.DeviceID, Action: action, Target: strings.Join(target, "/"), Detail: pattern})
	})
}
