package org.famlogic.core.trips

import org.famlogic.core.api.models.TripStop
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

class ItineraryTest {
    private fun stop(id: String, day: String, position: Int) =
        TripStop(id = id, revision = 1, tripId = "t", day = day, position = position, kind = TripStop.Kind.activity, title = id, place = "", start = "", end = "", notes = "")
    private val list = listOf(stop("a", "2027-03-01", 0), stop("b", "2027-03-01", 1), stop("c", "2027-03-02", 2), stop("d", "", 3))
    private fun ids(p: List<Itinerary.Placed>?) = p!!.map { it.id }
    private fun at(p: List<Itinerary.Placed>?) = p!!.map { "${it.id}@${it.day}" }

    @Test fun groupsByDayWithUnscheduledLast() {
        assertEquals(listOf("2027-03-01" to listOf("a", "b"), "2027-03-02" to listOf("c"), "" to listOf("d")), Itinerary.groupByDay(list).map { it.day to it.stops.map { s -> s.id } })
    }

    @Test fun listsEveryDayOfADatedTrip() {
        assertEquals(listOf("2027-02-27", "2027-02-28", "2027-03-01", "2027-03-02"), Itinerary.tripDays("2027-02-27", "2027-03-02"))
        assertEquals(emptyList<String>(), Itinerary.tripDays("", ""))
    }

    @Test fun showsEmptyDaysToo() {
        assertEquals(listOf("2027-02-28", "2027-03-01", "2027-03-02", ""), Itinerary.shown(list, "2027-02-28", "2027-03-02").map { it.day })
    }

    @Test fun movesAStopBeforeAnotherOnThatStopsDay() {
        assertEquals(listOf("a@2027-03-01", "c@2027-03-01", "b@2027-03-01", "d@"), at(Itinerary.moveStop(list, "c", "2027-03-01", "b")))
    }

    @Test fun dropsOnAnEmptyDayAfterEarlierDaysAndBeforeLaterOnes() {
        assertEquals(listOf("b", "c", "a", "d"), ids(Itinerary.moveStop(list, "a", "2027-03-03", "")))
        assertEquals(listOf("a@2027-03-01", "b@2027-03-01", "d@2027-03-01", "c@2027-03-02"), at(Itinerary.moveStop(list, "d", "2027-03-01", "")))
    }

    @Test fun unschedulesAStopByDroppingItOnTheUnscheduledPart() {
        assertEquals(listOf("b@2027-03-01", "c@2027-03-02", "d@", "a@"), at(Itinerary.moveStop(list, "a", "", "")))
    }

    @Test fun nudgesWithinADayAndAcrossTheEdgeOfOne() {
        assertEquals(listOf("b", "a", "c", "d"), ids(Itinerary.nudgeStop(list, "b", true)))
        assertNull(Itinerary.nudgeStop(list, "a", true))
        assertEquals(listOf("a@2027-03-01", "b@2027-03-02", "c@2027-03-02", "d@"), at(Itinerary.nudgeStop(list, "b", false)))
        assertEquals(listOf("a@2027-03-01", "b@2027-03-01", "c@2027-03-01", "d@"), at(Itinerary.nudgeStop(list, "c", true)))
    }
}
