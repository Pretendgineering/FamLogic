package io.github.pretendgineering.famlogic

import android.Manifest
import android.content.pm.PackageManager
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.RepeatMode
import androidx.compose.animation.core.VectorConverter
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.animateFloatAsState
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.scaleIn
import androidx.compose.animation.scaleOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.gestures.detectTapGestures
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.composed
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.drawBehind
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.TransformOrigin
import androidx.compose.ui.graphics.drawscope.DrawScope
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.hapticfeedback.HapticFeedbackType
import androidx.compose.ui.input.pointer.PointerEventPass
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.onGloballyPositioned
import androidx.compose.ui.layout.positionInRoot
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalDensity
import androidx.compose.ui.platform.LocalHapticFeedback
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.onClick
import androidx.compose.ui.semantics.onLongClick
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.core.content.ContextCompat
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlin.math.cos
import kotlin.math.hypot
import kotlin.math.min
import kotlin.math.sin
import kotlin.random.Random

/**
 * Steward's face: one round eye in the corner button. It idly looks around, glances at wherever the
 * screen is touched, and listens, thinks and answers right there: hold the button to talk, let go to send,
 * and the answer comes up in a small speech bubble. A tap still opens the full chat.
 */
object StewardEye {
    enum class Mood { Idle, Listening, Thinking }

    var mood by mutableStateOf(Mood.Idle)

    /** The latest touch anywhere on the screen, in root pixels, and a counter so each one is noticed. */
    var touch by mutableStateOf(Offset.Zero)
    var touchSeq by mutableIntStateOf(0)

    /** What the bubble over the button says (null: no bubble), and a counter so a new one restarts its timer. */
    var bubble by mutableStateOf<String?>(null)
    var bubbleSeq by mutableIntStateOf(0)

    fun say(text: String?) { bubble = text; bubbleSeq++ }
}

/** On the screen's outermost box: lets the eye see every touch, without taking any of them. */
fun Modifier.stewardWatches(): Modifier = composed {
    var origin by remember { mutableStateOf(Offset.Zero) }
    this.onGloballyPositioned { origin = it.positionInRoot() }.pointerInput(Unit) {
        awaitPointerEventScope {
            while (true) {
                val e = awaitPointerEvent(PointerEventPass.Initial)
                e.changes.firstOrNull { it.pressed && !it.previousPressed }?.let {
                    StewardEye.touch = origin + it.position
                    StewardEye.touchSeq++
                }
            }
        }
    }
}

/**
 * Hold to talk, let go to send; a quick tap opens the chat. While it listens the button glows and pops
 * up, it bounces when let go, and it pulses while Steward thinks.
 */
fun Modifier.stewardPress(prefs: Prefs, page: String): Modifier = composed {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val haptics = LocalHapticFeedback.current
    val askMic = rememberLauncherForActivityResult(ActivityResultContracts.RequestPermission()) {}
    val name = Access.name("steward")

    fun send(take: Voice.Take) {
        StewardEye.mood = StewardEye.Mood.Thinking
        scope.launch {
            val heard = runCatching { take.finish() }.getOrDefault("").trim()
            if (heard.isEmpty()) {
                StewardEye.mood = StewardEye.Mood.Idle
                StewardEye.say("I didn't catch that. Hold me down and try again.")
                return@launch
            }
            StewardEye.say("“$heard”")
            try {
                val st = Api(prefs.serverUrl, prefs.token).assistantSay(heard, page)
                val reply = st.msgs.lastOrNull()?.takeIf { it.role == "assistant" }?.text.orEmpty()
                StewardEye.mood = StewardEye.Mood.Idle
                StewardEye.say(reply.ifBlank { "Done." })
                if (reply.isNotBlank()) Voice.speak(context, prefs, reply)
                Assistant.refreshAll(prefs)
            } catch (e: Exception) {
                StewardEye.mood = StewardEye.Mood.Idle
                StewardEye.say("Couldn't reach $name. ${e.message.orEmpty()}".trim())
            }
        }
    }

    this
        .semantics {
            contentDescription = "$name. Tap to open, hold to talk."
            onClick("Open $name") { Assistant.sheetOpen = true; true }
            onLongClick("Talk to $name") { false }
        }
        .pointerInput(prefs, page) {
            detectTapGestures(onPress = {
                if (StewardEye.mood == StewardEye.Mood.Thinking) { Assistant.sheetOpen = true; return@detectTapGestures }
                var take: Voice.Take? = null
                var held = false
                val starter: Job = scope.launch {
                    delay(300)
                    held = true
                    if (ContextCompat.checkSelfPermission(context, Manifest.permission.RECORD_AUDIO) != PackageManager.PERMISSION_GRANTED) {
                        askMic.launch(Manifest.permission.RECORD_AUDIO)
                        return@launch
                    }
                    Voice.stop() // don't record the phone reading the last answer aloud
                    val t = Voice.start(context, prefs)
                    if (t == null) { Voice.oops(context); return@launch }
                    take = t
                    StewardEye.bubble = null
                    StewardEye.mood = StewardEye.Mood.Listening
                    haptics.performHapticFeedback(HapticFeedbackType.LongPress)
                }
                val released = tryAwaitRelease()
                starter.cancel()
                val t = take
                when {
                    t != null && released -> { haptics.performHapticFeedback(HapticFeedbackType.LongPress); send(t) }
                    t != null -> { t.cancel(); StewardEye.mood = StewardEye.Mood.Idle } // dragged off: nothing sent
                    released && !held -> Assistant.sheetOpen = true
                }
            })
        }
}

