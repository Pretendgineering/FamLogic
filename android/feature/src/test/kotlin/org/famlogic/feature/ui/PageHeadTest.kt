package org.famlogic.feature.ui

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.mutableStateOf
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import org.famlogic.core.ui.CornerAdd
import org.famlogic.core.ui.FamCornerAdd
import org.famlogic.core.ui.FamPageHead
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.LocalCornerAdd
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h800dp-xxhdpi")
class PageHeadTest {
    @get:Rule val rule = createComposeRule()

    @Test fun theTopBarShowsTitleHintAndABackButtonThatSaysWhereItGoes() {
        var back = 0
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { FamPageHead("Family Feed", "Cedar family", onBack = { back++ }, backLabel = "Back to Home") } }
        rule.onNodeWithText("Family Feed").assertExists()
        rule.onNodeWithText("Cedar family").assertExists()
        rule.onNodeWithContentDescription("Back to Home").performClick()
        assertEquals(1, back)
    }

    @Test fun theCornerButtonLivesOnlyWhileTheScreenIsShownAndWorksWhenNothingHostsIt() {
        val host = mutableStateOf<CornerAdd?>(null)
        val shown = mutableStateOf(true)
        var added = 0
        rule.setContent {
            FamTheme(UiPrefs(), systemDark = false) {
                CompositionLocalProvider(LocalCornerAdd provides host) { if (shown.value) FamCornerAdd("Add event") { added++ } }
            }
        }
        rule.waitForIdle()
        assertEquals("Add event", host.value?.label)
        host.value?.onClick?.invoke()
        assertEquals(1, added)
        shown.value = false
        rule.waitForIdle()
        assertNull(host.value)
    }

    @Test fun withoutAHostTheButtonIsDrawnWhereItIs() {
        var added = 0
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { FamCornerAdd("Add event") { added++ } } }
        rule.onNodeWithContentDescription("Add event").performClick()
        assertEquals(1, added)
    }
}
