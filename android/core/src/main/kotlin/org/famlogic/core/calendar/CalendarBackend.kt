package org.famlogic.core.calendar

import java.io.IOException
import java.time.OffsetDateTime
import okhttp3.Call
import org.famlogic.core.api.apis.CalendarApi
import org.famlogic.core.api.apis.GroupsApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.CalendarAudience
import org.famlogic.core.api.models.CalendarEvent
import org.famlogic.core.api.models.CalendarInvitation
import org.famlogic.core.api.models.CalendarInvite
import org.famlogic.core.api.models.CalendarShareRule
import org.famlogic.core.api.models.CalendarSharing
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SetCalendarInvitesRequest
import org.famlogic.core.api.models.SetCalendarInvitesRequestInvitesInner
import org.famlogic.core.api.models.CalendarLayers
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.api.models.CalendarRsvpRequest
import org.famlogic.core.api.models.CreateCalendarEventRequest
import org.famlogic.core.api.models.CreateCalendarRequest
import org.famlogic.core.api.models.EditCalendarEventRequest
import org.famlogic.core.session.ApiProblem
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.tasks.newChangeId

/** What the calendar screens need from the server. */
interface CalendarBackend {
    suspend fun calendars(groupId: String): List<Calendar>
    /** The calendars this member has hidden. Hiding changes only what they see, never who may see an event. */
    suspend fun hidden(groupId: String): List<String>
    suspend fun setHidden(groupId: String, hidden: List<String>): List<String>
    suspend fun occurrences(groupId: String, from: OffsetDateTime, to: OffsetDateTime): List<CalendarOccurrence>
    suspend fun invitations(groupId: String): List<CalendarInvitation>
    suspend fun answer(groupId: String, eventId: String, response: CalendarRsvpRequest.Response)
    suspend fun event(groupId: String, eventId: String): CalendarEvent
    /** Kinds of day (id and name) a reminder can be limited to; empty for someone who may not read them. */
    suspend fun dayKinds(groupId: String): List<Pair<String, String>> = emptyList()
    /** Days on which this person's reminders for an event were held back for their kind of day. */
    suspend fun heldReminders(groupId: String, eventId: String): List<String> = emptyList()
    suspend fun members(groupId: String): List<Member>
    suspend fun sharing(groupId: String, calendarId: String): List<CalendarShareRule>
    suspend fun setSharing(groupId: String, calendarId: String, rules: List<CalendarShareRule>, changeId: String): Calendar
    suspend fun invites(groupId: String, eventId: String): List<CalendarInvite>
    suspend fun setInvites(groupId: String, eventId: String, invites: List<Pair<String, Boolean>>): List<CalendarInvite>
    /** One person's own answer, for the whole event or for one date. */
    suspend fun rsvp(groupId: String, eventId: String, response: CalendarRsvpRequest.Response, guests: Int, occurrence: String?)
    /** Who is driving an event; a person who may not see them gets an error the screen treats as "no section". */
    suspend fun rides(groupId: String, eventId: String): org.famlogic.core.api.models.CalendarRides = org.famlogic.core.api.models.CalendarRides(emptyList(), emptyList())
    suspend fun changeRide(groupId: String, eventId: String, request: org.famlogic.core.api.models.CalendarRideRequest): Unit = error("no server")
    /** When an answer is wanted by, if the organiser set a deadline. Late answers are still accepted. */
    suspend fun rsvpBy(groupId: String, eventId: String): OffsetDateTime? = null
    suspend fun setRsvpBy(groupId: String, eventId: String, dueAt: OffsetDateTime?): OffsetDateTime? = error("no server")
    /** When to leave for an event: minutes to get there, to get ready and to spare. Nothing is read from the phone's position. */
    suspend fun leaveBy(groupId: String, eventId: String): org.famlogic.core.api.models.CalendarLeaveBy = org.famlogic.core.api.models.CalendarLeaveBy()
    suspend fun setLeaveBy(groupId: String, eventId: String, request: org.famlogic.core.api.models.SetCalendarLeaveByRequest): org.famlogic.core.api.models.CalendarLeaveBy = error("no server")
    suspend fun clearLeaveBy(groupId: String, eventId: String): Unit = error("no server")
    /** My saved trips with a known time, to copy the minutes from. */
    suspend fun savedTrips(groupId: String): List<org.famlogic.core.api.models.SavedJourney> = emptyList()
    /** Checklist templates the family linked to this kind of event (its series, calendar or category). Nothing is attached. */
    suspend fun offers(groupId: String, matches: List<org.famlogic.core.api.models.ChecklistTemplateLink>): List<org.famlogic.core.api.models.ChecklistTemplate> = emptyList()
    /** Makes a fresh, unticked checklist for me from a template. */
    suspend fun acceptOffer(groupId: String, templateId: String, title: String): Unit = error("no server")
    /** Other times proposed for an event, the answers to them, and moving the event to one. */
    suspend fun proposals(groupId: String, eventId: String): List<org.famlogic.core.api.models.CalendarProposal> = emptyList()
    suspend fun propose(groupId: String, eventId: String, request: org.famlogic.core.api.models.CreateCalendarProposalRequest): org.famlogic.core.api.models.CalendarProposal = error("no server")
    suspend fun voteProposal(groupId: String, proposalId: String, vote: org.famlogic.core.api.models.VoteCalendarProposalRequest.Vote): Unit = error("no server")
    suspend fun withdrawProposal(groupId: String, proposalId: String): Unit = error("no server")
    suspend fun applyProposal(groupId: String, proposalId: String, request: org.famlogic.core.api.models.ApplyCalendarProposalRequest): CalendarEvent = error("no server")
    /** Advice about clashes among the events I can see. Advisory only: nothing here blocks or changes anything. */
    suspend fun hints(groupId: String, from: OffsetDateTime, to: OffsetDateTime): List<org.famlogic.core.api.models.CalendarHint> = emptyList()
    /** When routines are due to start in a window, for the Routines overlay on the day view. */
    suspend fun routineSchedule(groupId: String, from: OffsetDateTime, to: OffsetDateTime): List<org.famlogic.core.api.models.RoutineScheduleEntry> = emptyList()
    suspend fun create(groupId: String, request: CreateCalendarEventRequest): CalendarEvent
    suspend fun edit(groupId: String, eventId: String, request: EditCalendarEventRequest): CalendarEvent
    /** The dates a whole-series change would send back to the series. */
    suspend fun dropped(groupId: String, eventId: String, request: EditCalendarEventRequest): List<String>
    suspend fun delete(groupId: String, eventId: String)
    suspend fun createCalendar(groupId: String, name: String, color: CreateCalendarRequest.Color, shared: Boolean): Calendar