/**
 * The button's look and life: a circle in the theme's two colors with the eye in it. [peeking]: most of a big
 * circle sits off the screen's corner (the side is [onRight]), so the eye sits in the quarter you can see.
 */
@Composable
fun StewardOrb(prefs: Prefs, page: String, size: Dp, peeking: Boolean = false, onRight: Boolean = true, ring: Boolean = true) {
    val mood = StewardEye.mood
    val primary = MaterialTheme.colorScheme.primary
    // A pop while it listens, a little bounce when let go, a slow breath while it thinks.
    val bump = remember { Animatable(1f) }
    LaunchedEffect(mood) {
        when (mood) {
            StewardEye.Mood.Listening -> bump.animateTo(1.1f, spring(dampingRatio = .4f, stiffness = 600f))
            else -> { bump.animateTo(.93f, tween(90)); bump.animateTo(1f, spring(dampingRatio = .3f, stiffness = 380f)) }
        }
    }
    val beat = rememberInfiniteTransition(label = "steward")
    val breath by beat.animateFloat(0f, 1f, infiniteRepeatable(tween(700), RepeatMode.Reverse), label = "breath")
    val glow by animateFloatAsState(if (mood == StewardEye.Mood.Listening) 1f else 0f, tween(200), label = "glow")
    val pulse = if (mood == StewardEye.Mood.Thinking) 1f + .045f * breath else 1f
    val scale = bump.value * pulse
    Box(
        Modifier.size(size)
            .graphicsLayer { scaleX = scale; scaleY = scale; transformOrigin = TransformOrigin.Center }
            .drawBehind {
                // The glow: a soft halo of the theme's color around the button while it listens (and a fainter one while it thinks).
                val g = maxOf(glow * (.75f + .25f * breath), if (mood == StewardEye.Mood.Thinking) .35f * breath else 0f)
                if (g > 0f) drawCircle(
                    Brush.radialGradient(listOf(primary.copy(alpha = .55f * g), primary.copy(alpha = .2f * g), Color.Transparent), center = center, radius = this.size.minDimension * .75f),
                    radius = this.size.minDimension * .75f,
                )
            }
            .shadow(10.dp, androidx.compose.foundation.shape.CircleShape, ambientColor = primary, spotColor = primary)
            .clip(androidx.compose.foundation.shape.CircleShape)
            .background(if (ring) MaterialTheme.colorScheme.surfaceContainer else Color.Transparent)
            .padding(if (ring) 4.dp else 0.dp)
            .clip(androidx.compose.foundation.shape.CircleShape)
            .background(Brush.linearGradient(listOf(primary, Accent2)))
            .stewardPress(prefs, page),
    ) {
        StewardFace(Modifier.fillMaxSize(), if (peeking) Offset(if (onRight) -30f else 30f, -30f) else Offset.Zero, if (peeking) 17.dp else size * .27f)
    }
}

