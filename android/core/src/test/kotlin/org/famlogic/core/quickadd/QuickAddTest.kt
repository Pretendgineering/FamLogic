package org.famlogic.core.quickadd

import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CreateCalendarEventRequest
import org.famlogic.core.api.models.CreateTaskRequest
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.QuickAddPreview
import org.famlogic.core.api.models.QuickAddQuestion
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class FakeQuickAdd(var next: QuickAddPreview) : QuickAddBackend {
    val log = mutableListOf<String>()
    override suspend fun preview(groupId: String, text: String, zone: String): QuickAddPreview { log += "preview $text $zone"; return next }
    override suspend fun members(groupId: String) = listOf(Member("m1", "Mira", true, false, "adult", false), Member("m2", "Jonas", false, false, "teen", false))
    override suspend fun calendars(groupId: String) = listOf(WritableCalendar("c1", "Family"))
    override suspend fun createTask(groupId: String, body: CreateTaskRequest) { log += "task ${body.title} due=${body.due} for=${body.assignees} repeat=${body.repeat?.rule}" }
    override suspend fun createEvent(groupId: String, body: CreateCalendarEventRequest, people: List<String>) { log += "event ${body.title} ${body.start}-${body.end} ${body.zone} cal=${body.calendarId} invite=$people" }
}

class QuickAddTest {
    private val zone = ZoneId.of("Europe/London")
    private fun preview(dest: QuickAddPreview.Destination, title: String, date: String?, time: String?, people: List<String> = emptyList(), vararg ask: QuickAddQuestion.Field) =
        QuickAddPreview(dest, title, ask.isEmpty(), date, time, null, people, ask.map { QuickAddQuestion(it, "Which?", emptyList()) })

    @Test fun anEventNeedsADayAndATimeAndAnUnclearPersonStaysAQuestion() {
        val d = QuickDraft("event", "Dentist", "", "")
        assertEquals(listOf("a day", "a time"), QuickAddPlan.missing(emptyList(), d))
        val who = listOf(QuickAddQuestion(QuickAddQuestion.Field.person, "Which Sam?", emptyList()))
        assertEquals(listOf("who it is for"), QuickAddPlan.missing(who, QuickDraft("task", "Pay", "", "")))
        assertTrue(QuickAddPlan.missing(who, QuickDraft("task", "Pay", "", "", people = listOf("m2"))).isEmpty())
        assertEquals("2026-12-25T00:30:00", QuickAddPlan.eventEnd("2026-12-24", "23:30"))
        assertEquals("2026-12-24T16:00:00", QuickAddPlan.eventEnd("2026-12-24", "15:00"))
        assertEquals("2026-12-24T23:59:00Z", QuickAddPlan.due("2026-12-24", "", zone))
        assertEquals("2026-06-24T14:00:00Z", QuickAddPlan.due("2026-06-24", "15:00", zone))
    }

    @Test fun aLineIsReadFixedAndSavedAsATaskOrAnEvent() {
        val b = FakeQuickAdd(preview(QuickAddPreview.Destination.event, "Dentist", "2026-12-25", null))
        val m = QuickAddModel({ b }, CoroutineScope(Dispatchers.Unconfined), { zone })
        m.open("g1")
        m.text("Dentist Friday")
        m.read()
        assertEquals("preview Dentist Friday Europe/London", b.log.last())
        assertFalse("an event with no time cannot be saved", m.canSave())
        m.time("15:00")
        m.person("m2", true)
        assertTrue(m.canSave())
        m.save()
        assertEquals("event Dentist 2026-12-25T15:00:00-2026-12-25T16:00:00 Europe/London cal=c1 invite=[m2]", b.log.last())
        assertEquals("Added the event \"Dentist\".", m.state.value.note)
        m.text("Buy milk"); b.next = preview(QuickAddPreview.Destination.task, "Buy milk", "2026-12-24", null)
        m.read(); m.save()
        assertEquals("task Buy milk due=2026-12-24T23:59:00Z for=null repeat=null", b.log.last())
    }
}
