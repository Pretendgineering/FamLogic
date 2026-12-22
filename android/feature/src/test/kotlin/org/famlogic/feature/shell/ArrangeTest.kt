package org.famlogic.feature.shell

import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.input.key.Key
import androidx.compose.ui.semantics.SemanticsActions
import androidx.compose.ui.semantics.getOrNull
import androidx.compose.ui.test.ExperimentalTestApi
import androidx.compose.ui.test.hasClickAction
import androidx.compose.ui.test.hasText
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithTag
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import androidx.compose.ui.test.performTextReplacement
import androidx.compose.ui.test.performKeyInput
import androidx.compose.ui.test.performMouseInput
import androidx.compose.ui.test.performScrollTo
import androidx.compose.ui.test.performSemanticsAction
import androidx.compose.ui.test.performTouchInput
import androidx.compose.ui.test.pressKey
import androidx.compose.ui.test.down
import androidx.compose.ui.test.moveBy
import androidx.compose.ui.test.up
import androidx.compose.ui.test.center
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.home.HomeGrid
import org.famlogic.core.home.TileItem
import org.famlogic.core.session.InMemoryDeviceSettings
import org.famlogic.core.session.SavedHome
import org.famlogic.core.session.ShellModel
import org.famlogic.core.session.StartState
import org.famlogic.core.session.Starter
import org.famlogic.core.session.StarterOffer
import org.famlogic.core.session.StarterTile
import org.famlogic.feature.home.LocalNow
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** Arranging Home the way a person does: hold and drag by touch, drag with a mouse, keyboard, screen reader actions. */
@OptIn(ExperimentalTestApi::class)
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w390dp-h2000dp-xxhdpi")
class ArrangeTest {
    @get:Rule val rule = createComposeRule()
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots")

    private val grid = HomeGrid(4, 6, listOf(TileItem("a", "clock", 2, 1, 0, 0), TileItem("b", "group.summary", 2, 1, 2, 0)))

    private fun start(backend: FakeBackend): ShellModel {
        val m = ShellModel(InMemoryDeviceSettings("https://family.example.com"), { backend }, CoroutineScope(Dispatchers.Unconfined), homeSaveDelayMs = 0)
        rule.setContent { CompositionLocalProvider(LocalNow provides fixedNow) { ShellRoot(m, systemDark = false) } }
        m.start()
        rule.waitForIdle()
        return m
    }

    private fun backend() = FakeBackend(start = StartState.SignedIn(cedarMe), saved = SavedHome(1, false, grid))
    private fun arrange() { rule.onNodeWithText("Arrange").performScrollTo().performClick(); rule.waitForIdle() }
    private fun shot(name: String) { out.mkdirs(); rule.onRoot().captureRoboImage(File(out, "$name.png").path) }

    private fun item(m: ShellModel, id: String) = (m.homeState.value as org.famlogic.core.home.HomeState.Ready).grid.items.first { it.id == id }

    @Test fun arrangeShowsTheControlsAndDoneLeaves() {
        start(backend())
        arrange()
        rule.onNodeWithText("Compact").assertExists()
        rule.onNodeWithText("Done").assertExists()
        shot("home-arranging-phone")
        rule.onNodeWithText("Done").performClick()
        rule.onNodeWithText("Arrange").assertExists()
    }

    @Test fun holdAndDragByTouchMovesATileAndSaves() {
        val b = backend()
        val m = start(b)
        arrange()
        val tile = rule.onNodeWithTag("tile-a")
        val rowPx = tile.fetchSemanticsNode().size.height.toFloat()
        tile.performTouchInput { down(Offset(width / 2f, 60f)) }   // on the label, not on Remove
        rule.mainClock.advanceTimeBy(700)   // a short hold starts the drag
        org.robolectric.shadows.ShadowLooper.idleMainLooper(700, java.util.concurrent.TimeUnit.MILLISECONDS)
        rule.waitForIdle()
        tile.performTouchInput { moveBy(Offset(0f, rowPx * 1.1f), delayMillis = 100) }
        rule.waitForIdle()
        shot("home-arranging-dragging-phone")
        tile.performTouchInput { up() }
        rule.waitForIdle()
        assertEquals(1, item(m, "a").row)
        assertEquals(1, b.saves.size)
    }