/** The eye itself, drawn at [at] dp from the middle of its box, [radius] across. */
@Composable
private fun StewardFace(modifier: Modifier, at: Offset, radius: Dp) {
    val density = LocalDensity.current
    var eyeInRoot by remember { mutableStateOf(Offset.Zero) }
    val gaze = remember { Animatable(Offset.Zero, Offset.VectorConverter) }
    val mood = StewardEye.mood
    val seq = StewardEye.touchSeq
    LaunchedEffect(seq, mood) {
        when (mood) {
            // Listening: looking up at you, attentive.
            StewardEye.Mood.Listening -> gaze.animateTo(Offset(0f, -.35f), spring(dampingRatio = .6f, stiffness = 200f))
            // Thinking: the pupil circles slowly, like it's working something out.
            StewardEye.Mood.Thinking -> {
                var a = kotlin.math.atan2(gaze.value.y, gaze.value.x)
                gaze.animateTo(Offset(cos(a) * .7f, sin(a) * .7f), tween(250))
                while (isActive) {
                    androidx.compose.runtime.withFrameNanos { }
                    a += .07f
                    gaze.snapTo(Offset(cos(a) * .7f, sin(a) * .7f))
                }
            }
            StewardEye.Mood.Idle -> {
                // A fresh touch: a quick, curious glance toward it, held for a moment.
                if (seq > 0 && eyeInRoot != Offset.Zero) {
                    val d = StewardEye.touch - eyeInRoot
                    val dist = hypot(d.x, d.y)
                    if (dist > 1f) {
                        val reach = .6f + .4f * min(1f, dist / with(density) { 260.dp.toPx() })
                        gaze.animateTo(Offset(d.x / dist * reach, d.y / dist * reach), spring(dampingRatio = .62f, stiffness = 160f))
                        delay(1600)
                    }
                }
                // Then idly looking around: small drifts, now and then back to the middle.
                while (isActive) {
                    val target = if (Random.nextFloat() < .3f) Offset.Zero else {
                        val a = Random.nextFloat() * 6.283f
                        val r = .25f + Random.nextFloat() * .6f
                        Offset(cos(a) * r, sin(a) * r)
                    }
                    gaze.animateTo(target, spring(dampingRatio = .8f, stiffness = 26f))
                    delay(900L + Random.nextLong(2800))
                }
            }
        }
    }
    val listening = mood == StewardEye.Mood.Listening
    val grow by animateFloatAsState(if (listening) 1.15f else 1f, spring(dampingRatio = .45f, stiffness = 400f), label = "eye")
    Canvas(modifier.onGloballyPositioned {
        eyeInRoot = it.positionInRoot() + Offset(it.size.width / 2f, it.size.height / 2f) + with(density) { Offset(at.x.dp.toPx(), at.y.dp.toPx()) }
    }) {
        val r = radius.toPx() * grow
        val base = center + Offset(at.x.dp.toPx(), at.y.dp.toPx())
        eye(base, r, gaze.value)
    }
}

private val EyeInk = Color(0xFF1C1830)

/** A round white eye with a dark pupil and a catchlight. No lids, no brow: the whole eye leans a little toward where it looks. */
private fun DrawScope.eye(base: Offset, r: Float, gaze: Offset) {
    val c = base + gaze * (r * .32f)
    // A soft light around it, so it reads as glowing a little.
    drawCircle(Brush.radialGradient(listOf(Color.White.copy(alpha = .35f), Color.Transparent), center = c, radius = r * 1.6f), radius = r * 1.6f, center = c)
    drawCircle(Color.White, radius = r, center = c)
    val p = c + gaze * (r * .4f)
    drawCircle(EyeInk, radius = r * .5f, center = p)
    drawCircle(Color.White, radius = r * .15f, center = p + Offset(-r * .17f, -r * .19f))
}

/**
 * Steward's speech bubble, rising from its button: what it heard, then its answer. Tap to open the chat;
 * it goes away on its own after a while.
 */
@Composable
fun BoxScope.StewardBubble(alignment: Alignment, bottom: Dp, side: Dp = 16.dp) {
    val text = StewardEye.bubble
    val seq = StewardEye.bubbleSeq
    LaunchedEffect(seq) {
        if (text != null && StewardEye.mood != StewardEye.Mood.Thinking) {
            delay((4000L + text.length * 55L).coerceAtMost(14_000L))
            if (StewardEye.bubbleSeq == seq) StewardEye.bubble = null
        }
    }
    var last by remember { mutableStateOf("") }
    if (text != null) last = text
    val right = alignment == Alignment.BottomEnd
    val origin = TransformOrigin(if (right) 1f else 0f, 1f)
    AnimatedVisibility(
        text != null,
        modifier = Modifier.align(alignment).padding(bottom = bottom, start = side, end = side),
        enter = scaleIn(spring(dampingRatio = .6f, stiffness = 500f), transformOrigin = origin) + slideInVertically { it / 2 } + fadeIn(),
        exit = scaleOut(tween(160), transformOrigin = origin) + slideOutVertically { it / 3 } + fadeOut(tween(160)),
    ) {
        val shape = RoundedCornerShape(topStart = 18.dp, topEnd = 18.dp, bottomStart = if (right) 18.dp else 4.dp, bottomEnd = if (right) 4.dp else 18.dp)
        Text(
            last,
            Modifier.widthIn(max = 280.dp)
                .shadow(6.dp, shape)
                .clip(shape)
                .background(MaterialTheme.colorScheme.surfaceContainerHighest)
                .clickable(onClickLabel = "Open ${Access.name("steward")}") { StewardEye.bubble = null; Assistant.sheetOpen = true }
                .padding(horizontal = 14.dp, vertical = 10.dp),
            style = if (Access.big) MaterialTheme.typography.titleMedium else MaterialTheme.typography.bodyLarge,
            maxLines = 8,
            overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis,
        )
    }
}
