package org.famlogic.core.calendar

import java.time.OffsetDateTime
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.CalendarEvent
import org.famlogic.core.api.models.CalendarInvitation
import org.famlogic.core.api.models.CalendarOccurrence
import org.famlogic.core.api.models.CalendarRsvpRequest
import org.famlogic.core.api.models.CreateCalendarEventRequest
import org.famlogic.core.api.models.CreateCalendarRequest
import org.famlogic.core.api.models.EditCalendarEventRequest

/** For tests that never open the calendar. */
object NoCalendar : CalendarBackend {
    override suspend fun calendars(groupId: String): List<Calendar> = emptyList()
    override suspend fun hidden(groupId: String): List<String> = emptyList()
    override suspend fun setHidden(groupId: String, hidden: List<String>): List<String> = hidden
    override suspend fun occurrences(groupId: String, from: OffsetDateTime, to: OffsetDateTime): List<CalendarOccurrence> = emptyList()
    override suspend fun invitations(groupId: String): List<CalendarInvitation> = emptyList()
    override suspend fun answer(groupId: String, eventId: String, response: CalendarRsvpRequest.Response) = error("not used")
    override suspend fun event(groupId: String, eventId: String): CalendarEvent = error("not used")
    override suspend fun create(groupId: String, request: CreateCalendarEventRequest): CalendarEvent = error("not used")
    override suspend fun edit(groupId: String, eventId: String, request: EditCalendarEventRequest): CalendarEvent = error("not used")
    override suspend fun dropped(groupId: String, eventId: String, request: EditCalendarEventRequest): List<String> = error("not used")
    override suspend fun delete(groupId: String, eventId: String) = error("not used")
    override suspend fun createCalendar(groupId: String, name: String, color: CreateCalendarRequest.Color, shared: Boolean): Calendar = error("not used")
}
