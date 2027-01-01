package io.github.pretendgineering.famlogic.launcher

import android.content.Intent
import android.speech.RecognizerIntent
import android.view.KeyEvent
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.core.FastOutSlowInEasing
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.tween
import androidx.compose.foundation.ExperimentalFoundationApi
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.combinedClickable
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.BringIntoViewSpec
import androidx.compose.foundation.gestures.LocalBringIntoViewSpec
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.LazyListScope
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Mic
import androidx.compose.material3.Icon
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.CompositionLocalProvider
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawWithContent
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.focus.onFocusChanged
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.graphics.lerp
import androidx.compose.ui.graphics.vector.ImageVector
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.layout.boundsInRoot
import androidx.compose.ui.layout.layout
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.offset
import androidx.compose.ui.unit.sp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

// Shared controls, for a remote, keys or touch.

/** Typing or saying a few words on the TV (the remote's microphone, or the TV's keyboard). */
@Composable
internal fun TvTextEntry(title: String, look: Look, onDone: (String) -> Unit) {
    var text by remember { mutableStateOf("") }
    val listen = rememberLauncherForActivityResult(ActivityResultContracts.StartActivityForResult()) { res ->
        res.data?.getStringArrayListExtra(RecognizerIntent.EXTRA_RESULTS)?.firstOrNull()?.let { text = it }
    }
    val speak = remember { FocusRequester() }
    Overlay({ onDone("") }) {
        Box(Modifier.fillMaxSize().background(Color(0x99000000)), contentAlignment = Alignment.Center) {
            Column(Modifier.widthIn(min = 420.dp, max = 640.dp).clip(RoundedCornerShape(28.dp)).background(look.bg).padding(24.dp), verticalArrangement = Arrangement.spacedBy(14.dp)) {
                Text(title, color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 26.sp)
                OutlinedTextField(text, { text = it.take(200) }, modifier = Modifier.fillMaxWidth(), singleLine = false, colors = fieldColors(look))
                Row(horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                    TvButton("Speak", look, Modifier.focusRequester(speak), icon = Icons.Filled.Mic) {
                        runCatching {
                            listen.launch(Intent(RecognizerIntent.ACTION_RECOGNIZE_SPEECH).putExtra(RecognizerIntent.EXTRA_LANGUAGE_MODEL, RecognizerIntent.LANGUAGE_MODEL_FREE_FORM))
                        }
                    }
                    TvButton("Add", look, enabled = text.isNotBlank()) { onDone(text) }
                    TvButton("Cancel", look) { onDone("") }
                }
            }
        }
    }
    FocusWhenReady(speak, title)
}

/**
 * Scroll only as far as needed to show what's selected (the TV's own default keeps the
 * selection at a fixed point, which made the app grid hop up and down moving sideways).
 */
@OptIn(ExperimentalFoundationApi::class)
private class CalmScrollSpec(private val margin: Float) : BringIntoViewSpec {
    // A clear margin above and below the selected row, so its glow and the TV's overscan
    // never cut it off at the top or bottom of the screen.
    override fun calculateScrollDistance(offset: Float, size: Float, containerSize: Float): Float {
        val m = minOf(margin, ((containerSize - size) / 2f).coerceAtLeast(0f))
        return when {
            offset >= m && offset + size <= containerSize - m -> 0f
            offset < m || size > containerSize -> offset - m
            else -> offset + size - (containerSize - m)
        }
    }
}

internal val CalmScroll: BringIntoViewSpec
    @Composable get() {
        val px = with(LocalDensity.current) { 56.dp.toPx() }
        return remember(px) { CalmScrollSpec(px) }
    }

/**
 * How the remote's selection shows: the focused thing eases up a little in size and gets an
 * accent ring and tint (or, with [fill], fills with the accent). Drawn and scaled in the draw
 * phase, so moving the selection animates smoothly without redrawing the board.
 */
