package org.famlogic.feature.launcher

import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.remember
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.StrokeJoin
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.withTransform
import androidx.compose.ui.graphics.vector.PathParser
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import org.famlogic.core.launcher.DeviceKind
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamIcon
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Line icons on the 24 grid, in the same style as the rest of the app. */
private object SetupIcons {
    val phone = listOf("M7 3h10a2 2 0 0 1 2 2v14a2 2 0 0 1-2 2H7a2 2 0 0 1-2-2V5a2 2 0 0 1 2-2z", "M11 18h2")
    val bigText = listOf("M3 19l5-14 5 14", "M4.8 14h6.4", "M15 19l3-8 3 8", "M16 17h4")
    val child = listOf("M12 7m-3 0a3 3 0 1 0 6 0a3 3 0 1 0-6 0", "M6 21v-2a4 4 0 0 1 4-4h4a4 4 0 0 1 4 4v2")
    val tv = listOf("M4 6h16a1 1 0 0 1 1 1v9a1 1 0 0 1-1 1H4a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1z", "M8 21h8", "M12 17v4")
    fun of(k: DeviceKind) = when (k) {
        DeviceKind.Personal -> phone
        DeviceKind.Easy -> bigText
        DeviceKind.Kids -> child
        DeviceKind.Display -> tv
    }
}

/**
 * FamLogic's own mark: a house with a second house behind it at the upper right, see-through, white on the brand
 * purple. The same drawing as the app icon (tools/icons/generate.mjs), in its 64 by 64 box.
 */
@Composable
fun FamLogicMark(size: androidx.compose.ui.unit.Dp, modifier: Modifier = Modifier) {
    val front = remember { PathParser().parsePathString("M11 34L27 20L43 34M15 31V50H39V31").toPath() }
    val back = remember { PathParser().parsePathString("M21 26L37 12L53 26M25 23V42H49V23").toPath() }
    val join = remember { PathParser().parsePathString("M27 20L37 12M15 50L25 42M39 50L49 42M43 34L53 26M11 34L21 26").toPath() }
    Canvas(modifier.size(size).semantics { contentDescription = "FamLogic" }) {
        val k = this.size.width / 64f
        drawCircle(Color(0xFF6F5AA8))
        withTransform({ scale(k, k, pivot = Offset.Zero) }) {
            fun line(p: androidx.compose.ui.graphics.Path, w: Float, a: Float) =
                drawPath(p, Color.White.copy(alpha = a), style = Stroke(w, cap = StrokeCap.Round, join = StrokeJoin.Round))
            line(join, 1.4f, 0.6f)
            line(back, 2f, 0.7f)
            line(front, 2.6f, 1f)
        }
    }
}

/**
 * The frame every setup step sits in: the theme's own background, the FamLogic name with a small house, a
 * "Step n of m" line, and the step in the middle, never stretched across a wide tablet.
 */
@Composable
fun SetupFrame(step: Int, of: Int, modifier: Modifier = Modifier, maxWidth: Int = 640, content: @Composable () -> Unit) {
    Box(modifier.fillMaxSize().background(Fam.colors.bg), contentAlignment = Alignment.TopCenter) {
        Column(
            Modifier.widthIn(max = maxWidth.dp).fillMaxWidth().verticalScroll(rememberScrollState()).padding(Fam.space(4)),
            verticalArrangement = Arrangement.spacedBy(Fam.space(3)),
        ) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamLogicMark(40.dp)
                FamText("FamLogic", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
            }
            FamText("Step $step of $of", style = FamTextStyle.Hint, color = Fam.colors.muted)
            content()
        }
    }
}

