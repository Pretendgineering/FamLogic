package org.famlogic.feature.kudos

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.unit.dp
import java.time.OffsetDateTime
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Kudos
import org.famlogic.core.kudos.KudosBackend
import org.famlogic.core.kudos.KudosModel
import org.famlogic.core.kudos.KudosWords
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun kudos(id: String, from: String, to: String, note: String, stars: Int, status: Kudos.Status, private: Boolean = false, canDecide: Boolean = false) =
    Kudos(id, from, to, note, private, stars, status, OffsetDateTime.parse("2026-12-23T10:00:00Z"), canDecide)

internal class FakeKudos : KudosBackend {
    val log = mutableListOf<String>()
    var mine = listOf(kudos("k1", "m-1", "m-2", "Helped with the bins", 2, Kudos.Status.credited, canDecide = true))
    var waiting = listOf(kudos("k2", "m-3", "m-2", "Tidy room", 3, Kudos.Status.proposed))
    override suspend fun mine(groupId: String) = mine
    override suspend fun waiting(groupId: String) = waiting
    override suspend fun give(groupId: String, to: String, note: String, stars: Int, private: Boolean, changeId: String): Kudos {
        log += "give $to '$note' $stars $private"
        return kudos("k9", "m-1", to, note, stars, Kudos.Status.proposed)
    }
    override suspend fun decide(groupId: String, kudosId: String, approve: Boolean): Kudos { log += "decide $kudosId $approve"; waiting = emptyList(); return mine.first() }
    override suspend fun reverse(groupId: String, kudosId: String, reason: String): Kudos { log += "reverse $kudosId $reason"; return mine.first() }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h3600dp-xxhdpi")
class KudosCardTest {
    @get:Rule val rule = createComposeRule()
    private val names = mapOf("m-1" to "Mira", "m-2" to "Jonas", "m-3" to "Cleo")

    private fun show(b: FakeKudos, canPost: Boolean = true, sent: () -> Unit = {}) {
        val m = KudosModel({ b }, CoroutineScope(Dispatchers.Unconfined), onSent = sent)
        m.open("g1")
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp).verticalScroll(rememberScrollState())) { KudosCard(m, "m-1", names, canPost) } } }
        rule.waitForIdle()
    }

    @Test fun `stars are told in plain words with no counts`() {
        assertEquals("2 stars waiting for an adult", KudosWords.starText(kudos("a", "x", "y", "n", 2, Kudos.Status.proposed)))
        assertEquals("1 star given", KudosWords.starText(kudos("a", "x", "y", "n", 1, Kudos.Status.credited)))
        assertEquals("3 stars given, then corrected", KudosWords.starText(kudos("a", "x", "y", "n", 3, Kudos.Status.reversed)))
        assertEquals("", KudosWords.starText(kudos("a", "x", "y", "n", 0, Kudos.Status.none)))
    }

    @Test fun `a thank-you goes to another person and not to me`() {
        val b = FakeKudos()
        var sent = 0
        show(b, sent = { sent++ })
        rule.onNodeWithText("Mira").assertDoesNotExistCompat()
        rule.onNodeWithText("Jonas").performClick()
        rule.onNodeWithContentDescription("What for").performTextInput("Walked the dog")
        rule.onNodeWithText("5").performClick()
        rule.onNodeWithContentDescription("Only Jonas and I can see this").performClick()
        rule.onNodeWithText("Send thank-you").performClick()
        rule.waitForIdle()
        assertEquals("give m-2 'Walked the dog' 5 true", b.log.last())
        assertEquals(1, sent)
    }

    @Test fun `an adult approves waiting stars and corrects given ones with a reason`() {
        val b = FakeKudos()
        show(b)
        rule.onNodeWithText("Cleo to Jonas: 3 stars. Tidy room").assertExists()
        rule.onNodeWithText("Give the stars").performClick()
        rule.waitForIdle()
        assertEquals("decide k2 true", b.log.last())
        rule.onNodeWithText("Correct the stars").performClick()
        rule.onNodeWithContentDescription("Why correct these stars").performTextInput("Wrong child")
        rule.onNodeWithText("Take the stars back").performClick()
        rule.waitForIdle()
        assertEquals("reverse k1 Wrong child", b.log.last())
    }

    @Test fun `someone who may not post only reads`() {
        show(FakeKudos(), canPost = false)
        rule.onNodeWithText("Send thank-you").assertDoesNotExistCompat()
        rule.onNodeWithText("My thank-yous").assertExists()
    }
}

private fun androidx.compose.ui.test.SemanticsNodeInteraction.assertDoesNotExistCompat() = this.assertDoesNotExist()