internal fun Modifier.tvFocus(look: Look, base: Color, radius: Dp, grow: Float = 1.06f, fill: Boolean = false, ring: Color = look.accent, onFocus: (Boolean) -> Unit = {}): Modifier = composed {
    var focused by remember { mutableStateOf(false) }
    var box by remember { mutableStateOf(androidx.compose.ui.geometry.Rect.Zero) }
    val t by animateFloatAsState(if (focused) 1f else 0f, tween(200, easing = FastOutSlowInEasing), label = "focus")
    this
        .onGloballyPositioned { box = it.boundsInRoot() }
        .onFocusChanged {
            if (focused != it.isFocused) { focused = it.isFocused; onFocus(it.isFocused) }
            // Steward glances at whatever the remote lands on.
            if (it.isFocused && !box.isEmpty) { StewardEye.touch = box.center; StewardEye.touchSeq++ }
        }
        .graphicsLayer { val k = 1f + (grow - 1f) * t; scaleX = k; scaleY = k }
        .drawWithContent {
            val r = radius.toPx()
            drawRoundRect(if (fill) lerp(base, look.accent, t) else lerp(base, look.accent, .34f * t), cornerRadius = CornerRadius(r))
            drawContent()
            if (t > 0f) {
                // A soft halo outside, then a solid ring: easy to see from across the room.
                val h = 9.dp.toPx()
                drawRoundRect(ring.copy(alpha = .28f * t), topLeft = Offset(-h / 2, -h / 2), size = Size(size.width + h, size.height + h),
                    cornerRadius = CornerRadius(r + h / 2), style = Stroke(h))
                val w = 5.dp.toPx()
                drawRoundRect(ring.copy(alpha = t), topLeft = Offset(w / 2, w / 2), size = Size(size.width - w, size.height - w),
                    cornerRadius = CornerRadius((r - w / 2).coerceAtLeast(0f)), style = Stroke(w))
            }
        }
        // What's inside (and the system's own press and focus overlay) keeps to the same rounded shape.
        .clip(RoundedCornerShape(radius))
}

/** A button for the remote: outlined, filling with the accent when selected. */
@Composable
internal fun TvButton(text: String, look: Look, modifier: Modifier = Modifier, icon: ImageVector? = null, enabled: Boolean = true, selected: Boolean = false, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val ink = when { !enabled -> look.soft.copy(alpha = .45f); focused -> look.onAccent; selected -> look.accent; else -> look.ink }
    val shape = RoundedCornerShape(24.dp)
    Row(
        modifier.tvFocus(look, look.bg, 24.dp, fill = true) { focused = it }
            .border(if (selected) 2.5.dp else 1.5.dp, when { selected -> look.accent; enabled -> look.soft.copy(alpha = .5f); else -> look.soft.copy(alpha = .2f) }, shape)
            .clickable(enabled = enabled, onClick = onClick).padding(horizontal = 20.dp, vertical = 9.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) { Icon(icon, null, tint = if (focused) look.onAccent else look.accent, modifier = Modifier.size(20.dp)); Spacer(Modifier.width(8.dp)) }
        Text(text, color = ink, fontSize = 17.sp, maxLines = 1)
    }
}

