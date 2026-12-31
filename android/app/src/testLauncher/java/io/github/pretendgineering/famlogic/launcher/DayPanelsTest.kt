package io.github.pretendgineering.famlogic.launcher

import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.ui.Modifier
import androidx.compose.ui.geometry.Rect
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import org.json.JSONObject
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** The board's panels: side by side on a wide screen, stacked on an upright one. A made-up family. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class DayPanelsTest {
    @get:Rule val rule = createComposeRule()

    private fun titles(vararg names: String): List<Rect> {
        val board = JSONObject("""{"routines":{},"chores":{},"lists":{}}""")
        rule.setContent { TvScale(0) { DayPanels(board, kidsHome = false, emptyMap(), CREAM_LOOK, Modifier.fillMaxSize()) {} } }
        return names.map { rule.onNodeWithText(it).fetchSemanticsNode().boundsInRoot }
    }

    @Config(qualifiers = "w1280dp-h800dp")
    @Test fun wide() {
        val (a, b) = titles("Routines", "Chores")
        assertEquals(a.top, b.top, 1f)
        assertTrue(b.left > a.right)
    }

    @Config(qualifiers = "w800dp-h1280dp")
    @Test fun upright() {
        val (a, b) = titles("Routines", "Chores")
        assertEquals(a.left, b.left, 1f)
        assertTrue(b.top > a.bottom)
    }
}
