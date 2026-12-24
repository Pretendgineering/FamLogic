package org.famlogic.feature.people

import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.test.assertCountEquals
import androidx.compose.ui.test.filter
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onAllNodesWithText
import androidx.compose.ui.test.onFirst
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.people.PeopleModel
import org.famlogic.core.people.invitationLink
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakePeople
import org.famlogic.feature.shell.group
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1800dp-xxhdpi")
class PeopleTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")
    private val admin = group("g1", "Cedar family", admin = true)
    private val plain = group("g1", "Cedar family")
    private var shared = ""
    private var copied = ""

    private fun model(b: FakePeople, g: org.famlogic.core.api.models.GroupMembership = admin) =
        PeopleModel({ b }, CoroutineScope(Dispatchers.Unconfined), { "https://family.example.com" }).also { it.open(g) }

    private fun show(m: PeopleModel, g: org.famlogic.core.api.models.GroupMembership = admin) = rule.setContent {
        FamTheme(UiPrefs(), systemDark = false) { PeopleCard(g, m, { shared = it }, { copied = it }) }
    }

    private fun click(text: String) = rule.onAllNodesWithText(text).filter(hasClickAction()).onFirst().performClick()

    @Test fun `an admin sees everyone, who is waiting, and each role`() {
        val m = model(FakePeople())
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Jonas").assertExists()
        rule.onNodeWithText("Waiting for approval").assertExists()
        rule.onAllNodesWithText("Adult", substring = true).onFirst().assertExists()
    }

    @Test fun `people are grouped by kind with a coloured badge and a role pill and a row opens in place`() {
        val m = model(FakePeople())
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Adults").assertExists()
        rule.onNodeWithText("Older children").assertExists()
        rule.onNodeWithText("Friends and others").assertExists()
        rule.onNodeWithText("Younger children").assertDoesNotExist()
        rule.onNodeWithText("Group admin").assertExists()
        rule.onNodeWithText("Only a Group admin changes a role.").assertDoesNotExist()
        rule.onNode(androidx.compose.ui.test.hasContentDescription("Jonas", substring = true) and hasClickAction()).performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Only a Group admin changes a role.").assertDoesNotExist()
        rule.onNodeWithContentDescription("Change role of Jonas").assertExists()
        assertEquals("#26c6da", m.state.value.colors["m-3"])
        assertEquals("A", org.famlogic.core.people.PeopleWords.letter("ada"))
        assertTrue(org.famlogic.core.people.PeopleWords.lightInk("#ffff00"))
        assertEquals(false, org.famlogic.core.people.PeopleWords.lightInk("#1565c0"))
        assertEquals("#8e24aa", org.famlogic.core.people.PeopleWords.colorOf(null, 0))
        assertEquals("#123456", org.famlogic.core.people.PeopleWords.colorOf("#123456", 0))
    }

    @Test fun `a plain member sees names only`() {
        val m = model(FakePeople(), plain)
        show(m, plain)
        rule.waitForIdle()
        rule.onNodeWithText("Jonas").assertExists()
        rule.onAllNodesWithText("Invite someone").assertCountEquals(0)
        rule.onAllNodesWithText("Approve").assertCountEquals(0)
    }

    @Test fun `approving and declining go to the server`() {
        val b = FakePeople()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        click("Approve")
        rule.waitForIdle()
        assertEquals(listOf("approve m-4"), b.calls)
        rule.onAllNodesWithText("Waiting for approval").assertCountEquals(0)
    }

    @Test fun `declining removes the person`() {
        val b = FakePeople()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        click("Decline")
        rule.waitForIdle()
        assertEquals(listOf("decline m-4"), b.calls)
        rule.onAllNodesWithText("Noor").assertCountEquals(0)
    }

    @Test fun `changing a role opens the choices and saves the one picked`() {
        val b = FakePeople()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNode(androidx.compose.ui.test.hasContentDescription("Ada", substring = true) and hasClickAction()).performClick()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Change role of Ada").performClick()
        rule.waitForIdle()
        click("Teenager")
        rule.waitForIdle()
        assertEquals(listOf("role m-3 teenager"), b.calls)
        assertEquals(null, m.state.value.choosingFor)
    }

    @Test fun `an invitation link is made with the chosen role and approval, and can be shared or copied`() {
        val b = FakePeople()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        click("Teenager")
        rule.onNodeWithContentDescription("A group admin approves them first").performClick()
        click("Make an invitation link")
        rule.waitForIdle()
        assertEquals(listOf("invite teenager true"), b.calls)
        assertEquals("https://family.example.com/#/join/tok%20en%2F1", m.state.value.link)
        click("Share")
        click("Copy")
        assertEquals("https://family.example.com/#/join/tok%20en%2F1", shared)
        assertEquals(shared, copied)
    }

    @Test fun `a waiting invitation can be cancelled`() {
        val b = FakePeople()
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Cancel the Friend invitation").performClick()
        rule.waitForIdle()
        assertEquals(listOf("revoke inv-1"), b.calls)
        assertTrue(m.state.value.pending.isEmpty())
    }

    @Test fun `a refusal is shown in the server's own words`() {
        val b = FakePeople().also { it.failWith = ShellProblem("Only a Group Admin can do that.") }
        val m = model(b)
        show(m)
        rule.waitForIdle()
        rule.onNodeWithText("Only a Group Admin can do that.").assertExists()
    }

    @Test fun `the link is built the way the web builds it`() {
        assertEquals("https://s.example/#/join/abc-123_X", invitationLink("https://s.example/", "abc-123_X"))
    }

    private fun shot(name: String) { out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "$name.png").path) }

    @Test fun shotAdmin() {
        val m = model(FakePeople())
        show(m)
        rule.waitForIdle()
        click("Make an invitation link")
        rule.waitForIdle()
        shot("people-admin-phone")
    }

    @Test fun shotMember() {
        val m = model(FakePeople(), plain)
        show(m, plain)
        rule.waitForIdle()
        shot("people-member-phone")
    }
}
