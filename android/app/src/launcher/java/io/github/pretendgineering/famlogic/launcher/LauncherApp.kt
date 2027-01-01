package io.github.pretendgineering.famlogic.launcher

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.unit.Density
import io.github.pretendgineering.famlogic.*

// What the Launcher shows: first start, pairing, the Home app, then the board.

@Composable
internal fun LauncherApp() {
    val context = LocalContext.current
    val prefs = remember { Prefs(context) }
    val config = remember { TvConfig(context) }
    var joined by remember { mutableStateOf(prefs.joined) }
    var finishing by remember { mutableStateOf(false) } // just joined: one more page before the board
    // FamLogic Launcher: first it asks what this device is for (suggesting from the device), then joins the family.
    var mode by remember { mutableStateOf(LauncherDevice.mode(context)) }
    CompositionLocalProvider(LocalTvEdges provides config.edges) {
        TvScale(config.edges) {
            val m = mode
            when {
                m == null -> ModePicker { LauncherDevice.setMode(context, it); mode = it }
                !joined -> JoinFamily(prefs, m, onChangeMode = { mode = null; LauncherDevice.clearMode(context) }) { finishing = true; joined = true }
                finishing -> FinishSetup(m) { finishing = false }
                else -> TvBoard(prefs, config)
            }
        }
    }
}

/** How far in from the screen's edges to draw (percent), for TVs that cut the edges off. */
internal val LocalTvEdges = compositionLocalOf { 0 }

/** Whether the screen is taller than it is wide (a tablet or display held or hung upright): the board stacks its panels. */
internal val LocalUpright = compositionLocalOf { false }

/**
 * Draws [content] as if the screen were 1024 × 576 dp (or 720 × 1024 when it's upright), stretched
 * or shrunk to fill it whatever its resolution or display-size setting, and [edges] percent in
 * from each side.
 */
@Composable
internal fun TvScale(edges: Int, content: @Composable () -> Unit) {
    BoxWithConstraints(Modifier.fillMaxSize().background(Color.Black)) {
        Box(Modifier.fillMaxSize().padding(horizontal = maxWidth * (edges / 100f), vertical = maxHeight * (edges / 100f))) {
            BoxWithConstraints(Modifier.fillMaxSize()) {
                val upright = constraints.maxHeight > constraints.maxWidth
                val scale = if (upright) minOf(constraints.maxWidth / 720f, constraints.maxHeight / 1024f)
                    else minOf(constraints.maxWidth / 1024f, constraints.maxHeight / 576f)
                CompositionLocalProvider(LocalDensity provides Density(scale, 1f), LocalUpright provides upright) { content() }
            }
        }
    }
}
