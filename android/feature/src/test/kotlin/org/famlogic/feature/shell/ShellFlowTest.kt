package org.famlogic.feature.shell

import androidx.compose.ui.test.assertHeightIsAtLeast
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performTextInput
import androidx.compose.ui.test.hasText
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.session.InMemoryDeviceSettings
import org.famlogic.core.session.Screen
import org.famlogic.core.session.Section
import org.famlogic.core.session.ShellModel
import org.famlogic.core.session.SignInFailed
import org.famlogic.core.session.StartState
import org.famlogic.core.design.Tokens
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** The screens driven the way a person would, against a made-up server. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h900dp-xxhdpi")
class ShellFlowTest {
    @get:Rule val rule = createComposeRule()

    private fun model(backend: FakeBackend, settings: InMemoryDeviceSettings = InMemoryDeviceSettings("https://family.example.com")) =
        ShellModel(settings, { backend }, CoroutineScope(Dispatchers.Unconfined))

    @Test
    fun signInShowsGroupsAndSwitching() {
        val backend = FakeBackend(start = StartState.NeedsSignIn)
        val m = model(backend)
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        rule.waitForIdle()
        rule.onNodeWithContentDescription("Username").performTextInput("mira")
        rule.onNodeWithContentDescription("Password").performTextInput("a long enough password")
        rule.onAllNodes(hasText("Sign in") and hasClickAction())[0].performClick()
        rule.waitForIdle()
        assertEquals(listOf("mira" to "a long enough password"), backend.signIns)
        assertTrue(m.state.value.screen is Screen.Main)
        // The first usable group is open, and its count was cleared on the server.
        assertEquals("g1", m.state.value.activeGroupId)
        assertEquals(listOf("g1"), backend.opened)
        m.go(Section.Groups)
        rule.waitForIdle()
        rule.onNodeWithText("Cedar cousins").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("g2", m.state.value.activeGroupId)
        assertEquals(0, m.state.value.unread["g2"])
    }

    @Test
    fun wrongPasswordShowsPlainWords() {
        val backend = FakeBackend().apply { signInError = SignInFailed("That username or password is not right.") }
        val m = model(backend)
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        rule.waitForIdle()
        m.signIn("mira", "nope")
        rule.waitForIdle()
        rule.onNodeWithText("That username or password is not right.").assertExists()
        assertTrue(m.state.value.screen is Screen.SignIn)
    }

    @Test
    fun unusableGroupsCannotBeChosenAndSayWhy() {
        val backend = FakeBackend(start = StartState.SignedIn(cedarMe))
        val m = model(backend)
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        m.go(Section.Groups)
        rule.waitForIdle()
        rule.onNodeWithText("Your membership is suspended by a group admin.").assertExists()
        rule.onNodeWithText("Cedar book club").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals("g1", m.state.value.activeGroupId)
    }

