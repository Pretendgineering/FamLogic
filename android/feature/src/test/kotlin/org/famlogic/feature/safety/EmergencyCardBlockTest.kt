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
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.EmergencyCard
import org.famlogic.core.api.models.EmergencyCardInput
import org.famlogic.core.api.models.EmergencyCardView
import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.SafetyPerson
import org.famlogic.core.safety.EmergencyBackend
import org.famlogic.core.safety.EmergencyCardModel
import org.famlogic.core.safety.EmergencyWords
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun card(mine: Boolean, name: String, exists: Boolean = true, conditions: List<String> = emptyList(), viewers: List<SafetyPerson>? = null, views: List<EmergencyCardView>? = null) =
    EmergencyCard(membershipId = if (mine) "m1" else "m2", name = name, mine = mine, exists = exists, conditions = conditions, allergies = listOf("Peanuts"), medications = emptyList(), notes = "Spare key with the neighbour", lockScreen = false, updatedAt = "2026-12-23", viewers = viewers, views = views)

private class FakeEmergency : EmergencyBackend {
    val log = mutableListOf<String>()
    var saved: EmergencyCardInput? = null
    var mine = card(true, "Ash Cedar", conditions = listOf("Asthma"), viewers = listOf(SafetyPerson("m2", "Birch Cedar")), views = listOf(EmergencyCardView("m2", "Birch Cedar", "2026-12-22T10:00:00Z")))
    override suspend fun mine(groupId: String) = mine
    override suspend fun shared(groupId: String) = listOf(SafetyPerson("m2", "Birch Cedar"))
    override suspend fun save(groupId: String, input: EmergencyCardInput) { saved = input; log += "save" }
    override suspend fun remove(groupId: String) { log += "remove"; mine = card(true, "Ash Cedar", exists = false) }
    override suspend fun open(groupId: String, membershipId: String): EmergencyCard { log += "open $membershipId"; return card(false, "Birch Cedar", conditions = listOf("Diabetes", "Asthma")) }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class EmergencyCardBlockTest {
    @get:Rule val rule = createComposeRule()
    private val others = listOf(Member("m2", "Birch Cedar", false, false), Member("m3", "Cleo Lake", false, false))

    private fun show(b: FakeEmergency): EmergencyCardModel {
        val m = EmergencyCardModel({ b }, CoroutineScope(Dispatchers.Unconfined))
        m.open("g1")
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { EmergencyCardBlock(m, others) } } }
        rule.waitForIdle()
        return m
    }

    @Test fun myCardShowsMyListsWhoMayReadItAndWhoHas() {
        show(FakeEmergency())
        rule.onNodeWithText("Asthma").assertExists()
        rule.onNodeWithText("Birch Cedar read it on 2026-12-22").assertExists()
        rule.onNodeWithText("Remove my card").assertExists()
    }

    @Test fun savingSendsOneItemPerLineAndTheChosenReaders() {
        val b = FakeEmergency()
        show(b)
        rule.onNodeWithContentDescription("Medications, one per line").performTextInput("Inhaler\n  Insulin ")
        rule.onNodeWithContentDescription("May read: Cleo Lake").performClick()
        rule.onNodeWithText("Save my card").performClick()
        rule.waitForIdle()
        val s = b.saved!!
        assertEquals(listOf("Asthma"), s.conditions)
        assertEquals(listOf("Inhaler", "Insulin"), s.medications)
        assertEquals(setOf("m2", "m3"), s.viewers!!.toSet())
        rule.onNodeWithText("Saved.").assertExists()
    }

    @Test fun anotherPersonsCardOpensAndIsDroppedOnClose() {
        val b = FakeEmergency()
        val m = show(b)
        rule.onNodeWithText("Open Birch Cedar's card").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Conditions: Diabetes, Asthma").assertExists()
        rule.onNodeWithText("Medications: None listed").assertExists()
        assertEquals(listOf("open m2"), b.log)
        m.close()
        rule.waitForIdle()
        rule.onNodeWithText("Conditions: Diabetes, Asthma").assertDoesNotExist()
    }

    @Test fun removingSaysItsListAndLogAreGone() {
        val b = FakeEmergency()
        show(b)
        rule.onNodeWithText("Remove my card").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Removed. Its list and log are gone too.").assertExists()
        rule.onNodeWithText("Remove my card").assertDoesNotExist()
    }
}
