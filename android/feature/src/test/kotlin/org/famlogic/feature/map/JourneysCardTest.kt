package org.famlogic.feature.map

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.IncomingJourney
import org.famlogic.core.api.models.Journey
import org.famlogic.core.api.models.JourneyRecipient
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SaveJourneyRequest
import org.famlogic.core.api.models.SavedJourney
import org.famlogic.core.api.models.StartJourneyRequest
import org.famlogic.core.map.JourneysBackend
import org.famlogic.core.map.JourneysModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private class FakeJ : JourneysBackend {
    val log = mutableListOf<String>()
    override suspend fun mine(groupId: String) = listOf(Journey("j1", "School", "", Journey.Status.active, "", "", "", Journey.EtaState.unavailable, listOf(JourneyRecipient("m2", "Jonas", true, true))))
    override suspend fun incoming(groupId: String) = listOf(IncomingJourney("i1", "Jonas", "m2", "Gran's", "", "", "", "unavailable"))
    override suspend fun saved(groupId: String) = emptyList<SavedJourney>()
    override suspend fun start(groupId: String, request: StartJourneyRequest) { log += "start ${request.destination} " + request.recipients!!.joinToString { "${it.member}:${it.departure}/${it.eta}" } }
    override suspend fun save(groupId: String, request: SaveJourneyRequest) { log += "save ${request.name}" }
    override suspend fun eta(groupId: String, journeyId: String, minutes: Int) { log += "eta $minutes" }
    override suspend fun arrive(groupId: String, journeyId: String) { log += "arrive $journeyId" }
    override suspend fun cancel(groupId: String, journeyId: String) { log += "cancel $journeyId" }
    override suspend fun startSaved(groupId: String, savedId: String) {}
    override suspend fun removeSaved(groupId: String, savedId: String) {}
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class JourneysCardTest {
    @get:Rule val rule = createComposeRule()

    @Test fun aJourneyIsStartedWithWhoIsToldAndEndedOnArrival() {
        val b = FakeJ()
        val model = JourneysModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        model.open("g1", "m1", listOf(Member("m1", "Mira", true, false, "adult", false), Member("m2", "Jonas", false, false, "teen", false)))
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { JourneysCard(model, emptyList()) } }
        rule.onNodeWithText("Nobody you tell here ever sees where you are.").assertExists()
        rule.onNodeWithText("Jonas is going to Gran's.").assertExists()
        rule.onNodeWithText("Told: Jonas (left and ETA).", substring = true).assertExists()
        rule.onNodeWithContentDescription("Destination").performTextInput("Gran's")
        rule.onNodeWithText("Told I left only (Jonas)", substring = true).performClick()
        rule.onNodeWithText("I am leaving now").performClick()
        rule.waitForIdle()
        assertEquals("start Gran's m2:true/false", b.log.last())
        rule.onNodeWithText("I got to School").performClick()
        rule.waitForIdle()
        assertEquals("arrive j1", b.log.last())
        val dir = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        rule.onRoot().captureRoboImage(File(dir, "journeys-phone.png").path)
    }
}
