package org.famlogic.feature.calendar

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CalendarRide
import org.famlogic.core.api.models.CalendarRideRequest
import org.famlogic.core.api.models.CalendarRides
import org.famlogic.core.calendar.CalendarBackend
import org.famlogic.core.calendar.RideWords
import org.famlogic.core.calendar.RidesModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeCalendar
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun ride(leg: CalendarRide.Leg, driver: String = "", asked: String = "", occurrence: String = "") =
    CalendarRide("e1", occurrence, leg, driver, asked, "")

private class FakeRides(var rides: List<CalendarRide> = emptyList()) : CalendarBackend by FakeCalendar() {
    val log = mutableListOf<CalendarRideRequest>()
    override suspend fun rides(groupId: String, eventId: String) = CalendarRides(rides, emptyList())
    override suspend fun changeRide(groupId: String, eventId: String, request: CalendarRideRequest) {
        log += request
        if (request.action == CalendarRideRequest.Action.offer) rides = rides + ride(CalendarRide.Leg.valueOf(request.leg.value), "m-g1")
    }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class RidesTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeRides, me: String = "m-g1", canEdit: Boolean = true, occurrence: String? = null, hasDate: Boolean = false): RidesModel {
        val m = RidesModel({ b }, CoroutineScope(Dispatchers.Unconfined), "g1", "e1", me, canEdit, occurrence)
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { RidesSection(m, hasDate) } } }
        rule.waitForIdle()
        return m
    }

    @Test fun theWordsMatchTheWeb() {
        val names = { id: String -> if (id == "m-2") "Jonas" else "Someone" }
        assertEquals("Nobody is driving yet", RideWords.text(null, names, "m-g1"))
        assertEquals("You are driving", RideWords.text(ride(CalendarRide.Leg.dropoff, "m-g1"), names, "m-g1"))
        assertEquals("Jonas is driving", RideWords.text(ride(CalendarRide.Leg.dropoff, "m-2"), names, "m-g1"))
        assertEquals("You have been asked to drive", RideWords.text(ride(CalendarRide.Leg.dropoff, asked = "m-g1"), names, "m-g1"))
        assertEquals("You are driving; Jonas has been asked to take over", RideWords.text(ride(CalendarRide.Leg.dropoff, "m-g1", "m-2"), names, "m-g1"))
        // A date's own ride wins over the one for every date.
        val rides = listOf(ride(CalendarRide.Leg.pickup, "m-2"), ride(CalendarRide.Leg.pickup, "m-g1", occurrence = "2026-12-30"))
        assertEquals("m-g1", RideWords.rideFor(rides, CalendarRideRequest.Leg.pickup, "2026-12-30")?.driver)
        assertEquals("m-2", RideWords.rideFor(rides, CalendarRideRequest.Leg.pickup, "2026-12-31")?.driver)
    }

    @Test fun aPersonOffersToDriveAndAsksSomeoneElse() {
        val b = FakeRides()
        show(b)
        rule.onAllNodesWithText("Nobody is driving yet").assertCountEquals(2)
        rule.onNodeWithContentDescription("I will drive, Drop-off").performClick()
        rule.waitForIdle()
        assertEquals(CalendarRideRequest.Action.offer, b.log.single().action)
        assertEquals(CalendarRideRequest.Leg.dropoff, b.log.single().leg)
        rule.onNodeWithText("You are driving").assertExists()
        // Asking someone needs a choice first.
        rule.onNodeWithContentDescription("Ask, Pickup").performClick()
        rule.onNodeWithText("Choose who first.").assertExists()
        rule.onAllNodesWithText("Jonas", substring = true)[1].performClick()
        rule.onNodeWithContentDescription("Ask, Pickup").performClick()
        rule.waitForIdle()
        assertEquals("m-2", b.log.last().member)
        assertEquals(CalendarRideRequest.Action.ask, b.log.last().action)
    }

    @Test fun anAskedPersonAnswersAndNoSectionShowsWithoutAccess() {
        val b = FakeRides(listOf(ride(CalendarRide.Leg.pickup, asked = "m-g1")))
        show(b, canEdit = false)
        rule.onNodeWithText("You have been asked to drive").assertExists()
        rule.onNodeWithContentDescription("No, Pickup").performClick()
        rule.waitForIdle()
        assertEquals(CalendarRideRequest.Action.decline, b.log.single().action)
        rule.onNodeWithText("Seeing who is driving does not show anyone where they are.").assertExists()
    }
}
