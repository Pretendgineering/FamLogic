package org.famlogic.feature.home

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.ui.Modifier
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.ManagedHomeBackend
import org.famlogic.core.home.ManagedHomeModel
import org.famlogic.core.home.MemberHome
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileItem
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiMode
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

class FakeManagedHome : ManagedHomeBackend {
    val log = mutableListOf<String>()
    var saved: MemberHome? = MemberHome(3, false, HomeGrid(4, 6, listOf(TileItem("c1", "clock", 2, 1, 0, 0))))
    override suspend fun members(groupId: String) = listOf("m-ada" to "Ada", "m-bo" to "Bo")
    override suspend fun home(groupId: String, membershipId: String, surface: Surface, mode: UiMode) = if (membershipId == "m-ada") saved else null
    override suspend fun save(groupId: String, membershipId: String, surface: Surface, mode: UiMode, baseVersion: Long, grid: HomeGrid, locked: Boolean): Long {
        log += "save $membershipId ${surface.id} ${mode.id} v$baseVersion locked=$locked ${grid.items.map { it.tile }}"
        return baseVersion + 1
    }
}

@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2400dp-xxhdpi")
class ManagedHomeTest {
    @get:Rule val rule = createComposeRule()

    private fun model(b: FakeManagedHome) = ManagedHomeModel({ b }, CoroutineScope(Dispatchers.Unconfined)).also { it.open("g1") }

    @Test fun `a group admin arranges a member's Home, locks it and saves for that person`() {
        val b = FakeManagedHome()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ManagedHomeCard(m) } } }
        rule.waitForIdle()
        rule.onNodeWithText("Clock, 2 by 1, column 1, row 1").assertExists()
        rule.onNodeWithText("Add 1 by 1", substring = true).assertExists()
        rule.onNodeWithText("This group").performClick()
        rule.onNodeWithText("Add 2 by 1").performClick()
        rule.onNodeWithContentDescription("Remove Clock").performClick()
        rule.onNodeWithContentDescription("Lock this Home so Ada cannot rearrange it").performClick()
        rule.onNodeWithText("Save this Home").performClick()
        rule.waitForIdle()
        assertEquals("save m-ada phone standard v3 locked=true [group.summary]", b.log.single())
        rule.onNodeWithText("Saved and locked. Ada cannot rearrange this Home.").assertExists()
    }

    @Test fun `a member with no saved Home shows the default and says so`() {
        val b = FakeManagedHome()
        val m = model(b)
        rule.setContent { FamTheme(UiPrefs()) { Column(Modifier.padding(16.dp)) { ManagedHomeCard(m) } } }
        rule.waitForIdle()
        rule.onNodeWithText("Bo", substring = false).performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Bo has not arranged this Home yet. You are looking at the default.").assertExists()
        assertTrue(m.state.value.grid.items.isNotEmpty())
    }
}
