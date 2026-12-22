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
    suspend fun members(groupId: String): List<Member>
    suspend fun sharing(groupId: String, calendarId: String): List<CalendarShareRule>
    suspend fun setSharing(groupId: String, calendarId: String, rules: List<CalendarShareRule>, changeId: String): Calendar
    suspend fun invites(groupId: String, eventId: String): List<CalendarInvite>
    suspend fun setInvites(groupId: String, eventId: String, invites: List<Pair<String, Boolean>>): List<CalendarInvite>
    /** One person's own answer, for the whole event or for one date. */
    suspend fun rsvp(groupId: String, eventId: String, response: CalendarRsvpRequest.Response, guests: Int, occurrence: String?)
    suspend fun create(groupId: String, request: CreateCalendarEventRequest): CalendarEvent
    suspend fun edit(groupId: String, eventId: String, request: EditCalendarEventRequest): CalendarEvent
    /** The dates a whole-series change would send back to the series. */
    suspend fun dropped(groupId: String, eventId: String, request: EditCalendarEventRequest): List<String>
    suspend fun delete(groupId: String, eventId: String)
    suspend fun createCalendar(groupId: String, name: String, color: CreateCalendarRequest.Color, shared: Boolean): Calendar
}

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
    override suspend fun sharing(groupId: String, calendarId: String) = guarded { api.getCalendarSharing(groupId, calendarId).rules }
    override suspend fun setSharing(groupId: String, calendarId: String, rules: List<CalendarShareRule>, changeId: String) =
        guarded { api.setCalendarSharing(groupId, calendarId, CalendarSharing(rules, changeId)) }
    override suspend fun members(groupId: String) = guarded { GroupsApi(baseUrl, client).listMembers(groupId).members }
    override suspend fun invites(groupId: String, eventId: String) = guarded { api.getCalendarEventInvites(groupId, eventId).invites }
    override suspend fun setInvites(groupId: String, eventId: String, invites: List<Pair<String, Boolean>>) = guarded {
        api.setCalendarEventInvites(groupId, eventId, SetCalendarInvitesRequest(invites.map { (m, r) -> SetCalendarInvitesRequestInvitesInner(m, r) })).invites
    }
    override suspend fun rsvp(groupId: String, eventId: String, response: CalendarRsvpRequest.Response, guests: Int, occurrence: String?) =
        guarded { api.answerCalendarEventInvite(groupId, eventId, CalendarRsvpRequest(response, guests, occurrence)) }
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
