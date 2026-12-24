package org.famlogic.feature.calendar

import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.filter
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithContentDescription
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import java.time.DayOfWeek
import java.time.LocalDate
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CalendarInvitation
import org.famlogic.core.api.models.CalendarRsvpRequest
import org.famlogic.core.api.models.EditCalendarEventRequest
import org.famlogic.core.calendar.CalDates
import org.famlogic.core.calendar.CalView
import org.famlogic.core.calendar.CalendarModel
import org.famlogic.core.calendar.CalendarState
import org.famlogic.core.calendar.ChangeScope
import org.famlogic.core.calendar.EventEditorModel
import org.famlogic.core.calendar.EventTarget
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.SchemePref
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeCalendar
import org.famlogic.feature.shell.calEvent
import org.famlogic.feature.shell.cedarCalendars
import org.famlogic.feature.shell.cedarOccurrences
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class CalendarTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")
    private val utc = ZoneId.of("UTC")
    private val today = LocalDate.of(2026, 12, 22)
    private val now = { today.atTime(14, 0) }

    private fun model(backend: FakeCalendar, view: CalView = CalView.Month) =
        CalendarModel({ backend }, CoroutineScope(Dispatchers.Unconfined), utc, DayOfWeek.MONDAY, { today }, view).also { it.open("g1") }

    private fun show(m: CalendarModel, prefs: UiPrefs = UiPrefs(), dark: Boolean = false) = rule.setContent {
        FamTheme(prefs, systemDark = dark) {
            val s by m.state.collectAsState()
            CalendarScreen(s, m, "Cedar family") { today }
        }
    }

    private fun shot(name: String) {
        out.mkdirs()
        rule.onRoot().captureRoboImage(File(out, "$name.png").path)
    }

    /** The calendars and their settings sit behind one button, so the month grid starts near the top. */
    private fun openSettings() { rule.onNodeWithContentDescription("Calendar settings").performClick(); rule.waitForIdle() }

    private fun shown(text: String, n: Int) = rule.onAllNodesWithText(text, useUnmergedTree = true).assertCountEquals(n)

    private fun editor(backend: FakeCalendar, target: EventTarget) =
        EventEditorModel({ backend }, CoroutineScope(Dispatchers.Unconfined), "g1", cedarCalendars, target.occurrence, target.day, utc, now)

    // Behaviour

    @Test fun `an event asked for by id shows its day and opens once loaded`() {
        val b = FakeCalendar()
        val first = b.occurrences.first()
        val m = model(b)
        m.reveal(first.eventId, java.time.LocalDate.parse(first.start.toString().take(10)))
        assertEquals(first.eventId, m.state.value.editing?.occurrence?.eventId)
        val other = model(FakeCalendar())
        other.reveal("missing", null)
        assertEquals(null, other.state.value.editing)
    }

    @Test fun `a day in the month shows how many events it has and opens that day`() {
        val b = FakeCalendar()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Wednesday 23 December, 2 events").performClick()
        rule.waitForIdle()
        assertEquals(CalView.Day, m.state.value.view)
        assertEquals(LocalDate.of(2026, 12, 23), m.state.value.anchor)
        shown("Dentist", 1)
        shown("Ada's recital", 1)
    }

    private fun hint(kind: org.famlogic.core.api.models.CalendarHint.Kind, member: String? = "m-2", other: String? = null, leg: org.famlogic.core.api.models.CalendarHint.Leg? = null) =
        org.famlogic.core.api.models.CalendarHint(kind, "e1", "2026-12-23T16:00:00", "Ada's recital", java.time.OffsetDateTime.parse("2026-12-23T16:00:00Z"), leg = leg, member = member, other = other)

    @Test fun `heads-ups read as one plain sentence each`() {
        val name = { id: String -> if (id == "m-2") "Jonas" else "Someone" }
        fun say(h: org.famlogic.core.api.models.CalendarHint, me: String = "m-g1") = org.famlogic.core.calendar.CalendarHintWords.text(h, name, me)
        assertEquals("Ada's recital: nobody is driving the drop-off yet", say(hint(org.famlogic.core.api.models.CalendarHint.Kind.ride_open, null, leg = org.famlogic.core.api.models.CalendarHint.Leg.dropoff)))
        assertEquals("Ada's recital: Jonas has been asked to drive the pickup and has not answered", say(hint(org.famlogic.core.api.models.CalendarHint.Kind.ride_asked, leg = org.famlogic.core.api.models.CalendarHint.Leg.pickup)))
        assertEquals("Ada's recital: you have been asked to drive the pickup and have not answered", say(hint(org.famlogic.core.api.models.CalendarHint.Kind.ride_asked, "m-g1", leg = org.famlogic.core.api.models.CalendarHint.Leg.pickup)))
        assertEquals("Ada's recital: Jonas is driving the drop-off close to a drive for Soccer", say(hint(org.famlogic.core.api.models.CalendarHint.Kind.driver_clash, other = "Soccer", leg = org.famlogic.core.api.models.CalendarHint.Leg.dropoff)))
        assertEquals("Ada's recital: You are driving the drop-off while you are at Soccer", say(hint(org.famlogic.core.api.models.CalendarHint.Kind.driver_busy, "m-g1", "Soccer", org.famlogic.core.api.models.CalendarHint.Leg.dropoff)))
        assertEquals("Ada's recital: Morning routine is due while Jonas is there", say(hint(org.famlogic.core.api.models.CalendarHint.Kind.routine_clash, other = "Morning routine")))
    }

    @Test fun `heads-ups and routines show on the day view and the switches are remembered`() {
        val b = FakeCalendar().apply {
            hintList = listOf(hint(org.famlogic.core.api.models.CalendarHint.Kind.ride_open, null, leg = org.famlogic.core.api.models.CalendarHint.Leg.dropoff))
            routineList = listOf(org.famlogic.core.api.models.RoutineScheduleEntry("r1", "Morning routine", "", listOf("m-2"), "UTC", "2026-12-23T07:00:00", java.time.OffsetDateTime.parse("2026-12-23T07:00:00Z"), java.time.OffsetDateTime.parse("2026-12-23T07:30:00Z")))
        }
        val saved = mutableListOf<Pair<Boolean, Boolean>>()
        val m = CalendarModel({ b }, CoroutineScope(Dispatchers.Unconfined), utc, DayOfWeek.MONDAY, { today }, CalView.Month, onSwitches = { h, r -> saved += h to r }).also { it.open("g1", "m-g1") }
        show(m)
        rule.waitForIdle()
        assertEquals(emptyList<String>(), b.advice)
        rule.onNodeWithText("Hide heads-ups").assertDoesNotExist()
        m.openDay(LocalDate.of(2026, 12, 23))
        rule.waitForIdle()
        assertEquals(listOf("hints"), b.advice)
        rule.onNodeWithText("Heads-up").assertExists()
        rule.onNodeWithText("! Ada's recital: nobody is driving the drop-off yet").assertExists()
        rule.onNodeWithText("Routines").assertDoesNotExist()
        openSettings()
        rule.onNodeWithText("Show routines").performClick()
        rule.waitForIdle()
        rule.onNodeWithText(org.famlogic.core.calendar.CalDates.time(java.time.OffsetDateTime.parse("2026-12-23T07:00:00Z"), utc) + "  Morning routine (Jonas)").assertExists()
        assertEquals(listOf(true to true), saved)
        rule.onNodeWithText("Hide heads-ups").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Heads-up").assertDoesNotExist()
        assertEquals(listOf(true to true, false to true), saved)
    }

    @Test fun `hiding a calendar hides its events and is remembered on the server`() {
        val b = FakeCalendar()
        val m = model(b, CalView.Agenda)
        show(m)
        rule.waitForIdle()
        shown("Ada's recital", 1)
        openSettings()
        rule.onNodeWithContentDescription("Show Mira's own").performClick()
        rule.waitForIdle()
        assertEquals(listOf("cal-2"), b.hiddenNow)
        shown("Ada's recital", 0)
        shown("Dentist", 1)
    }

    @Test fun `a refused layer change is put back and says why`() {
        val b = FakeCalendar()
        val m = model(b, CalView.Agenda)
        show(m)
        rule.waitForIdle()
        b.failWith = ShellProblem("You cannot change that.")
        openSettings()
        rule.onNodeWithContentDescription("Show Mira's own").performClick()
        rule.waitForIdle()
        assertEquals(emptyList<String>(), m.state.value.hidden)
        rule.onNodeWithText("You cannot change that.").assertExists()
    }

    @Test fun `a birthday from profiles is listed but cannot be opened`() {
        val birthday = cedarOccurrences[0].copy(eventId = "", title = "Mira's birthday", derived = true)
        val m = model(FakeCalendar(occurrences = listOf(birthday)), CalView.Agenda)
        show(m)
        rule.waitForIdle()
        shown("Mira's birthday", 1)
        rule.onNodeWithText("Mira's birthday").performClick()
        rule.waitForIdle()
        assertNull(m.state.value.editing)
    }

    @Test fun `birthdays have their own switch that hides them and is remembered`() {
        val birthday = cedarOccurrences[0].copy(eventId = "", calendarId = "layer:birthdays", title = "Mira's birthday", derived = true)
        val b = FakeCalendar(occurrences = listOf(birthday))
        val m = model(b, CalView.Agenda)
        show(m)
        rule.waitForIdle()
        shown("Mira's birthday", 1)
        openSettings()
        rule.onNodeWithContentDescription("Show Birthdays").performClick()
        rule.waitForIdle()
        assertEquals(listOf("layer:birthdays"), m.state.value.hidden)
        rule.onNodeWithText("Mira's birthday").assertDoesNotExist()
        rule.onNodeWithContentDescription("Show Birthdays").assertExists()
    }

    @Test fun `the agenda lists only days that have events`() {
        val m = model(FakeCalendar(), CalView.Agenda)
        show(m)
        rule.waitForIdle()
        shown("Nothing planned.", 0)
        shown("Soccer practice", 1)
        shown("Lake weekend", 2) // 26 and 27 December
    }

    @Test fun `moving and Today ask the server for the new window`() {
        val b = FakeCalendar()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        val before = b.windows.size
        rule.onNodeWithContentDescription("Next").performClick()
        rule.waitForIdle()
        assertEquals(LocalDate.of(2027, 1, 22), m.state.value.anchor)
        assertTrue(b.windows.size > before)
        rule.onAllNodesWithText("Today").filter(hasClickAction()).onFirst().performClick()
        rule.waitForIdle()
        assertEquals(today, m.state.value.anchor)
    }

    @Test fun `an invitation can be answered`() {
        val b = FakeCalendar(invitations = listOf(CalendarInvitation("e1", "Dentist", "2026-12-23T09:00:00", "UTC", false, true, CalendarInvitation.Response.awaiting)))
        val m = model(b)
        show(m)
        rule.waitForIdle()
        shown("Invitations", 1)
        rule.onAllNodesWithText("Maybe").filter(hasClickAction()).onFirst().performClick()
        rule.waitForIdle()
        assertEquals(listOf("e1" to CalendarRsvpRequest.Response.maybe), b.answers)
        shown("Invitations", 0)
    }

    @Test fun `a new calendar needs a name and is created`() {
        val b = FakeCalendar()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        openSettings()
        rule.onAllNodesWithText("New calendar").filter(hasClickAction()).onFirst().performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Calendar name").performTextInput("Cedar trips")
        rule.onAllNodesWithText("Create calendar").filter(hasClickAction()).onFirst().performClick()
        rule.waitForIdle()
        assertEquals(listOf("Cedar trips"), b.newCalendars)
        assertFalse(m.state.value.addingCalendar)
    }

    @Test fun `a new calendar is offered only when the Calendar rule allows creating one`() {
        val m = model(FakeCalendar())
        rule.setContent { androidx.compose.runtime.CompositionLocalProvider(org.famlogic.feature.shell.LocalMay provides { area, action -> !(area == "calendar" && action != "view") }) { FamTheme(UiPrefs()) { val s by m.state.collectAsState(); CalendarScreen(s, m, "Cedar family") { today } } } }
        rule.waitForIdle()
        shown("New calendar", 0)
    }

    @Test fun `adding an event sends wall-clock times in the viewer's zone`() {
        val b = FakeCalendar()
        val e = editor(b, EventTarget(null, LocalDate.of(2026, 12, 24)))
        e.title("  Carol singing ")
        e.calendar("cal-1")
        e.remind(15, true)
        e.save()
        val r = b.created.single()
        assertEquals("Carol singing", r.title)
        assertEquals("2026-12-24T15:00:00", r.start)
        assertEquals("2026-12-24T16:00:00", r.end)
        assertEquals("UTC", r.zone)
        assertEquals(listOf(15), r.reminders)
        assertNull(r.rule)
        assertTrue(e.state.value.done)
    }

    @Test fun `a category is kept short, sent when given and shown again on opening`() {
        val b = FakeCalendar()
        val e = editor(b, EventTarget(null, LocalDate.of(2026, 12, 24)))
        e.title("Ski weekend")
        e.calendar("cal-1")
        e.category("x".repeat(60))
        assertEquals(40, e.state.value.category.length)
        e.category("  Trip ")
        e.save()
        assertEquals("Trip", b.created.single().category)
        val none = FakeCalendar()
        val f = editor(none, EventTarget(null, LocalDate.of(2026, 12, 24)))
        f.title("Dentist"); f.calendar("cal-1"); f.save()
        assertNull(none.created.single().category)
        val open = FakeCalendar(event = calEvent(id = "e3", title = "Soccer practice", start = "2026-12-08T17:30:00", end = "2026-12-08T18:30:00").copy(category = "Sport"))
        val g = editor(open, EventTarget(cedarOccurrences[2], LocalDate.of(2026, 12, 22)))
        assertEquals("Sport", g.state.value.category)
        g.category("")
        g.save()
        assertEquals("", open.edits.single().category)
    }

    @Test fun `checklists linked to a new event are offered once and added only on a yes`() {
        val at = java.time.OffsetDateTime.parse("2026-12-20T08:00:00Z")
        fun tpl(id: String, name: String) = org.famlogic.core.api.models.ChecklistTemplate(id, name, listOf("Towel", "Goggles"), emptyList(), "m-1", at, at)
        val b = FakeCalendar(event = calEvent(id = "e9", title = "Swim lesson").copy(category = "Swimming")).apply { offerList = listOf(tpl("t1", "Swim kit"), tpl("t2", "Pool rules")) }
        val e = editor(b, EventTarget(null, LocalDate.of(2026, 12, 24)))
        e.title("Swim lesson"); e.calendar("cal-1"); e.category("Swimming")
        e.save()
        assertFalse(e.state.value.done)
        val o = e.state.value.offers!!
        assertEquals("Swim lesson", o.title)
        assertTrue(b.offerLog.single().startsWith("ask event_series:") && b.offerLog.single().endsWith("event_category:Swimming"))
        e.addOffer(o.templates[0])
        assertEquals("accept t1 Swim kit: Swim lesson", b.offerLog.last())
        e.skipOffer(o.templates[1])
        assertTrue(e.state.value.offers!!.open.isEmpty())
        assertEquals(2, b.offerLog.size)
        e.finishOffers()
        assertTrue(e.state.value.done)
        assertEquals("2 things", org.famlogic.core.calendar.OfferWords.things(2))
        val none = FakeCalendar()
        val f = editor(none, EventTarget(null, LocalDate.of(2026, 12, 24)))
        f.title("Dentist"); f.calendar("cal-1"); f.save()
        assertTrue(f.state.value.done)
    }

    @Test fun `an all-day event ends the day after its last day`() {
        val b = FakeCalendar()
        val e = editor(b, EventTarget(null, LocalDate.of(2026, 12, 24)))
        e.title("Lake weekend")
        e.calendar("cal-1")
        e.allDay(true)
        assertEquals("2026-12-24", e.state.value.start)
        e.end("2026-12-26")
        e.save()
        val r = b.created.single()
        assertEquals("2026-12-24", r.start)
        assertEquals("2026-12-27", r.end)
    }

    @Test fun `the editor asks for what is missing in plain words`() {
        val b = FakeCalendar()
        val e = editor(b, EventTarget(null, LocalDate.of(2026, 12, 24)))
        e.save()
        assertEquals("Give it a title.", e.state.value.error)
        e.title("Picnic")
        e.save()
        assertEquals("Choose a calendar for it.", e.state.value.error)
        e.calendar("cal-1")
        e.start("tomorrow")
        e.save()
        assertEquals("Write the start like 2026-12-24 18:00.", e.state.value.error)
        assertTrue(b.created.isEmpty())
    }

    @Test fun `changing one date of a repeating event sends only that date`() {
        val b = FakeCalendar(event = calEvent(id = "e3", title = "Soccer practice", start = "2026-12-08T17:30:00", end = "2026-12-08T18:30:00", rule = "FREQ=WEEKLY"))
        val e = editor(b, EventTarget(cedarOccurrences[2], LocalDate.of(2026, 12, 22)))
        assertEquals(ChangeScope.Occurrence, e.state.value.scope)
        assertEquals("2026-12-22 17:30", e.state.value.start)
        assertEquals("2026-12-22 18:30", e.state.value.end)
        e.title("Soccer practice (indoors)")
        e.save()
        val r = b.edits.single()
        assertEquals(EditCalendarEventRequest.Scope.occurrence, r.scope)
        assertEquals("2026-12-22T17:30:00", r.occurrenceKey)
        assertNull(r.rule)
        assertNull(r.reminders)
        assertEquals(3, r.baseRevision)
    }

    @Test fun `changing all dates warns about dates changed one by one first`() {
        val b = FakeCalendar(event = calEvent(id = "e3", start = "2026-12-08T17:30:00", end = "2026-12-08T18:30:00", rule = "FREQ=WEEKLY"))
        b.droppedDates = listOf("2026-12-15T17:30:00", "2026-12-29T17:30:00")
        val e = editor(b, EventTarget(cedarOccurrences[2], LocalDate.of(2026, 12, 22)))
        e.scope(ChangeScope.Series)
        assertEquals("2026-12-08 17:30", e.state.value.start)
        e.save()
        assertTrue(e.state.value.warn.startsWith("2 dates you changed or cancelled one by one will go back to the series."))
        assertTrue(b.edits.isEmpty())
        e.save(confirmedDrop = true)
        assertEquals(EditCalendarEventRequest.Scope.series, b.edits.single().scope)
        assertNull(b.edits.single().occurrenceKey)
    }

    @Test fun `cancelling a date and deleting are separate and delete asks twice`() {
        lateinit var second: FakeCalendar
        val b = FakeCalendar(event = calEvent(id = "e3", rule = "FREQ=WEEKLY"))
        val e = editor(b, EventTarget(cedarOccurrences[2], LocalDate.of(2026, 12, 22)))
        e.cancelDate()
        assertEquals(true, b.edits.single().cancel)
        val e2 = editor(FakeCalendar().also { b2 -> b2.deleted.addAll(emptyList()) }.also { second = it }, EventTarget(cedarOccurrences[0], LocalDate.of(2026, 12, 23)))
        e2.delete()
        assertTrue(second.deleted.isEmpty())
        assertTrue(e2.state.value.confirmDelete)
        e2.delete()
        assertEquals(listOf("e1"), second.deleted)
    }

    @Test fun `a refused save says why and stays open`() {
        val b = FakeCalendar()
        val e = editor(b, EventTarget(cedarOccurrences[0], LocalDate.of(2026, 12, 23)))
        b.failWith = ShellProblem("You do not have permission to change this event.")
        e.title("Dentist, moved")
        e.save()
        assertEquals("You do not have permission to change this event.", e.state.value.error)
        assertFalse(e.state.value.done)
        assertFalse(e.state.value.busy)
    }

    @Test fun `a reminder or repeat set elsewhere is kept as it is`() {
        val b = FakeCalendar(event = calEvent(rule = "FREQ=MONTHLY;BYDAY=2SA", reminders = listOf(7, 60)))
        val e = editor(b, EventTarget(cedarOccurrences[0], LocalDate.of(2026, 12, 23)))
        e.scope(ChangeScope.Series)
        e.save(confirmedDrop = true)
        val r = b.edits.single()
        assertEquals("FREQ=MONTHLY;BYDAY=2SA", r.rule)
        assertEquals(listOf(7, 60), r.reminders)
    }

    @Test fun `reminders can be limited to kinds of day and a person sees the days held for them`() {
        val b = FakeCalendar(event = calEvent(rule = "FREQ=WEEKLY", reminders = listOf(15)).copy(onlyKinds = listOf("k-school")))
        b.kinds = listOf("k-school" to "School day", "k-sick" to "Sick day")
        b.held = listOf("2026-12-24")
        val e = editor(b, EventTarget(cedarOccurrences[0], LocalDate.of(2026, 12, 23)))
        e.scope(ChangeScope.Series)
        assertEquals(setOf("k-school"), e.state.value.onlyKinds)
        assertEquals(listOf("School day", "Sick day"), e.state.value.dayKinds.map { it.second })
        assertEquals(listOf("2026-12-24"), e.state.value.held)
        e.exceptKind("k-sick", true)
        e.onlyKind("k-school", false)
        e.save(confirmedDrop = true)
        val r = b.edits.single()
        assertEquals(emptyList<String>(), r.onlyKinds)
        assertEquals(listOf("k-sick"), r.exceptKinds)
    }

    @Test fun `no kinds are offered or sent when kinds of day cannot be read`() {
        val b = FakeCalendar()
        val e = editor(b, EventTarget(null, LocalDate.of(2026, 12, 24)))
        e.title("Picnic")
        e.calendar("cal-1")
        e.remind(15, true)
        e.save()
        val r = b.created.single()
        assertEquals(emptyList<Pair<String, String>>(), e.state.value.dayKinds)
        assertNull(r.onlyKinds)
        assertNull(r.exceptKinds)
    }

    @Test fun `targets are big enough in both modes`() {
        for ((mode, min) in listOf(UiMode.Standard to 48.dp)) {
            show(model(FakeCalendar(), CalView.Agenda), UiPrefs(mode = mode))
            rule.waitForIdle()
            rule.onNodeWithContentDescription("Dentist, 9:00", substring = true).assertHeightIsAtLeast(min)
        }
    }

    @Test fun `a saved event shows its polls and a new one does not`() {
        val polls = org.famlogic.core.polls.PollsModel({ org.famlogic.feature.polls.FakePolls() }, CoroutineScope(Dispatchers.Unconfined))
        val saved = editor(FakeCalendar(event = calEvent(id = "e3", title = "Soccer practice", start = "2026-12-08T17:30:00", end = "2026-12-08T18:30:00")), EventTarget(cedarOccurrences[2], LocalDate.of(2026, 12, 22)))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { EventEditor(saved, polls = polls) {} } }
        rule.waitForIdle()
        assertEquals("e3", saved.eventId)
        rule.onNodeWithText("What for dinner?").assertExists()
    }

    @Test fun `a new event has no polls yet`() {
        val polls = org.famlogic.core.polls.PollsModel({ org.famlogic.feature.polls.FakePolls() }, CoroutineScope(Dispatchers.Unconfined))
        val fresh = editor(FakeCalendar(), EventTarget(null, LocalDate.of(2026, 12, 24)))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { EventEditor(fresh, polls = polls) {} } }
        rule.waitForIdle()
        assertEquals(null, fresh.eventId)
        rule.onNodeWithText("What for dinner?").assertDoesNotExist()
    }

    @Test fun `targets are big enough in Easy Viewing`() {
        show(model(FakeCalendar(), CalView.Agenda), UiPrefs(mode = UiMode.Easy))
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Dentist, 9:00", substring = true).assertHeightIsAtLeast(56.dp)
    }

    @Test fun `the date chooser edits the same text as typing`() {
        val e = editor(FakeCalendar(), EventTarget(null, LocalDate.of(2026, 12, 24)))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { EventEditor(e) {} } }
        rule.waitForIdle()
        assertEquals("2026-12-24 15:00", e.state.value.start)
        rule.onNodeWithContentDescription("Choose a date for Starts").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Friday 25 December", useUnmergedTree = true).performClick()
        rule.waitForIdle()
        assertEquals("2026-12-25 15:00", e.state.value.start)
        rule.onNodeWithContentDescription("Later hour").performClick()
        rule.onNodeWithContentDescription("Later minute").performClick()
        rule.waitForIdle()
        assertEquals("2026-12-25 16:05", e.state.value.start)
        rule.onNodeWithContentDescription("Later month").performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Monday 4 January").performClick()
        rule.waitForIdle()
        assertEquals("2027-01-04 16:05", e.state.value.start)
    }

    // Screenshots

    private fun still(name: String, view: CalView, qualifiers: String? = null, prefs: UiPrefs = UiPrefs(), dark: Boolean = false, tweak: CalendarState.() -> CalendarState = { this }) {
        if (qualifiers != null) RuntimeEnvironment.setQualifiers(qualifiers)
        val b = FakeCalendar()
        val m = model(b, view)
        rule.setContent {
            FamTheme(prefs, systemDark = dark) {
                val s by m.state.collectAsState()
                CalendarScreen(s.tweak(), m, "Cedar family") { today }
            }
        }
        rule.waitForIdle()
        shot(name)
    }

    private val invite = CalendarInvitation("e1", "Dentist", "2026-12-23T09:00:00", "UTC", false, true, CalendarInvitation.Response.awaiting)

    @Test fun shotMonth() = still("calendar-month-phone", CalView.Month) { copy(invitations = listOf(invite)) }
    @Test fun shotMonthEasy() = still("calendar-month-easy-phone", CalView.Month, prefs = UiPrefs(mode = UiMode.Easy))
    @Test fun shotMonthDark() = still("calendar-month-dark-phone", CalView.Month, prefs = UiPrefs(scheme = SchemePref.Dark), dark = true)
    @Test fun shotMonthTablet() = still("calendar-month-tablet", CalView.Month, "w900dp-h1400dp-xhdpi")
    @Test fun shotWeek() = still("calendar-week-phone", CalView.Week)
    @Test fun shotDay() = still("calendar-day-phone", CalView.Day) { copy(anchor = LocalDate.of(2026, 12, 23)) }
    @Test fun shotAgenda() = still("calendar-agenda-phone", CalView.Agenda)
    @Test fun shotNewCalendar() = still("calendar-new-calendar-phone", CalView.Agenda) { copy(addingCalendar = true) }
    @Test fun shotEmpty() = still("calendar-empty-phone", CalView.Month) { copy(calendars = emptyList(), loading = false) }
    @Test fun shotError() = still("calendar-error-phone", CalView.Month) { copy(error = "Cannot reach the server. Check the connection and try again.") }

    private fun editorShot(name: String, target: EventTarget, backend: FakeCalendar = FakeCalendar(), prefs: UiPrefs = UiPrefs(), tweak: (EventEditorModel) -> Unit = {}) {
        val e = editor(backend, target)
        tweak(e)
        rule.setContent { FamTheme(prefs, systemDark = false) { EventEditor(e) {} } }
        rule.waitForIdle()
        shot(name)
    }

    @Test fun shotEditorNew() = editorShot("event-editor-new-phone", EventTarget(null, LocalDate.of(2026, 12, 24)))
    @Test fun shotEditorRepeating() = editorShot(
        "event-editor-repeating-phone", EventTarget(cedarOccurrences[2], LocalDate.of(2026, 12, 22)),
        FakeCalendar(event = calEvent(id = "e3", title = "Soccer practice", start = "2026-12-08T17:30:00", end = "2026-12-08T18:30:00", rule = "FREQ=WEEKLY", reminders = listOf(15))),
    )
    @Test fun shotEditorWarning() = editorShot(
        "event-editor-warning-phone", EventTarget(cedarOccurrences[2], LocalDate.of(2026, 12, 22)),
        FakeCalendar(event = calEvent(id = "e3", title = "Soccer practice", start = "2026-12-08T17:30:00", end = "2026-12-08T18:30:00", rule = "FREQ=WEEKLY")).also { it.droppedDates = listOf("a", "b") },
    ) { it.scope(ChangeScope.Series); it.save() }
    @Test fun shotDatePicker() {
        val e = editor(FakeCalendar(), EventTarget(null, LocalDate.of(2026, 12, 24)))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { EventEditor(e) {} } }
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Choose a date for Starts").performClick()
        rule.waitForIdle()
        shot("date-picker-phone")
    }
    @Test fun shotEditorEasy() = editorShot("event-editor-easy-phone", EventTarget(null, LocalDate.of(2026, 12, 24)), prefs = UiPrefs(mode = UiMode.Easy))
}
