package org.famlogic.feature.shell

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onRoot
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.CoroutineScope
import org.famlogic.core.home.Surface
import org.famlogic.core.home.HomeEditor
import org.famlogic.core.home.HomeState
import org.famlogic.core.session.InMemoryDeviceSettings
import org.famlogic.core.session.Screen
import org.famlogic.core.session.Section
import org.famlogic.core.session.ShellModel
import org.famlogic.core.session.ShellState
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.SchemePref
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.home.LocalNow
import androidx.compose.foundation.background
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.unit.dp
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.RuntimeEnvironment
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/**
 * Draws every screen in the looks people can choose, on a phone, a tablet and a wide screen, and writes a picture of each.
 * The pictures land in build/screenshots (set FAMLOGIC_SHOTS to put them somewhere else). They are looked at by a person
 * and attached to pull requests; nothing compares them against a stored copy, so a deliberate restyle never fails a build.
 */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35])
class ScreenshotsTest {
    @get:Rule val rule = createComposeRule()

    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private val phone = "w390dp-h900dp-xxhdpi"
    private val phoneTall = "w390dp-h2000dp-xxhdpi"
    private val tablet = "w768dp-h1100dp-xhdpi"
    private val wide = "w1100dp-h900dp-xhdpi"

    private fun model() = ShellModel(InMemoryDeviceSettings(), { FakeBackend() }, CoroutineScope(Dispatchers.Unconfined))

    private fun shot(name: String, qualifiers: String, state: ShellState, dark: Boolean = false, home: HomeState = defaultHome()) {
        RuntimeEnvironment.setQualifiers(qualifiers)
        val m = model()
        rule.setContent {
            CompositionLocalProvider(LocalNow provides fixedNow) {
                FamTheme(state.prefs, systemDark = dark) { ShellContent(state, home, m, dark) }
            }
        }
        rule.waitForIdle()
        out.mkdirs()
        rule.onRoot().captureRoboImage(File(out, "$name.png").path)
    }

    private fun defaultHome(surface: Surface = Surface.Phone): HomeState = HomeState.Ready(twoPageHome(surface).grid, managed = false, saved = true)

    private fun main(prefs: UiPrefs = UiPrefs()) = ShellState(
        screen = Screen.Main(cedarMe), prefs = prefs, groups = cedarGroups, unread = mapOf("g2" to 3), activeGroupId = "g1",
        serverUrl = "https://family.example.com",
    )

    @Test fun server() = shot("server-standard-phone", phone, ShellState(screen = Screen.NeedsServer))

    @Test fun serverError() = shot(
        "server-error-phone", phone, ShellState(screen = Screen.NeedsServer, error = "Enter the server address, for example https://family.example.com"),
    )

    @Test fun setup() = shot("setup-standard-phone", phone, ShellState(screen = Screen.Setup))

    @Test fun setupEasy() = shot("setup-easy-phone", phone, ShellState(screen = Screen.Setup, prefs = UiPrefs(mode = UiMode.Easy)))

    @Test fun setupOff() = shot("setup-off-phone", phone, ShellState(screen = Screen.SetupOff))

    @Test fun unreachable() = shot(
        "unreachable-phone", phone, ShellState(screen = Screen.Unreachable("Cannot reach the server. Check the connection and try again.")),
    )

    @Test fun signInWrong() = shot(
        "signin-wrong-password-phone", phone,
        ShellState(screen = Screen.SignIn, serverUrl = "https://family.example.com", error = "That username or password is not right."),
    )

    @Test fun groupsStandard() = shot("groups-standard-phone", phoneTall, main().copy(section = Section.Groups))

    @Test fun homeStandard() = shot("home-standard-phone", phoneTall, main())

    @Test fun groupsEasy() = shot("home-groups-easy-phone", phoneTall, main(UiPrefs(mode = UiMode.Easy)))

    @Test fun groupsDark() = shot("home-groups-dark-phone", phoneTall, main(UiPrefs(scheme = SchemePref.Dark)), dark = true)

    @Test fun groupsForestDark() = shot("home-groups-forest-dark-phone", phoneTall, main(UiPrefs(theme = "forest", scheme = SchemePref.Dark)), dark = true)

    @Test fun groupsContrast() = shot("home-groups-contrast-phone", phoneTall, main(UiPrefs(theme = "contrast")))

    @Test fun groupsTablet() = shot("home-groups-standard-tablet", "w768dp-h1500dp-xhdpi", main(), home = defaultHome(Surface.Tablet))

    @Test fun groupsWide() = shot("home-groups-standard-wide", wide, main(), home = defaultHome(Surface.Desktop))

    @Test fun homeLoading() = shot("home-loading-phone", phoneTall, main(), home = HomeState.Loading)

    @Test fun homeEmpty() = shot(
        "home-empty-phone", phoneTall,
        main(), home = HomeState.Ready(org.famlogic.core.home.HomeGrid(4, 6, emptyList()), managed = false, saved = true),
    )

    @Test fun homeManaged() = shot(
        "home-managed-phone", phoneTall, main(), home = HomeState.Ready(twoPageHome().grid, managed = true, saved = true),
    )

    @Test fun newGroup() = shot("new-group-phone", phoneTall, main().copy(creatingGroup = true, section = Section.Groups))

    @Test fun noGroups() = shot("no-groups-phone", phoneTall, main().copy(groups = emptyList(), activeGroupId = null, section = Section.Groups), home = HomeState.Loading)

    private fun appearance(name: String, prefs: UiPrefs, dark: Boolean = false) {
        RuntimeEnvironment.setQualifiers("w390dp-h2400dp-xxhdpi")
        rule.setContent {
            FamTheme(prefs, systemDark = dark) {
                androidx.compose.foundation.layout.Box(
                    androidx.compose.ui.Modifier.background(org.famlogic.core.ui.Fam.colors.bg).padding(16.dp),
                ) { AppearanceCard(prefs, dark) {} }
            }
        }
        rule.waitForIdle()
        out.mkdirs()
        rule.onRoot().captureRoboImage(File(out, "$name.png").path)
    }

    @Test fun appearanceLight() = appearance("appearance-light-phone", UiPrefs())

    @Test fun appearanceDark() = appearance("appearance-dark-phone", UiPrefs(theme = "ocean", scheme = SchemePref.Dark), dark = true)

    @Test fun signInWithInvitation() = shot("sign-in-invitation-phone", phoneTall, ShellState(screen = Screen.SignIn, serverUrl = "https://family.example.com"))
    @Test fun inviteNew() = shot("invitation-new-phone", phoneTall, ShellState(screen = Screen.Invitation("t", "Lake cousins", Screen.SignIn), serverUrl = "https://family.example.com"))
    @Test fun inviteExisting() = shot("invitation-existing-phone", phoneTall, ShellState(screen = Screen.Invitation("t", "Lake cousins", Screen.SignIn, haveAccount = true), serverUrl = "https://family.example.com"))
    @Test fun inviteSignedIn() = shot("invitation-signed-in-phone", phoneTall, ShellState(screen = Screen.Invitation("t", "Lake cousins", Screen.Main(cedarMe), signedInAs = "mira"), serverUrl = "https://family.example.com"))
    @Test fun inviteBroken() = shot("invitation-broken-phone", phoneTall, ShellState(screen = Screen.SignIn, serverUrl = "https://family.example.com", error = "This invitation does not work. It may have been used, cancelled or have expired. Ask the person who invited you for a new one."))
}
