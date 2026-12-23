package org.famlogic.core.map

import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.IncomingJourney
import org.famlogic.core.api.models.Journey
import org.famlogic.core.api.models.JourneyRecipient
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SaveJourneyRequest
import org.famlogic.core.api.models.SavedJourney
import org.famlogic.core.api.models.StartJourneyRequest
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

private class FakeJourneys : JourneysBackend {
    val log = mutableListOf<String>()
    var mine = listOf(Journey("j1", "School", "", Journey.Status.active, "", "", "", Journey.EtaState.unavailable, listOf(JourneyRecipient("m2", "Jonas", true, false))))
    override suspend fun mine(groupId: String) = mine
    override suspend fun incoming(groupId: String) = emptyList<IncomingJourney>()
    override suspend fun saved(groupId: String) = emptyList<SavedJourney>()
    override suspend fun start(groupId: String, request: StartJourneyRequest) { log += "start ${request.destination} ${request.placeId} ${request.minutes} " + request.recipients!!.joinToString { "${it.member}:${it.departure}/${it.eta}" } }
    override suspend fun save(groupId: String, request: SaveJourneyRequest) { log += "save ${request.name}" }
    override suspend fun eta(groupId: String, journeyId: String, minutes: Int) { log += "eta $journeyId $minutes" }
    override suspend fun arrive(groupId: String, journeyId: String) { log += "arrive $journeyId" }
    override suspend fun cancel(groupId: String, journeyId: String) { log += "cancel $journeyId" }
    override suspend fun startSaved(groupId: String, savedId: String) { log += "go $savedId" }
    override suspend fun removeSaved(groupId: String, savedId: String) { log += "rm $savedId" }
}

class JourneysTest {
    private val people = listOf(Member("m1", "Mira", true, false, "adult", false), Member("m2", "Jonas", false, false, "teen", false))

    @Test fun anEstimateIsWordedAndNeverShowsAPosition() {
        val now = Instant.parse("2026-12-23T10:00:00Z")
        assertEquals("ETA not shared with you", JourneyWords.etaWords("", "", now))
        assertEquals("No estimate yet", JourneyWords.etaWords("", "unavailable", now))
        assertEquals("About 12 minutes", JourneyWords.etaWords("2026-12-23T10:12:00Z", "ok", now))
        assertEquals("About 1 minute", JourneyWords.etaWords("2026-12-23T10:01:00Z", "ok", now))
        assertEquals("Due now", JourneyWords.etaWords("2026-12-23T09:59:00Z", "ok", now))
        assertEquals("About 5 minutes, not updated for a while", JourneyWords.etaWords("2026-12-23T10:05:00Z", "stale", now))
        assertEquals("both", JourneyWords.choiceOf(true, true))
        assertEquals("none", JourneyWords.choiceOf(false, false))
    }

    @Test fun aJourneyIsStartedWithWhoIsToldAndManagedFromTheList() {
        val b = FakeJourneys()
        val m = JourneysModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1", "m1", people)
        assertEquals(listOf("m2"), m.others.map { it.membershipId })
        assertEquals("Nobody is told.", JourneyWords.told(b.mine.first().copy(recipients = emptyList()), m::name))
        assertEquals("Told: Jonas (left).", JourneyWords.told(b.mine.first(), m::name))
        assertFalse(m.ready())
        m.destination("Gran's")
        m.minutes("20")
        m.choose("m2", "both")
        m.start()
        assertEquals("start Gran's  20 m2:true/true".replace("  ", " null "), b.log.last())
        assertEquals("You are on your way.", m.state.value.note)
        assertEquals("", m.state.value.destination)
        m.newEta("j1", "15"); m.updateEta(b.mine.first())
        assertEquals("eta j1 15", b.log.last())
        m.arrive(b.mine.first()); assertEquals("arrive j1", b.log.last())
        m.cancel(b.mine.first()); assertEquals("cancel j1", b.log.last())
        m.destination("School"); m.saveTrip(); assertTrue("a trip needs a name", b.log.none { it.startsWith("save") })
        m.tripName("Gran run"); m.saveTrip(); assertEquals("save Gran run", b.log.last())
    }
}
