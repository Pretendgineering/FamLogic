package org.famlogic.feature.shell

import androidx.compose.ui.test.assertIsSelected
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.home.HomeState
import org.famlogic.core.session.Screen
import org.famlogic.core.session.Section
import org.famlogic.core.session.ShellModel
import org.famlogic.core.session.ShellState
import org.famlogic.core.session.InMemoryDeviceSettings
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2000dp-xxhdpi")
class PartTabsTest {
    @get:Rule val rule = createComposeRule()

    private fun tab(text: String) = androidx.compose.ui.test.hasText(text) and androidx.compose.ui.test.SemanticsMatcher.expectValue(androidx.compose.ui.semantics.SemanticsProperties.Role, androidx.compose.ui.semantics.Role.Tab)

    private fun open(part: String, viewable: Set<String>, group: String = "g1") {
        val m = ShellModel(InMemoryDeviceSettings(), { FakeBackend() }, CoroutineScope(Dispatchers.Unconfined))
        m.openPart.value = part
        val state = ShellState(screen = Screen.Main(cedarMe), prefs = UiPrefs(), groups = cedarGroups, activeGroupId = group, section = Section.Groups, viewable = viewable)
        rule.setContent { FamTheme(state.prefs, systemDark = false) { ShellContent(state, HomeState.Loading, m, false) } }
        rule.waitForIdle()
    }

    @Test fun mealsRecipesAndPantryShareOnePageWithTabs() {
        open("Recipes", setOf("meals", "recipes", "pantry"))
        rule.onNodeWithText("Meals").assertExists()
        rule.onNode(tab("The week")).assertExists()
        rule.onNode(tab("Recipes")).assertIsSelected()
        rule.onNode(tab("On hand")).performClick(); rule.waitForIdle()
        rule.onNode(tab("On hand")).assertIsSelected()
    }

    @Test fun aTabForAPartThePersonCannotViewIsNotShown() {
        open("Meals", setOf("meals"), group = "g2")
        rule.onNode(tab("Recipes")).assertDoesNotExist()
        rule.onNode(tab("On hand")).assertDoesNotExist()
    }
}
