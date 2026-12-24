package org.famlogic.feature.safety

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import java.time.ZoneId
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SafeJourney
import org.famlogic.core.api.models.SafeJourneyInput
import org.famlogic.core.api.models.SafeJourneyWatcher
import org.famlogic.core.safety.SafeJourneyBackend
import org.famlogic.core.safety.SafeJourneyModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

internal fun journey(id: String, mine: Boolean, state: String = "active", watching: String = "waiting", watchers: List<SafeJourneyWatcher> = emptyList(), every: Int = 0) =
    SafeJourney(id = id, subject = "Birch Cedar", subjectId = "m2", destination = "the library", practice = false, state = state, startedAt = "2026-12-23T08:00:00Z", expiresAt = "2026-12-23T08:30:00Z",
        checkInEveryMin = every, nextCheckInAt = "", graceMin = 10, extensions = 0, closedAt = "", mine = mine, watching = watching, watchers = watchers)

internal fun watcher(id: String, name: String, state: String) = SafeJourneyWatcher(id, name, state, "2026-12-23T08:00:00Z", "")

internal class FakeJourney(var all: List<SafeJourney>) : SafeJourneyBackend {
    val log = mutableListOf<String>()
    var started: SafeJourneyInput? = null
    override suspend fun list(groupId: String) = all
    override suspend fun start(groupId: String, input: SafeJourneyInput) { started = input; log += "start" }
    override suspend fun act(groupId: String, journeyId: String, action: String) { log += "$action $journeyId" }
    override suspend fun extend(groupId: String, journeyId: String, minutes: Int) { log += "extend $journeyId $minutes" }
    val shared = mutableListOf<org.famlogic.core.api.models.SafetyPositionReport>()
    override suspend fun sharePosition(groupId: String, journeyId: String, report: org.famlogic.core.api.models.SafetyPositionReport): SafeJourney { shared += report; return all.first { it.id == journeyId } }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class SafeJourneyBlockTest {
    @get:Rule val rule = createComposeRule()
    private val others = listOf(Member("m2", "Birch Cedar", false, false), Member("m3", "Cleo Lake", false, false))

    private fun show(b: FakeJourney) {
        val m = SafeJourneyModel({ b }, CoroutineScope(Dispatchers.Unconfined), zone = { ZoneId.of("UTC") })
        m.open("g1")
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { SafeJourneyBlock(m, others) } } }
        rule.waitForIdle()
    }

    @Test fun startingSendsTheChosenWatchersAndSaysNobodyWatchesYet() {
        val b = FakeJourney(emptyList())
        show(b)
        rule.onNodeWithContentDescription("Check in every, in minutes (0 for none)").performTextInput("5")
        rule.onNodeWithContentDescription("Ask to watch: Birch Cedar").performClick()
        rule.onNodeWithText("Start a Safe Journey").performClick()
        rule.waitForIdle()
        val i = b.started!!
        assertEquals(30, i.durationMin)
        assertEquals(50, i.checkInEveryMin) // typed after the default 0
        assertEquals(listOf("m2"), i.watchers)
        rule.onNodeWithText("Started. Nobody is watching until they say so.").assertExists()
    }

    @Test fun myJourneyShowsWhoActuallyWatchesAndWhoHasNotAnswered() {
        val b = FakeJourney(listOf(journey("j1", true, watchers = listOf(watcher("m2", "Birch Cedar", "acknowledged"), watcher("m3", "Cleo Lake", "requested")), watching = "watched", every = 10)))
        show(b)
        rule.onNodeWithText("Your journey to the library: On now.").assertExists()
        rule.onNodeWithText("Due by 08:30.").assertExists()
        rule.onNodeWithText("Watched by Birch Cedar.").assertExists()
        rule.onNodeWithText("Not answered yet: Cleo Lake.").assertExists()
        rule.onNodeWithText("Start a Safe Journey").assertDoesNotExist()
        rule.onNodeWithText("Check in").performClick()
        rule.onNodeWithContentDescription("Add minutes").performTextInput("20")
        rule.onNodeWithText("Add time").performClick()
        rule.onNodeWithText("Mark this journey as arrived").performClick()
        rule.waitForIdle()
        assertEquals(listOf("checkin j1", "extend j1 20", "arrived j1"), b.log)
    }

    @Test fun nobodyAskedAndNotShownAsWatching() {
        val b = FakeJourney(listOf(journey("j1", true, watching = "nobody")))
        show(b)
        rule.onNodeWithText("Nobody was asked to watch.").assertExists()
        rule.onNodeWithText("End without arriving").performClick()
        rule.waitForIdle()
        assertEquals(listOf("end j1"), b.log)
    }

    @Test fun aNamedWatcherAcknowledgesWithIWillWatch() {
        val b = FakeJourney(listOf(journey("j2", false, watchers = listOf(watcher("m1", "Ash Cedar", "requested")))))
        show(b)
        rule.onNodeWithText("Birch Cedar's journey to the library: On now.").assertExists()
        rule.onNodeWithText("I will watch").performClick()
        rule.waitForIdle()
        assertEquals(listOf("watch j2"), b.log)
    }

    @Test fun aMissedJourneyCanStillBeMarkedArrived() {
        val b = FakeJourney(listOf(journey("j1", true, state = "missed", watching = "watched")))
        show(b)
        rule.onNodeWithText("Your journey to the library: Not arrived in time.").assertExists()
        rule.onNodeWithText("Mark this journey as arrived").assertExists()
        rule.onNodeWithText("End without arriving").assertDoesNotExist()
        rule.onNodeWithText("Start a Safe Journey").assertExists()
    }

    @Test fun `sharing where I am is off until chosen and never in practice`() {
        val b = FakeJourney(emptyList())
        show(b)
        rule.onNodeWithText("Start a Safe Journey").performClick()
        rule.waitForIdle()
        assertEquals(false, b.started!!.shareLocation)
        rule.onNodeWithContentDescription("Share where I am with the people watching until this ends").performClick()
        rule.onNodeWithText("Start a Safe Journey").performClick()
        rule.waitForIdle()
        assertEquals(true, b.started!!.shareLocation)
    }

    @Test fun `a journey that shares sends this phone's reading and shows the position it was given`() {
        val pos = org.famlogic.core.api.models.SafetyPosition(lat = 51.5, lng = -1.25, accuracyM = 12.0, at = "2026-12-23T08:10:00Z", live = false)
        val j = journey("j1", true).copy(shareLocation = true, position = pos)
        val b = FakeJourney(listOf(j))
        val m = SafeJourneyModel({ b }, CoroutineScope(Dispatchers.Unconfined), zone = { ZoneId.of("UTC") },
            positions = org.famlogic.core.safety.PositionBody({ org.famlogic.core.api.models.SafetyFix(lat = 51.5, lng = -1.25, accuracyM = 12.0, at = "2026-12-23T08:10:00Z") }),
            minute = { kotlinx.coroutines.awaitCancellation() })
        m.open("g1")
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { SafeJourneyBlock(m, others) } } }
        rule.waitForIdle()
        assertEquals(1, b.shared.size)
        val spot = listOf(51.5, -1.25).joinToString(", ") { "%.5f".format(java.util.Locale.ROOT, it) }
        rule.onNodeWithText("Last known position: $spot, within about 12 metres, from 08:10. They may be somewhere else now.").assertExists()
        m.clear()
    }
}