    // Connections to other calendar apps and outside calendars.
    suspend fun feeds(groupId: String): List<org.famlogic.core.api.models.CalendarFeed> = emptyList()
    suspend fun makeFeed(groupId: String, name: String, calendarId: String?): NewFeed = error("no server")
    suspend fun stopFeed(groupId: String, feedId: String) { error("no server") }
    suspend fun appPasswords(): List<org.famlogic.core.api.models.AppPassword> = emptyList()
    suspend fun makeAppPassword(name: String): NewAppPassword = error("no server")
    suspend fun stopAppPassword(id: String) { error("no server") }
    suspend fun follow(groupId: String, name: String, url: String, zone: String, changeId: String): Calendar = error("no server")
    suspend fun source(groupId: String, calendarId: String): org.famlogic.core.api.models.CalendarSource = error("no server")
    suspend fun refreshSource(groupId: String, calendarId: String): org.famlogic.core.api.models.CalendarSource = error("no server")
    suspend fun stopFollowing(groupId: String, calendarId: String) { error("no server") }
}

/** A feed address, shown once when it is made. */
data class NewFeed(val name: String, val url: String)

/** What to put into a calendar app: the address, the user name and the app password, shown once. */
data class NewAppPassword(val name: String, val address: String, val username: String, val secret: String)

class ApiCalendarBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : CalendarBackend {
    private val api = CalendarApi(baseUrl, client)