/** A small menu over everything (an app's options, a button's job): the first choice is selected. */
@Composable
internal fun TvMenu(title: String, options: List<Pair<String, () -> Unit>>, look: Look, onDismiss: () -> Unit) {
    val focus = remember { FocusRequester() }
    // The menu opens while OK is still held (that's how it was asked for): ignore OK until the
    // remote lets go and presses it again, so the held press doesn't pick the first choice.
    var armed by remember { mutableStateOf(false) }
    Overlay(onDismiss) {
        Box(Modifier.fillMaxSize().background(Color(0x99000000)).onPreviewKeyEvent { e ->
            val k = e.nativeKeyEvent
            val ok = k.keyCode == KeyEvent.KEYCODE_DPAD_CENTER || k.keyCode == KeyEvent.KEYCODE_ENTER || k.keyCode == KeyEvent.KEYCODE_NUMPAD_ENTER
            if (ok && k.action == KeyEvent.ACTION_DOWN && k.repeatCount == 0) armed = true
            ok && !armed
        }, contentAlignment = Alignment.Center) {
            // A long menu (a list of apps) uses most of the screen's height and a wider box, so it
            // isn't a small strip to scroll through.
            BoxWithConstraints(Modifier.fillMaxSize().padding(vertical = 24.dp), contentAlignment = Alignment.Center) {
            val long = options.size > 7
            val listMax = (maxHeight - 110.dp).coerceAtLeast(240.dp)
            Column(Modifier.widthIn(min = 360.dp, max = if (long) 720.dp else 520.dp).clip(RoundedCornerShape(28.dp)).background(look.bg).padding(24.dp)) {
                Text(title, color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 26.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
                Spacer(Modifier.height(12.dp))
                LazyColumn(Modifier.heightIn(max = listMax), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(6.dp)) {
                    itemsIndexed(options) { i, (label, act) ->
                        MenuRow(label, look, if (i == 0) Modifier.focusRequester(focus) else Modifier) { act(); onDismiss() }
                    }
                }
            }
            }
        }
    }
    FocusWhenReady(focus, title)
}

@Composable
internal fun MenuRow(label: String, look: Look, modifier: Modifier = Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Box(modifier.fillMaxWidth().tvFocus(look, look.card, 16.dp, grow = 1.03f, fill = true) { focused = it }.clickable(onClick = onClick).padding(horizontal = 18.dp, vertical = 12.dp)) {
        Text(label, color = if (focused) look.onAccent else look.ink, fontSize = 18.sp)
    }
}

/** A full-screen window over the board, so the remote stays on its buttons. */
@Composable
internal fun Overlay(onBack: () -> Unit, content: @Composable () -> Unit) {
    val edges = LocalTvEdges.current
    Dialog(onDismissRequest = onBack, properties = DialogProperties(usePlatformDefaultWidth = false, decorFitsSystemWindows = false, dismissOnClickOutside = false)) {
        // The window inherits the board's scale; only the margin for the TV's edges is added here.
        Box(Modifier.fillMaxSize().edgeInset(edges)) { content() }
    }
}

/** Draws [percent] percent in from each edge (for TVs that cut the edges off). */
private fun Modifier.edgeInset(percent: Int) = layout { m, c ->
    val dx = (c.maxWidth * percent / 100f).toInt()
    val dy = (c.maxHeight * percent / 100f).toInt()
    val p = m.measure(c.offset(-2 * dx, -2 * dy))
    layout(c.maxWidth, c.maxHeight) { p.place(dx, dy) }
}

/** Focus a button once it's on screen (the first try can come before it's attached). */
@Composable
internal fun FocusWhenReady(focus: FocusRequester, key: Any) {
    LaunchedEffect(key) {
        repeat(20) {
            delay(100)
            if (runCatching { focus.requestFocus() }.isSuccess) return@LaunchedEffect
        }
    }
}

@Composable
internal fun ViewFrame(title: String, look: Look, onBack: () -> Unit, start: FocusRequester? = null, bleed: Boolean = false, content: @Composable () -> Unit) {
    val focus = remember { FocusRequester() }
    Overlay(onBack) {
        // With [bleed], a scrolling list runs on to the screen's bottom edge (it adds its own
        // space at the end) instead of stopping short above a strip of background.
        Column(Modifier.fillMaxSize().background(look.bg).padding(start = 48.dp, end = 48.dp, top = 28.dp, bottom = if (bleed) 0.dp else 28.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(title, Modifier.weight(1f), color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 34.sp)
                TvButton("Back", look, Modifier.focusRequester(focus), onClick = onBack)
            }
            Spacer(Modifier.height(16.dp))
            Box(Modifier.weight(1f).fillMaxWidth()) { content() }
        }
    }
    // The selection starts on the view's own content when it has some (the first app), else on Back.
    FocusWhenReady(start ?: focus, title)
}

/** A long list, moved through with the remote (each entry takes focus, so it scrolls). */
@Composable
internal fun ListView(title: String, look: Look, onBack: () -> Unit, content: @Composable () -> Unit) {
    ViewFrame(title, look, onBack) {
        Box(Modifier.fillMaxHeight().widthIn(max = 900.dp).fillMaxWidth().clip(RoundedCornerShape(28.dp)).background(look.card).padding(24.dp)) {
            LazyColumn { item { Column(Modifier.focusable()) { content() } } }
        }
    }
}

@Composable
internal fun SettingRow(title: String, sub: String, look: Look, icon: ImageVector? = null, action: @Composable () -> Unit) {
    Row(Modifier.fillMaxWidth().clip(RoundedCornerShape(18.dp)).background(look.card).padding(horizontal = 18.dp, vertical = 10.dp), verticalAlignment = Alignment.CenterVertically) {
        if (icon != null) Icon(icon, null, tint = look.accent, modifier = Modifier.padding(end = 12.dp).size(22.dp))
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(title, color = look.ink, fontSize = 18.sp)
            if (sub.isNotEmpty()) Text(sub, color = look.soft, fontSize = 14.sp)
        }
        action()
    }
}

