package org.famlogic.feature.tools

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.Tool
import org.famlogic.core.tools.NoToolsBackend
import org.famlogic.core.tools.ToolsBackend
import org.famlogic.core.tools.ToolsModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

class FakeTools : ToolsBackend by NoToolsBackend {
    var tools = listOf(Tool("timers", "Timers", "Countdowns for the whole family.", true, false, false), Tool("vault", "Vault", "Keep important papers.", false, false, false))
    val log = mutableListOf<String>()
    override suspend fun list(groupId: String) = tools
    override suspend fun setEnabled(groupId: String, toolId: String, on: Boolean) { log += "enable $toolId $on"; tools = tools.map { if (it.id == toolId) it.copy(enabled = on) else it } }
    override suspend fun setHidden(groupId: String, toolId: String, hidden: Boolean) { log += "hide $toolId $hidden"; tools = tools.map { if (it.id == toolId) it.copy(hidden = hidden) else it } }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h1600dp-xxhdpi")
class ToolsTest {
    @get:Rule val rule = createComposeRule()

    private fun show(b: FakeTools, admin: Boolean) {
        val m = ToolsModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1", admin) }
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ToolsCard(m) } } }
    }

    @Test fun `a group admin switches a tool on and its words change`() {
        val b = FakeTools()
        show(b, admin = true)
        rule.waitForIdle()
        rule.onNodeWithText("No tools are on yet.").assertExists()
        rule.onNodeWithText("Still being built.").assertExists()
        rule.onNodeWithText("Switch on Timers").performClick()
        rule.waitForIdle()
        assertEquals("enable timers true", b.log.last())
        rule.onNodeWithText("1 tool is on.").assertExists()
        rule.onNodeWithText("Switch off Timers").assertExists()
    }

    @Test fun `anyone can hide their own shortcut but only an admin sees the switch`() {
        val b = FakeTools()
        show(b, admin = false)
        rule.waitForIdle()
        rule.onNodeWithText("Switch on Timers").assertDoesNotExist()
        rule.onNodeWithText("Hide my Timers shortcut").performClick()
        rule.waitForIdle()
        assertEquals("hide timers true", b.log.last())
        rule.onNodeWithText("Show my Timers shortcut").assertExists()
    }
}