    @Test fun aQuickSwipeDoesNotStartADrag() {
        val b = backend()
        val m = start(b)
        arrange()
        val tile = rule.onNodeWithTag("tile-a")
        val rowPx = tile.fetchSemanticsNode().size.height.toFloat()
        tile.performTouchInput { down(center); moveBy(Offset(0f, rowPx * 1.1f), delayMillis = 30); up() }
        rule.waitForIdle()
        assertEquals(0, item(m, "a").row)
        assertTrue(b.saves.isEmpty())
    }

    @Test fun dragWithAMouseNeedsNoHold() {
        val b = backend()
        val m = start(b)
        arrange()
        val tile = rule.onNodeWithTag("tile-a")
        val rowPx = tile.fetchSemanticsNode().size.height.toFloat()
        tile.performMouseInput { moveTo(Offset(width / 2f, 60f)); press(); moveBy(Offset(0f, rowPx * 1.1f), delayMillis = 50); release() }
        rule.waitForIdle()
        assertEquals(1, item(m, "a").row)
    }

    @Test fun altAndArrowKeysMoveATile() {
        val m = start(backend())
        arrange()
        val tile = rule.onNodeWithTag("tile-a")
        tile.performSemanticsAction(SemanticsActions.RequestFocus)
        tile.performKeyInput { keyDown(Key.AltLeft); pressKey(Key.DirectionDown); keyUp(Key.AltLeft) }
        rule.waitForIdle()
        assertEquals(1, item(m, "a").row)
    }

    @Test fun screenReaderActionsMoveAndRemove() {
        val m = start(backend())
        arrange()
        val actions = rule.onNodeWithTag("tile-a").fetchSemanticsNode().config.getOrNull(SemanticsActions.CustomActions)!!
        assertEquals(listOf("Move left", "Move right", "Move up", "Move down", "Remove"), actions.map { it.label })
        rule.runOnUiThread { actions.first { it.label == "Move down" }.action() }
        rule.waitForIdle()
        assertEquals(1, item(m, "a").row)
        rule.runOnUiThread { rule.onNodeWithTag("tile-a").fetchSemanticsNode().config.getOrNull(SemanticsActions.CustomActions)!!.first { it.label == "Remove" }.action() }
        rule.waitForIdle()
        assertEquals(1, (m.homeState.value as org.famlogic.core.home.HomeState.Ready).grid.items.size)
    }

    @Test fun addingATileAndUndo() {
        val m = start(backend())
        arrange()
        rule.onNodeWithText("Add a tile").performScrollTo().performClick()
        rule.onNodeWithContentDescription("Add Clock, 1 by 1: The time").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals(3, (m.homeState.value as org.famlogic.core.home.HomeState.Ready).grid.items.size)
        rule.onNodeWithText("Undo").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals(2, (m.homeState.value as org.famlogic.core.home.HomeState.Ready).grid.items.size)
    }

    @Test fun starterPickerPreviewsAndUses() {
        val offer = StarterOffer("minimal", listOf(
            Starter("family", "Family overview", listOf(StarterTile("clock", "2x1"), StarterTile("group.summary", "2x1"))),
            Starter("minimal", "Minimal", listOf(StarterTile("clock", "2x1"))),
            Starter("blank", "Blank", emptyList()),
        ))
        val b = FakeBackend(start = StartState.SignedIn(cedarMe), saved = null, offer = offer)
        val m = start(b)
        rule.onNodeWithText("Start from").assertExists()
        shot("home-starter-picker-phone")
        rule.onNodeWithText("Family overview").performScrollTo().performClick()
        rule.onNodeWithText("Use this layout").performScrollTo().performClick()
        rule.waitForIdle()
        assertEquals(2, (m.homeState.value as org.famlogic.core.home.HomeState.Ready).grid.items.size)
        assertEquals(1, b.saves.size)
        rule.onNodeWithText("Start from").assertDoesNotExist()
    }

    @Test fun pagesCanBeNamedAndShowTheirNames() {
        val m = start(backend())
        arrange()
        rule.onNodeWithContentDescription("Name for page 1").performScrollTo().performTextReplacement("Mornings")
        rule.waitForIdle()
        assertEquals(listOf("Mornings"), (m.homeState.value as org.famlogic.core.home.HomeState.Ready).grid.pageNames)
        rule.onNodeWithContentDescription("Name for page 1").performTextReplacement("")
        rule.waitForIdle()
        assertEquals(emptyList<String>(), (m.homeState.value as org.famlogic.core.home.HomeState.Ready).grid.pageNames)
    }
}
