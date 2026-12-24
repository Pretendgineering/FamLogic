package org.famlogic.feature.trips

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Calendar
import org.famlogic.core.api.models.CalendarAudience
import org.famlogic.core.api.models.ChecklistTemplate
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.TaskAudience
import org.famlogic.core.api.models.Trip
import org.famlogic.core.api.models.TripBooking
import org.famlogic.core.api.models.TripCalendarLink
import org.famlogic.core.api.models.TripPacking
import org.famlogic.core.api.models.TripStop
import org.famlogic.core.trips.BookingForm
import org.famlogic.core.trips.Itinerary
import org.famlogic.core.trips.StopForm
import org.famlogic.core.trips.TripForm
import org.famlogic.core.trips.TripsBackend
import org.famlogic.core.trips.TripsModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun trip(everyone: Boolean = false, calendar: TripCalendarLink? = null, readers: List<String> = emptyList()) = Trip(
    id = "t1", revision = 1, name = "Lake weekend", destination = "Cedar Lake", start = "2027-02-12", end = "2027-02-14", notes = "", travelers = listOf("m2"), guests = listOf("Aunt Wren"),
    archived = false, owner = "m1", audience = TaskAudience(if (everyone) TaskAudience.Kind.everyone else TaskAudience.Kind.selected, if (everyone) null else listOf("m1", "m2")), bookingReaders = readers, calendar = calendar)

private fun stop(id: String, day: String, pos: Int, title: String = id) =
    TripStop(id = id, revision = 1, tripId = "t1", day = day, position = pos, kind = TripStop.Kind.activity, title = title, place = "", start = "", end = "", notes = "")