    @Test
    fun noServerYetAsksForOneAndRemembersIt() {
        val settings = InMemoryDeviceSettings()
        val m = ShellModel(settings, { FakeBackend() }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        rule.waitForIdle()
        rule.onNodeWithText("Connect to your server").assertExists()
        m.connect("family.example.com/")
        rule.waitForIdle()
        assertEquals("https://family.example.com", settings.serverUrl)
        rule.onNodeWithText("Use a different server").assertExists()
    }

    @Test
    fun appearanceChoiceChangesTheLookAndIsRemembered() {
        val settings = InMemoryDeviceSettings("https://family.example.com")
        val m = ShellModel(settings, { FakeBackend() }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        rule.waitForIdle()
        rule.onNodeWithText("Appearance").performClick()
        rule.onNodeWithText("Easy Viewing").performClick()
        rule.onNodeWithText("Hobbit Door").performClick()
        rule.waitForIdle()
        assertEquals(UiPrefs(mode = UiMode.Easy, theme = "forest"), settings.load())
    }

    private fun buttonsMeetControlSize(mode: UiMode) {
        val min = Tokens.modes.getValue(mode.id).getValue("control-min")
        val settings = InMemoryDeviceSettings("https://family.example.com").apply { save(UiPrefs(mode = mode)) }
        val m = ShellModel(settings, { FakeBackend(start = StartState.NeedsSetup) }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        rule.waitForIdle()
        val nodes = rule.onAllNodes(hasClickAction())
        val count = nodes.fetchSemanticsNodes().size
        assertTrue("expected buttons", count >= 2)
        for (i in 0 until count) nodes[i].assertHeightIsAtLeast(min.dp)
    }

    @Test fun buttonsMeetTheControlSizeInStandard() = buttonsMeetControlSize(UiMode.Standard)

    @Test fun buttonsMeetTheControlSizeInEasyViewing() = buttonsMeetControlSize(UiMode.Easy)

    // Joining from an invitation

    private fun signInScreen(backend: FakeBackend = FakeBackend(start = StartState.NeedsSignIn)): Pair<FakeBackend, ShellModel> {
        val m = model(backend)
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        rule.waitForIdle()
        return backend to m
    }

    @Test
    fun aNewPersonJoinsFromAPastedLink() {
        val (backend, m) = signInScreen()
        rule.onNodeWithContentDescription("Invitation link or code").performTextInput("https://family.example.com/#/join/abc123")
        rule.onAllNodes(hasText("Continue") and hasClickAction())[0].performClick()
        rule.waitForIdle()
        val inv = m.state.value.screen as Screen.Invitation
        assertEquals("Lake cousins", inv.groupName)
        rule.onNodeWithText("Join Lake cousins").assertExists()
        rule.onNodeWithContentDescription("Username").performTextInput("ada")
        rule.onNodeWithContentDescription("Password (at least 10 characters)").performTextInput("a long enough password")
        rule.onNodeWithContentDescription("Your name in this group").performTextInput("Ada")
        rule.onAllNodes(hasText("Create account and join") and hasClickAction())[0].performClick()
        rule.waitForIdle()
        assertEquals(listOf(listOf("new", "abc123", "ada", "Ada")), backend.joins)
        assertTrue(m.state.value.screen is Screen.Main)
        assertEquals("g7", m.state.value.activeGroupId)
    }

    @Test
    fun aPersonWithAnAccountSignsInAndJoins() {
        val (backend, m) = signInScreen()
        m.openInvitation("abc123")
        rule.waitForIdle()
        m.invitationHaveAccount(true)
        rule.waitForIdle()
        rule.onNodeWithText("Sign in to join Lake cousins").assertExists()
        m.joinExisting("mira", "a long enough password", "")
        rule.waitForIdle()
        assertEquals(listOf(listOf("existing", "abc123", "mira", "")), backend.joins)
        assertEquals("g7", m.state.value.activeGroupId)
    }

    @Test
    fun aSignedInPersonJoinsAnotherGroupWithTheSameAccount() {
        val backend = FakeBackend(start = StartState.SignedIn(cedarMe))
        val m = model(backend)
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        rule.waitForIdle()
        m.go(Section.Groups)
        m.openInvitation("https://family.example.com/#/join/zzz")
        rule.waitForIdle()
        rule.onNodeWithText("You are invited to join Lake cousins as mira.").assertExists()
        m.joinSignedIn("")
        rule.waitForIdle()
        assertEquals(listOf(listOf("signed-in", "zzz", "mira")), backend.joins)
        assertEquals("g7", m.state.value.activeGroupId)
        assertEquals(Section.Home, m.state.value.section)
    }

    @Test
    fun aBrokenInvitationSaysSoAndStaysPut() {
        val backend = FakeBackend(start = StartState.NeedsSignIn).apply { inviteError = SignInFailed("This invitation does not work.") }
        val (_, m) = signInScreen(backend)
        m.openInvitation("abc123")
        rule.waitForIdle()
        assertTrue(m.state.value.screen is Screen.SignIn)
        rule.onNodeWithText("This invitation does not work.").assertExists()
    }

    @Test
    fun textThatIsNotAnInvitationIsRefusedInPlainWords() {
        val (_, m) = signInScreen()
        m.openInvitation("hello there")
        rule.waitForIdle()
        assertTrue(m.state.value.screen is Screen.SignIn)
        assertTrue(m.state.value.error.startsWith("That does not look like an invitation"))
    }

    @Test
    fun aLinkForAnotherServerSwitchesToIt() {
        val (_, m) = signInScreen()
        m.openInvitation("https://lake.example.org/#/join/abc123")
        rule.waitForIdle()
        assertEquals("https://lake.example.org", m.state.value.serverUrl)
        assertTrue(m.state.value.screen is Screen.Invitation)
        m.leaveInvitation()
        assertTrue(m.state.value.screen is Screen.SignIn)
    }

    @Test
    fun aBareCodeNeedsAServerFirst() {
        val m = ShellModel(InMemoryDeviceSettings(), { FakeBackend() }, CoroutineScope(Dispatchers.Unconfined))
        rule.setContent { ShellRoot(m, systemDark = false) }
        m.start()
        rule.waitForIdle()
        m.openInvitation("abc123")
        rule.waitForIdle()
        assertEquals("Enter the server address first, or paste the whole invitation link.", m.state.value.error)
        assertTrue(m.state.value.screen is Screen.NeedsServer)
    }

    @Test
    fun joiningAnInvitationThatNeedsApprovalSaysSoOnTheGroupsTab() {
        val backend = FakeBackend(start = StartState.NeedsSignIn).apply { joinSuspended = true }
        val (_, m) = signInScreen(backend)
        m.openInvitation("abc123")
        rule.waitForIdle()
        m.joinNew("ada", "a long enough password", "Ada")
        rule.waitForIdle()
        assertEquals(Section.Groups, m.state.value.section)
        rule.onNodeWithText("A group admin has to approve you", substring = true).assertExists()
        // The waiting group cannot be opened yet.
        assertEquals("g1", m.state.value.activeGroupId)
    }
}