/** A settings row that opens a popup of its own. */
@Composable
internal fun OpenRow(title: String, sub: String, look: Look, icon: ImageVector? = null, enabled: Boolean = true, modifier: Modifier = Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.02f, fill = true) { focused = it }.clickable(enabled = enabled, onClick = onClick).padding(horizontal = 18.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        val ink = if (focused) look.onAccent else if (enabled) look.ink else look.soft
        if (icon != null) Icon(icon, null, tint = if (focused) look.onAccent else look.accent, modifier = Modifier.padding(end = 12.dp).size(22.dp))
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(title, color = ink, fontSize = 18.sp)
            if (sub.isNotEmpty()) Text(sub, color = if (focused) look.onAccent.copy(alpha = .8f) else look.soft, fontSize = 14.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
        }
        Text("›", color = ink, fontSize = 26.sp)
    }
}

/** A popup over Settings: a title and a list, with the first entry selected. */
@Composable
@OptIn(ExperimentalFoundationApi::class)
internal fun TvSheet(title: String, look: Look, onDismiss: () -> Unit, content: LazyListScope.(first: FocusRequester) -> Unit) {
    val first = remember { FocusRequester() }
    Overlay(onDismiss) {
        Box(Modifier.fillMaxSize().background(Color(0xB3000000)), contentAlignment = Alignment.Center) {
            Column(Modifier.widthIn(min = 480.dp, max = 760.dp).fillMaxHeight(.86f).clip(RoundedCornerShape(28.dp)).background(look.bg).padding(24.dp)) {
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Text(title, Modifier.weight(1f), color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 28.sp)
                    TvButton("Done", look, onClick = onDismiss)
                }
                Spacer(Modifier.height(12.dp))
                CompositionLocalProvider(LocalBringIntoViewSpec provides CalmScroll) {
                    LazyColumn(Modifier.fillMaxWidth().weight(1f), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(6.dp)) { content(first) }
                }
            }
        }
    }
    FocusWhenReady(first, title)
}

@Composable
internal fun SwitchRow(title: String, sub: String, on: Boolean, enabled: Boolean, look: Look, icon: ImageVector? = null, modifier: Modifier = Modifier, onToggle: () -> Unit) {
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.02f).clickable(enabled = enabled, onClick = onToggle).padding(horizontal = 18.dp, vertical = 10.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        if (icon != null) Icon(icon, null, tint = look.accent, modifier = Modifier.padding(end = 12.dp).size(22.dp))
        Column(Modifier.weight(1f).padding(end = 12.dp)) {
            Text(title, color = if (enabled) look.ink else look.soft, fontSize = 18.sp)
            if (sub.isNotEmpty()) Text(sub, color = look.soft, fontSize = 14.sp)
        }
        Switch(on, null, enabled = enabled, colors = accentSwitch())
    }
}

@Composable
internal fun Stepper(look: Look, canLess: Boolean, canMore: Boolean, less: () -> Unit, more: () -> Unit) {
    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
        TvButton("Less", look, enabled = canLess, onClick = less)
        TvButton("More", look, enabled = canMore, onClick = more)
    }
}

/**
 * Pressing OK opens; holding OK (the remote repeats the key) opens the menu instead. Handled
 * here from the key itself, so it works the same on every remote; touch and mice still work.
 */
@OptIn(ExperimentalFoundationApi::class)
internal fun Modifier.tvClickable(onClick: () -> Unit, onLongClick: () -> Unit): Modifier = composed {
    var held by remember { mutableStateOf(false) }
    onPreviewKeyEvent { e ->
        val k = e.nativeKeyEvent
        if (k.keyCode != KeyEvent.KEYCODE_DPAD_CENTER && k.keyCode != KeyEvent.KEYCODE_ENTER && k.keyCode != KeyEvent.KEYCODE_NUMPAD_ENTER) return@onPreviewKeyEvent false
        when (k.action) {
            KeyEvent.ACTION_DOWN -> {
                if (k.repeatCount == 0) held = false
                else if (!held) { held = true; onLongClick() }
                true
            }
            KeyEvent.ACTION_UP -> { if (!held) onClick(); held = false; true }
            else -> false
        }
    }.combinedClickable(onClick = onClick, onLongClick = onLongClick)
}