    override suspend fun calendars(groupId: String) = guarded { api.listCalendars(groupId).calendars }
    override suspend fun hidden(groupId: String) = guarded { api.getCalendarLayers(groupId).hidden }
    override suspend fun setHidden(groupId: String, hidden: List<String>) = guarded { api.setCalendarLayers(groupId, CalendarLayers(hidden)).hidden }
    override suspend fun occurrences(groupId: String, from: OffsetDateTime, to: OffsetDateTime) = guarded { api.listCalendarOccurrences(groupId, from, to).occurrences }
    override suspend fun invitations(groupId: String) = guarded { api.listCalendarInvitations(groupId).invitations }
    override suspend fun answer(groupId: String, eventId: String, response: CalendarRsvpRequest.Response) =
        guarded { api.answerCalendarEventInvite(groupId, eventId, CalendarRsvpRequest(response)) }
    override suspend fun event(groupId: String, eventId: String) = guarded { api.getCalendarEvent(groupId, eventId) }
    override suspend fun dayKinds(groupId: String) = runCatching { org.famlogic.core.api.apis.DayprofilesApi(baseUrl, client).listDayProfiles(groupId).profiles.map { it.id to it.name } }.getOrDefault(emptyList())
    override suspend fun heldReminders(groupId: String, eventId: String) = runCatching { api.listHeldEventReminders(groupId, eventId).days }.getOrDefault(emptyList())
    override suspend fun sharing(groupId: String, calendarId: String) = guarded { api.getCalendarSharing(groupId, calendarId).rules }
    override suspend fun setSharing(groupId: String, calendarId: String, rules: List<CalendarShareRule>, changeId: String) =
        guarded { api.setCalendarSharing(groupId, calendarId, CalendarSharing(rules, changeId)) }
    override suspend fun members(groupId: String) = guarded { GroupsApi(baseUrl, client).listMembers(groupId).members }
    private val identity = org.famlogic.core.api.apis.IdentityApi(baseUrl, client)
    private fun absolute(path: String) = baseUrl.trimEnd('/') + "/" + path.trimStart('/')
    override suspend fun feeds(groupId: String) = guarded { api.listCalendarFeeds(groupId).feeds }
    override suspend fun makeFeed(groupId: String, name: String, calendarId: String?) = guarded {
        val r = api.createCalendarFeed(groupId, org.famlogic.core.api.models.CreateCalendarFeedRequest(name, calendarId))
        NewFeed(r.feed.name, absolute(r.path))
    }
    override suspend fun stopFeed(groupId: String, feedId: String) {
        guarded { api.revokeCalendarFeed(groupId, feedId) }
    }
    override suspend fun appPasswords() = guarded { identity.listAppPasswords().appPasswords }
    override suspend fun makeAppPassword(name: String) = guarded {
        val r = identity.createAppPassword(org.famlogic.core.api.models.CreateAppPasswordRequest(name))
        NewAppPassword(r.appPassword.name, absolute(r.davPath), r.username, r.secret)
    }
    override suspend fun stopAppPassword(id: String) {
        guarded { identity.revokeAppPassword(id) }
    }
    override suspend fun follow(groupId: String, name: String, url: String, zone: String, changeId: String) = guarded {
        api.followOutsideCalendar(groupId, org.famlogic.core.api.models.FollowCalendarRequest(name, url, changeId, zone.ifBlank { null })).calendar
    }
    override suspend fun source(groupId: String, calendarId: String) = guarded { api.getCalendarSource(groupId, calendarId) }
    override suspend fun refreshSource(groupId: String, calendarId: String) = guarded { api.refreshCalendarSource(groupId, calendarId) }
    override suspend fun stopFollowing(groupId: String, calendarId: String) {
        guarded { api.deleteCalendar(groupId, calendarId) }
    }
    override suspend fun invites(groupId: String, eventId: String) = guarded { api.getCalendarEventInvites(groupId, eventId).invites }
    override suspend fun setInvites(groupId: String, eventId: String, invites: List<Pair<String, Boolean>>) = guarded {
        api.setCalendarEventInvites(groupId, eventId, SetCalendarInvitesRequest(invites.map { (m, r) -> SetCalendarInvitesRequestInvitesInner(m, r) })).invites
    }
    override suspend fun rsvpBy(groupId: String, eventId: String) = guarded { api.getCalendarEventRsvpBy(groupId, eventId).dueAt }
    override suspend fun setRsvpBy(groupId: String, eventId: String, dueAt: OffsetDateTime?) = guarded { api.setCalendarEventRsvpBy(groupId, eventId, org.famlogic.core.api.models.CalendarRsvpBy(dueAt)).dueAt }
    override suspend fun rsvp(groupId: String, eventId: String, response: CalendarRsvpRequest.Response, guests: Int, occurrence: String?) =
        guarded { api.answerCalendarEventInvite(groupId, eventId, CalendarRsvpRequest(response, guests, occurrence)) }
    override suspend fun rides(groupId: String, eventId: String) = guarded { api.listCalendarEventRides(groupId, eventId) }
    override suspend fun changeRide(groupId: String, eventId: String, request: org.famlogic.core.api.models.CalendarRideRequest) { guarded { api.changeCalendarEventRide(groupId, eventId, request) } }
    override suspend fun leaveBy(groupId: String, eventId: String) = guarded { api.getCalendarEventLeaveBy(groupId, eventId) }
    override suspend fun setLeaveBy(groupId: String, eventId: String, request: org.famlogic.core.api.models.SetCalendarLeaveByRequest) = guarded { api.setCalendarEventLeaveBy(groupId, eventId, request) }
    override suspend fun clearLeaveBy(groupId: String, eventId: String) { guarded { api.clearCalendarEventLeaveBy(groupId, eventId) } }
    override suspend fun savedTrips(groupId: String) = guarded { org.famlogic.core.api.apis.MapApi(baseUrl, client).listSavedJourneys(groupId).journeys }
    override suspend fun offers(groupId: String, matches: List<org.famlogic.core.api.models.ChecklistTemplateLink>) = guarded { org.famlogic.core.api.apis.TasksApi(baseUrl, client).offerChecklistTemplates(groupId, org.famlogic.core.api.models.ChecklistTemplateOffersRequest(matches)).templates }
    override suspend fun acceptOffer(groupId: String, templateId: String, title: String) { guarded { org.famlogic.core.api.apis.TasksApi(baseUrl, client).acceptChecklistTemplate(groupId, templateId, org.famlogic.core.api.models.AcceptChecklistTemplateRequest(changeId = org.famlogic.core.tasks.newChangeId(), title = title)) } }
    override suspend fun proposals(groupId: String, eventId: String) = guarded { api.listCalendarEventProposals(groupId, eventId).proposals }
    override suspend fun propose(groupId: String, eventId: String, request: org.famlogic.core.api.models.CreateCalendarProposalRequest) = guarded { api.proposeCalendarEventTime(groupId, eventId, request) }
    override suspend fun voteProposal(groupId: String, proposalId: String, vote: org.famlogic.core.api.models.VoteCalendarProposalRequest.Vote) { guarded { api.voteCalendarProposal(groupId, proposalId, org.famlogic.core.api.models.VoteCalendarProposalRequest(vote)) } }
    override suspend fun withdrawProposal(groupId: String, proposalId: String) { guarded { api.withdrawCalendarProposal(groupId, proposalId) } }
    override suspend fun applyProposal(groupId: String, proposalId: String, request: org.famlogic.core.api.models.ApplyCalendarProposalRequest) = guarded { api.applyCalendarProposal(groupId, proposalId, request) }
    override suspend fun hints(groupId: String, from: OffsetDateTime, to: OffsetDateTime) = guarded { api.listCalendarHints(groupId, from, to).hints }
    override suspend fun routineSchedule(groupId: String, from: OffsetDateTime, to: OffsetDateTime) = guarded { org.famlogic.core.api.apis.RoutinesApi(baseUrl, client).listRoutineSchedule(groupId, from, to).propertyEntries }
    override suspend fun create(groupId: String, request: CreateCalendarEventRequest) = guarded { api.createCalendarEvent(groupId, request) }
    override suspend fun edit(groupId: String, eventId: String, request: EditCalendarEventRequest) = guarded { api.editCalendarEvent(groupId, eventId, request).event }
    override suspend fun dropped(groupId: String, eventId: String, request: EditCalendarEventRequest) = guarded { api.previewCalendarEventEdit(groupId, eventId, request).dropped }
    override suspend fun delete(groupId: String, eventId: String) = guarded { api.deleteCalendarEvent(groupId, eventId) }
    override suspend fun createCalendar(groupId: String, name: String, color: CreateCalendarRequest.Color, shared: Boolean) = guarded {
        api.createCalendar(
            groupId,
            CreateCalendarRequest(name = name.trim(), changeId = newChangeId(), color = color, audience = if (shared) CalendarAudience(CalendarAudience.Kind.everyone) else null),
        )
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true)
        else ShellProblem(ApiProblem.message(e), conflict = e.statusCode == 409)
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}
