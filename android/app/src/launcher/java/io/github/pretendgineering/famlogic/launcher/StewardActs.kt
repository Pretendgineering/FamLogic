package io.github.pretendgineering.famlogic.launcher

import android.os.SystemClock
import androidx.compose.animation.core.Animatable
import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.geometry.CornerRadius
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.geometry.Size
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.Stroke
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.text.font.FontStyle
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.offset
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlin.random.Random
import kotlinx.coroutines.delay

private const val SIP_MS = 6_000L

/**
 * Now and then, while nobody is using the TV: a nap while the moon is up (until someone presses a
 * button or a short while passes, then a startled wake), or a sip from a mug in the morning. Rare,
 * small and only drawn: they take no focus and no button presses, and stop when Steward is asked.
 */
@Composable
internal fun StewardIdleActs(night: Boolean, morning: Boolean, busy: Boolean) {
    val isBusy by rememberUpdatedState(busy)
    DisposableEffect(Unit) { onDispose { StewardEye.act = StewardEye.Act.None } }
    LaunchedEffect(night, morning) {
        StewardEye.act = StewardEye.Act.None
        if (!night && !morning) return@LaunchedEffect
        while (true) {
            delay(if (night) 120_000L + Random.nextLong(180_000) else 300_000L + Random.nextLong(420_000))
            val quiet = SystemClock.elapsedRealtime() - TvSaver.lastInput > 45_000
            if (!quiet || isBusy || StewardEye.mood != StewardEye.Mood.Idle) continue
            if (night) {
                StewardEye.act = StewardEye.Act.Asleep
                val pressed = TvSaver.lastInput
                val until = SystemClock.elapsedRealtime() + 25_000 + Random.nextLong(20_000)
                while (SystemClock.elapsedRealtime() < until && TvSaver.lastInput == pressed && StewardEye.mood == StewardEye.Mood.Idle) delay(150)
                StewardEye.act = StewardEye.Act.Startled
                delay(1_100)
            } else {
                StewardEye.act = StewardEye.Act.Sipping
                delay(SIP_MS)
            }
            StewardEye.act = StewardEye.Act.None
        }
    }
}

/** What goes with an idle act, drawn around an orb of [size]: little floating Zs, or the steaming mug. */
@Composable
internal fun StewardActs(size: Dp) {
    when (StewardEye.act) {
        StewardEye.Act.Asleep -> {
            val zs = rememberInfiniteTransition(label = "zzz")
            val t by zs.animateFloat(0f, 1f, infiniteRepeatable(tween(3_600, easing = LinearEasing)), label = "z")
            Box(Modifier.size(size)) {
                repeat(3) { i ->
                    val p = (t + i / 3f) % 1f
                    Text("z", Modifier.align(Alignment.TopEnd).offset(x = size * (.05f + .25f * p), y = -size * (.05f + .5f * p))
                        .graphicsLayer { alpha = if (p < .15f) p / .15f else 1f - (p - .15f) / .85f },
                        color = Color.White.copy(alpha = .8f), fontFamily = Serif, fontStyle = FontStyle.Italic, fontSize = (size.value * (.16f + .1f * p)).sp)
                }
            }
        }
        StewardEye.Act.Sipping -> {
            val p = remember { Animatable(0f) }
            LaunchedEffect(Unit) { p.animateTo(1f, tween(SIP_MS.toInt(), easing = LinearEasing)) }
            val steam = rememberInfiniteTransition(label = "steam")
            val w by steam.animateFloat(0f, 1f, infiniteRepeatable(tween(1_400, easing = LinearEasing)), label = "w")
            Canvas(Modifier.size(size)) { mug(p.value, w) }
        }
        else -> {}
    }
}

/**
 * The mug, at [t] of the way through the sip: it comes up from below at his right, tips toward
 * his eye for the sip, levels, then slides in behind him (shrinking and fading) and is gone.
 */
private fun androidx.compose.ui.graphics.drawscope.DrawScope.mug(t: Float, wave: Float) {
    val s = size.minDimension
    fun ease(x: Float) = x.coerceIn(0f, 1f).let { it * it * (3 - 2 * it) }
    val up = ease(t / .2f)
    val tip = when { t < .3f -> 0f; t < .45f -> ease((t - .3f) / .15f); t < .62f -> 1f; else -> 1f - ease((t - .62f) / .1f) }
    val away = ease((t - .74f) / .26f)
    val x = s * (.92f - .5f * away)
    val y = s * (1.25f - .55f * up + .1f * away)
    val k = 1f - .6f * away
    val alpha = (1f - away).coerceIn(0f, 1f) * up
    if (alpha <= .01f) return
    val w = s * .3f * k; val h = s * .3f * k
    rotate(-28f * tip, Offset(x, y)) {
        val body = Color(0xFFF3E6D3).copy(alpha = alpha)
        drawRoundRect(body, Offset(x - w / 2, y - h / 2), androidx.compose.ui.geometry.Size(w, h), androidx.compose.ui.geometry.CornerRadius(w * .18f))
        drawRoundRect(Color(0xFFB0563A).copy(alpha = alpha), Offset(x - w / 2, y - h * .12f), androidx.compose.ui.geometry.Size(w, h * .16f))
        drawArc(body, -90f, 180f, false, Offset(x + w * .3f, y - h * .25f), androidx.compose.ui.geometry.Size(w * .45f, h * .5f), style = androidx.compose.ui.graphics.drawscope.Stroke(w * .1f))
        // Steam: two soft wisps, rising and swaying, fading out before it goes behind him.
        val steamAlpha = alpha * (1f - away) * .7f
        for (i in 0..1) {
            val path = androidx.compose.ui.graphics.Path()
            val bx = x - w * .15f + i * w * .3f
            val top = y - h / 2
            path.moveTo(bx, top)
            for (j in 1..6) {
                val yy = top - j * h * .12f
                path.lineTo(bx + kotlin.math.sin((j + wave * 6f + i * 2f) * 1.1f) * w * .08f, yy)
            }
            drawPath(path, Color.White.copy(alpha = steamAlpha * (.6f + .4f * kotlin.math.sin(wave * 6.283f + i))), style = androidx.compose.ui.graphics.drawscope.Stroke(w * .06f, cap = androidx.compose.ui.graphics.StrokeCap.Round))
        }
    }
}
