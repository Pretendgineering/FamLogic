package org.famlogic.core.carmode

import kotlinx.coroutines.ExperimentalCoroutinesApi
import kotlinx.coroutines.test.TestScope
import kotlinx.coroutines.test.UnconfinedTestDispatcher
import org.famlogic.core.api.models.IncomingJourney
import org.famlogic.core.api.models.Journey
import org.famlogic.core.api.models.JourneyRecipientInput
import org.famlogic.core.api.models.SaveJourneyRequest
import org.famlogic.core.api.models.SavedJourney
import org.famlogic.core.api.models.StartJourneyRequest
import org.famlogic.core.map.JourneysBackend
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

@OptIn(ExperimentalCoroutinesApi::class)
class CarTripModelTest {
    private val started = mutableListOf<StartJourneyRequest>()
    private val savedStarted = mutableListOf<String>()
    private val arrived = mutableListOf<String>()
    private val school = SavedJourney("s1", "School run", "Cedar school", "", listOf(JourneyRecipientInput("m2", departure = true, eta = true)), 15)
    private val backend = object : JourneysBackend {
        override suspend fun mine(groupId: String) = emptyList<Journey>()
        override suspend fun incoming(groupId: String) = emptyList<IncomingJourney>()
        override suspend fun saved(groupId: String) = listOf(school)
        override suspend fun start(groupId: String, request: StartJourneyRequest) { started += request }
        override suspend fun save(groupId: String, request: SaveJourneyRequest) = Unit
        override suspend fun eta(groupId: String, journeyId: String, minutes: Int) = Unit
        override suspend fun arrive(groupId: String, journeyId: String) { arrived += journeyId }
        override suspend fun cancel(groupId: String, journeyId: String) = Unit
        override suspend fun startSaved(groupId: String, savedId: String) { savedStarted += savedId }
        override suspend fun removeSaved(groupId: String, savedId: String) = Unit
    }
    private fun model() = CarTripModel({ backend }, TestScope(UnconfinedTestDispatcher()), { mapOf("m2" to "Jules") }).also { it.load("g") }

    @Test fun savedTripsNameWhoWouldBeToldButTellNobodyUntilChosen() {
        val m = model()
        val t = m.state.value.saved.single()
        assertEquals("Jules (left and ETA)", t.told)
        assertTrue(started.isEmpty() && savedStarted.isEmpty())
    }

    @Test fun startingQuietlyNamesNobody() {
        val m = model()
        m.startQuietly("s1")
        assertEquals(emptyList<JourneyRecipientInput>(), started.single().recipients)
        assertEquals("Cedar school", started.single().destination)
        assertTrue(savedStarted.isEmpty())
        assertEquals("You are on your way. Nobody was told.", m.state.value.note)
    }

    @Test fun tellingIsAChoiceMadeForThisTripAndUsesTheSavedPeople() {
        val m = model()
        m.startAndTell("s1")
        assertEquals(listOf("s1"), savedStarted)
        assertTrue(started.isEmpty())
    }

    @Test fun anUnknownTripDoesNothing() {
        val m = model()
        m.startQuietly("nope"); m.startAndTell("nope")
        assertTrue(started.isEmpty() && savedStarted.isEmpty())
    }
}