internal class FakeTrips : TripsBackend {
    val log = mutableListOf<String>()
    var trip = trip()
    var stops = listOf(stop("s1", "2027-02-12", 0, "Cabin"), stop("s2", "2027-02-12", 1, "Canoe"))
    var bookings = listOf(TripBooking("b1", 1, "t1", "", TripBooking.Kind.lodging, "Cabin booking", "Lake Lodge", "ABC123", ""))
    var packing = emptyList<TripPacking>()
    var none = false
    override suspend fun trips(groupId: String) = if (none) emptyList() else listOf(trip)
    override suspend fun members(groupId: String) = listOf(Member("m1", "Ash Cedar", true, false), Member("m2", "Birch Cedar", false, false), Member("m3", "Cleo Lake", false, false))
    override suspend fun templates(groupId: String) = listOf(ChecklistTemplate("tpl1", "Beach bag", listOf("Towel"), emptyList(), "m1", java.time.OffsetDateTime.parse("2026-12-01T00:00:00Z"), java.time.OffsetDateTime.parse("2026-12-01T00:00:00Z")))
    override suspend fun calendars(groupId: String) = listOf(Calendar("cal1", 1, "Cedar family", Calendar.Color.blue, "", "", "", false, "m1", false, CalendarAudience(CalendarAudience.Kind.everyone), listOf("add_items")))
    override suspend fun create(groupId: String, f: TripForm): Trip { log += "create ${f.name} ${f.travelers} ${f.guests}"; return trip.copy(name = f.name) }
    override suspend fun edit(groupId: String, t: Trip, f: TripForm) { log += "edit ${f.name}" }
    override suspend fun remove(groupId: String, tripId: String) { log += "remove" }
    override suspend fun setAudience(groupId: String, t: Trip, everyone: Boolean) { log += "audience $everyone"; trip = trip(everyone) }
    override suspend fun stops(groupId: String, tripId: String) = stops
    override suspend fun addStop(groupId: String, tripId: String, f: StopForm) { log += "addStop ${f.title} ${f.day}" }
    override suspend fun editStop(groupId: String, tripId: String, s: TripStop, f: StopForm) { log += "editStop ${s.id}" }
    override suspend fun removeStop(groupId: String, tripId: String, stopId: String) { log += "removeStop $stopId" }
    override suspend fun reorder(groupId: String, tripId: String, order: List<Itinerary.Placed>): List<TripStop> { log += "reorder " + order.joinToString(",") { "${it.id}@${it.day}" }; return stops }
    override suspend fun bookings(groupId: String, tripId: String) = bookings
    override suspend fun addBooking(groupId: String, tripId: String, f: BookingForm) { log += "addBooking ${f.title}" }
    override suspend fun editBooking(groupId: String, tripId: String, b: TripBooking, f: BookingForm) { log += "editBooking" }
    override suspend fun removeBooking(groupId: String, tripId: String, bookingId: String) { log += "removeBooking" }
    override suspend fun setReaders(groupId: String, tripId: String, readers: List<String>) { log += "readers $readers" }
    override suspend fun packing(groupId: String, tripId: String) = packing
    override suspend fun startPacking(groupId: String, tripId: String, templateId: String, forIds: List<String>) { log += "pack $templateId $forIds" }
    override suspend fun addToCalendar(groupId: String, tripId: String, calendarId: String, zone: String) { log += "calendar $calendarId" }
    override suspend fun removeFromCalendar(groupId: String, tripId: String) { log += "uncalendar" }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h6000dp-xxhdpi")
class TripsCardTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeTrips, may: (String, String) -> Boolean = { _, _ -> true }): TripsModel {
        val m = TripsModel({ b }, CoroutineScope(Dispatchers.Unconfined), zone = { "UTC" })
        m.open("g1", "m1")
        rule.setContent { androidx.compose.runtime.CompositionLocalProvider(org.famlogic.feature.shell.LocalMay provides may) { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { TripsCard(m) } } } }
        rule.waitForIdle()
        return m
    }

    @Test fun theListShowsWhoCanSeeEachTripAndOpensOnItsItinerary() {
        show(FakeTrips())
        rule.onNodeWithText("Lake weekend").assertExists()
        rule.onNodeWithText("Only the people on it", substring = false).assertExists()
        rule.onNodeWithText("Lake weekend").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Only Ash Cedar, Birch Cedar can see this trip. Also going: Aunt Wren", substring = false).assertExists()
        rule.onNodeWithContentDescription("Activity \u00B7 Cabin").assertExists()
        rule.onNodeWithContentDescription("Activity \u00B7 Canoe").assertExists()
    }

    @Test fun planATripIsOfferedOnlyWhenTheTripsRuleAllowsIt() {
        show(FakeTrips().also { it.none = true }, may = { area, action -> !(area == "trips" && action == "create_shared") })
        rule.onNodeWithText("No trips yet.", substring = false).assertExists()
        rule.onAllNodesWithText("Plan a trip").assertCountEquals(0)
    }

    @Test fun planningATripSendsTheTravelersAndGuests() {
        val b = FakeTrips()
        show(b)
        rule.onNodeWithText("Plan a trip").performClick()
        rule.onNodeWithContentDescription("Name").performTextInput("Beach week")
        rule.onNodeWithContentDescription("Going: Cleo Lake").performClick()
        rule.onNodeWithContentDescription("Others going (names, separated by commas)").performTextInput("Uncle Fir, Aunt Wren")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("create Beach week [m3] Uncle Fir, Aunt Wren", b.log.single())
    }

    @Test fun sharingWithEveryoneNeedsAConfirmAndCanBeUndone() {
        val b = FakeTrips()
        show(b)
        rule.onNodeWithText("Lake weekend").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Share with everyone").performClick()
        rule.onNodeWithText("Everyone in this group will be able to see this trip and every stop on it. You can limit it to the travelers again later.").assertExists()
        assertEquals(emptyList<String>(), b.log)
        rule.onAllNodesWithText("Share with everyone")[1].performClick()
        rule.waitForIdle()
        assertEquals(listOf("audience true"), b.log)
        rule.onNodeWithText("Limit to the travelers").assertExists()
        rule.onNodeWithText("Limit to the travelers").performClick()
        rule.waitForIdle()
        assertEquals(listOf("audience true", "audience false"), b.log)
    }

    @Test fun aStopMovesWithTheAccessibilityActionAndAddsOnADay() {
        val b = FakeTrips()
        show(b)
        rule.onNodeWithText("Lake weekend").performClick()
        rule.waitForIdle()
        val node = rule.onNodeWithContentDescription("Activity \u00B7 Canoe").fetchSemanticsNode()
        val earlier = node.config[SemanticsActions.CustomActions].first { it.label == "Move Canoe earlier" }
        rule.runOnUiThread { earlier.action() }
        rule.waitForIdle()
        assertEquals(listOf("reorder s2@2027-02-12,s1@2027-02-12"), b.log)

        rule.onAllNodesWithText("Add a stop on this day")[0].performClick()
        rule.onNodeWithContentDescription("Title").performTextInput("Hike")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("addStop Hike 2027-02-12", b.log.last())
    }

    @Test fun bookingsAreSealedAndTheMakerPicksReaders() {
        val b = FakeTrips()
        show(b)
        rule.onNodeWithText("Lake weekend").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Cabin booking").assertExists()
        rule.onNodeWithText("Reference ABC123").assertExists()
        rule.onNodeWithText("Confirmation numbers are sealed. Only you, the person who added each one and the people picked below can see them, even when the trip is shared with everyone.").assertExists()
        rule.onNodeWithContentDescription("May read bookings: Birch Cedar").performClick()
        rule.waitForIdle()
        assertEquals("readers [m2]", b.log.last())
        rule.onNodeWithText("Add a booking").performClick()
        rule.onNodeWithContentDescription("Title").performTextInput("Ferry")
        rule.onNodeWithText("Save").performClick()
        rule.waitForIdle()
        assertEquals("addBooking Ferry", b.log.last())
    }

    @Test fun packingFromATemplateAndTheCalendarShowOnlyNameAndDates() {
        val b = FakeTrips()
        show(b)
        rule.onNodeWithText("Lake weekend").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Beach bag").performClick()
        rule.onNodeWithContentDescription("Packing for: Birch Cedar").performClick()
        rule.onNodeWithText("Make the list").performClick()
        rule.waitForIdle()
        assertEquals("pack tpl1 [m2]", b.log.last())
        rule.onNodeWithText("Cedar family").performClick()
        rule.onNodeWithText("The entry shows only the name and the dates, never the places or bookings.").assertExists()
        rule.onNodeWithText("Put on the calendar").performClick()
        rule.waitForIdle()
        assertEquals("calendar cal1", b.log.last())
    }

    @Test fun removingATripAsksFirst() {
        val b = FakeTrips()
        show(b)
        rule.onNodeWithText("Lake weekend").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Remove trip").performClick()
        rule.onNodeWithText("The trip and all its stops go to the recycle bin.").assertExists()
        assertEquals(emptyList<String>(), b.log)
        rule.onNodeWithText("Remove trip").performClick()
        rule.waitForIdle()
        assertEquals(listOf("remove"), b.log)
    }
}