/**
 * The first thing on a new device: what is it? One tap on a whole card. Two cards across on a wide screen.
 * The answer can be changed later from the top of Groups, "This device". Nothing is stored on the server and
 * nothing is restricted by it.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SetUpDevice(onChoose: (DeviceKind) -> Unit, modifier: Modifier = Modifier, step: Int = 1, of: Int = 3) {
    SetupFrame(step, of, modifier, maxWidth = 960) {
        FamText("What is this device?", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        BoxWithConstraints(Modifier.fillMaxWidth()) {
            val wide = maxWidth >= 600.dp
            FlowRow(
                Modifier.fillMaxWidth(),
                horizontalArrangement = Arrangement.spacedBy(Fam.space(3)),
                verticalArrangement = Arrangement.spacedBy(Fam.space(3)),
                maxItemsInEachRow = if (wide) 2 else 1,
            ) {
                DeviceKind.entries.forEach { k ->
                    KindCard(k, { onChoose(k) }, Modifier.weight(1f))
                }
            }
        }
        FamText("You can change this later. Open Groups and look for This device at the top.", style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}

/** A whole card is the button: a big picture, a title and one line. */
@Composable
private fun KindCard(k: DeviceKind, onClick: () -> Unit, modifier: Modifier = Modifier) {
    FamCard(modifier.clickable(role = Role.Button, onClickLabel = k.title, onClick = onClick)) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(4))) {
            FamIcon(SetupIcons.of(k), size = 56.dp, color = Fam.colors.accent)
            Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
                FamText(k.title, style = FamTextStyle.Card)
                FamText(k.words, style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
        }
    }
}

/** Offered once: making FamLogic the Home app, which Android only lets the person do themselves. */
@Composable
fun HomeAppStep(onChoose: () -> Unit, onLater: () -> Unit, modifier: Modifier = Modifier, step: Int = 3, of: Int = 3) {
    SetupFrame(step, of, modifier) {
        FamCard(title = "Make FamLogic your Home app") {
            FamText("Then the Home button on this device opens FamLogic. Android asks you to confirm, and you can pick another Home app at any time.")
            FamText("To change it later, open Groups, the first page in Settings, and look for This device at the top.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            FamButton("Choose the Home app", onChoose)
            FamButton("Not now", onLater, kind = ButtonKind.Secondary)
        }
    }
}

/**
 * After a grown-up adds a child's tablet: the grown-up is signed out of it, so the child signs in as themselves.
 * It will not go on until the server has ended the sign-in. Without a connection it says so and waits.
 */
@Composable
fun FinishHandOver(busy: Boolean, error: String, onRetry: () -> Unit, onHere: () -> Unit, modifier: Modifier = Modifier) {
    SetupFrame(3, 4, modifier) {
        FamCard(title = "Handing the tablet over") {
            FamText(if (busy) "Signing you out of this tablet." else "This tablet is added. You are signed in here, and the child must not be left in your account.")
            if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
            if (!busy) {
                FamButton("Sign out and hand it over", onRetry)
                FamText("If there is no connection you can sign out on this tablet only. Your sign-in then stays active on the server until it expires; end it from My devices on another device.", style = FamTextStyle.Hint, color = Fam.colors.muted)
                if (error.isNotEmpty()) FamButton("Sign out on this tablet only", onHere, kind = ButtonKind.Secondary)
            }
        }
    }
}

/** What the launcher tells Settings about this device, so Settings can show it and offer the changes. */
class ThisDevice(
    val kind: DeviceKind?,
    val isHomeApp: Boolean,
    val onChangeKind: () -> Unit,
    val onHomeSettings: () -> Unit,
)

/** Set by the launcher only; the phone app has no Home screen of its own to set up, so it shows nothing there. */
val LocalThisDevice = staticCompositionLocalOf<ThisDevice?> { null }

/** At the top of Groups: what this device is, and the two ways back. */
@Composable
fun ThisDeviceCard(d: ThisDevice) {
    FamCard(title = "This device") {
        FamText(d.kind?.let { "Set up as: ${it.title}." } ?: "Not set up yet.")
        FamText(if (d.isHomeApp) "FamLogic is your Home app." else "FamLogic is not your Home app. The Home button opens another one.")
        FamButton("Choose the Home app", d.onHomeSettings, kind = ButtonKind.Secondary)
        FamButton("Change what this device is", d.onChangeKind, kind = ButtonKind.Secondary)
        FamText("Changing it asks again after you confirm. A child's tablet leaves its list of rules until it is picked again.", style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}
