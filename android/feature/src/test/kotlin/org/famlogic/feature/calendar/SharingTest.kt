package org.famlogic.feature.calendar

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.CalendarShareRule
import org.famlogic.core.calendar.Choice
import org.famlogic.core.calendar.ShareDraft
import org.famlogic.core.calendar.SharingModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.famlogic.feature.shell.FakeCalendar
import org.famlogic.feature.shell.cedarCalendars
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class SharingTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeCalendar, done: () -> Unit = {}) =
        SharingModel({ b }, CoroutineScope(Dispatchers.Unconfined), "g1", cedarCalendars[0], done)

    private fun show(m: SharingModel) = rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { SharingScreen(m) {} } } }

    @Test fun `rules round trip and a person's own choice replaces the one for everyone`() {
        val rules = listOf(
            CalendarShareRule("*", level = CalendarShareRule.Level.view),
            CalendarShareRule("m-2", noAccess = true),
            CalendarShareRule("m-3", level = CalendarShareRule.Level.edit),
        )
        val d = ShareDraft.of(rules)
        assertEquals(Choice.View, d.everyone)
        assertEquals("No access", d.effective("m-2"))
        assertEquals("Edit", d.effective("m-3"))
        assertEquals("View", d.effective("m-9"))
        assertEquals(rules, d.rules())
    }

    @Test fun `a custom rule is kept as it is`() {
        val custom = CalendarShareRule("m-2", custom = listOf(CalendarShareRule.Custom.view, CalendarShareRule.Custom.add_items))
        assertEquals(listOf(custom), ShareDraft.of(listOf(custom)).rules())
    }

    @Test fun `choosing levels and saving sends the rules`() {
        val b = FakeCalendar()
        var saved = false
        val m = model(b) { saved = true }
        show(m)
        rule.waitForIdle()
        rule.onNodeWithContentDescription("everyone: View").performClick()
        rule.onNodeWithContentDescription("Jonas: No access").performClick()
        rule.onNodeWithContentDescription("Ada: Contribute").performClick()
        rule.onNodeWithText("Save sharing").performClick()
        rule.waitForIdle()
        assertEquals(
            listOf(
                CalendarShareRule("*", level = CalendarShareRule.Level.view),
                CalendarShareRule("m-2", noAccess = true),
                CalendarShareRule("m-3", level = CalendarShareRule.Level.contribute),
            ),
            b.savedRules.single(),
        )
        assertEquals(true, saved)
        val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").also { it.mkdirs() }
        rule.onRoot().captureRoboImage(File(out, "sharing-phone.png").path)
    }
}
