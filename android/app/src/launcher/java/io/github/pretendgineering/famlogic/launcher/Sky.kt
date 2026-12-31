package io.github.pretendgineering.famlogic.launcher

import androidx.compose.animation.core.LinearEasing
import androidx.compose.animation.core.animateFloat
import androidx.compose.animation.core.infiniteRepeatable
import androidx.compose.animation.core.rememberInfiniteTransition
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Brush
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.StrokeCap
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.graphicsLayer
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.offset
import io.github.pretendgineering.famlogic.*
import java.util.Calendar
import kotlin.random.Random
import org.json.JSONObject

// The sky in the board's corner, and the day's light.

/** How dark the board is (0 light, 1 dark) at [now], from the day's sunrise and sunset. */
internal fun darkness(now: Long, sunrise: Long, sunset: Long): Float {
    val m = 60_000L
    fun ramp(from: Long, to: Long) = ((now - from).toFloat() / (to - from)).coerceIn(0f, 1f)
    return when {
        now < sunrise - 30 * m -> 1f
        now < sunrise + 90 * m -> 1f - ramp(sunrise - 30 * m, sunrise + 90 * m) // dawn: dark to light
        now < sunset - 120 * m -> 0f
        else -> ramp(sunset - 120 * m, sunset + 60 * m) // evening: light to dark
    }
}

/** Today's sunrise and sunset from the board, or 07:00 and 19:00 if the home's place isn't known. */
internal fun sunToday(board: JSONObject?): Pair<Long, Long> {
    val sun = board?.optJSONObject("sun")
    if (sun != null && sun.has("sunrise")) return sun.optLong("sunrise") to sun.optLong("sunset")
    val c = Calendar.getInstance().apply { set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0) }
    c.set(Calendar.HOUR_OF_DAY, 7); val rise = c.timeInMillis
    c.set(Calendar.HOUR_OF_DAY, 19)
    return rise to c.timeInMillis
}

/*
 * The sky in the bottom-left corner. A quarter sun creeps in from the corner from
 * sunrise, is furthest in when the sun is highest, and is gone at sunset. The moon
 * starts coming in soon after sunset, quickly, is furthest in around 11 at night (so
 * it's there in the evening, when people are watching), then slowly sinks until it's
 * gone at sunrise; a few stars come out with it. Each one's light spreads across the
 * board as it rises: pale yellow by day, silver by night. It moves so slowly you only
 * notice it hours apart; the sun's rays turn gently and the stars twinkle.
 */
private fun skyRise(now: Long, from: Long, to: Long): Float {
    if (to <= from || now <= from || now >= to) return 0f
    val t = (now - from).toFloat() / (to - from)
    return kotlin.math.sin(t * Math.PI).toFloat() // 0 at the edges, 1 halfway
}

/** How far in the moon is (0 to 1) at [now]: up quickly after [set], highest near 11 pm, down slowly to [rise]. */
private fun moonRise(now: Long, sunset: Long, rise: Long): Float {
    val start = sunset + 20 * 60_000L
    if (now <= start || now >= rise || rise <= start) return 0f
    // 11 pm on the evening the moon came up, unless that's too soon after sunset (summer up north).
    var peak = Calendar.getInstance().apply { timeInMillis = sunset; set(Calendar.HOUR_OF_DAY, 23); set(Calendar.MINUTE, 0); set(Calendar.SECOND, 0) }.timeInMillis
    if (peak < start + 45 * 60_000L || peak > rise - 60 * 60_000L) peak = start + (rise - start) / 3
    val half = (Math.PI / 2).toFloat()
    return if (now <= peak) kotlin.math.sin(half * (now - start).toFloat() / (peak - start))
    else kotlin.math.cos(half * (now - peak).toFloat() / (rise - peak))
}

/** Where the stars are (across the board, more towards the top), the same every night. */
private val STARS = List(46) { i ->
    val r = java.util.Random(7_919L * (i + 1))
    Triple(r.nextFloat(), r.nextFloat().let { it * it } * .8f, .6f + r.nextFloat() * 1.2f)
}

@Composable
internal fun SkyCorner(now: Long, rise: Long, set: Long) {
    // The sun, from sunrise to sunset, furthest in at its highest.
    val sun = skyRise(now, rise, set)
    // The moon: this evening's (after today's sunset, until tomorrow's sunrise), or last
    // night's early in the morning.
    val day = 86_400_000L
    val moon = if (now >= set) moonRise(now, set, rise + day) else moonRise(now, set - day, rise)
    val spin = rememberInfiniteTransition(label = "sky")
    val turn by spin.animateFloat(0f, 360f, infiniteRepeatable(tween(240_000, easing = LinearEasing)), label = "turn")
    val twinkle by spin.animateFloat(0f, 1f, infiniteRepeatable(tween(7_000, easing = LinearEasing)), label = "twinkle")
    Box(Modifier.fillMaxSize()) {
        // The light, spreading from the corner as it rises.
        Canvas(Modifier.fillMaxSize()) {
            val corner = Offset(0f, size.height)
            val reach = size.maxDimension * (0.35f + 0.85f * maxOf(sun, moon))
            if (sun > 0f) {
                drawRect(Color(0xFFFFF6D6).copy(alpha = .35f * sun)) // the pale yellow day
                drawRect(Brush.radialGradient(listOf(Color.White.copy(alpha = .75f * sun), Color(0xFFFFF1B8).copy(alpha = .35f * sun), Color.Transparent), center = corner, radius = reach))
            }
            if (moon > 0f) {
                drawRect(Brush.radialGradient(listOf(Color(0xFFDCE3F7).copy(alpha = .34f * moon), Color(0xFF8A94C8).copy(alpha = .12f * moon), Color.Transparent), center = corner, radius = reach))
                // The stars, each twinkling in its own time.
                STARS.forEachIndexed { i, (x, y, s) ->
                    val phase = (twinkle + i * .137f) % 1f
                    val a = moon * (.45f + .4f * kotlin.math.sin(phase * 2 * Math.PI).toFloat().let { (it + 1f) / 2f })
                    val c = Offset(size.width * (.08f + x * .9f), size.height * y)
                    drawCircle(Color.White.copy(alpha = a * .35f), s * 3.dp.toPx(), c)
                    drawCircle(Color.White.copy(alpha = a), s * 1.1.dp.toPx(), c)
                }
            }
        }
        val r = 190.dp
        // The sun: a quarter in the corner, coming in along the diagonal; its rays turn slowly.
        if (sun > 0f) Canvas(
            Modifier.align(Alignment.BottomStart).size(r * 2).offset(x = -r - r * (1f - sun), y = r + r * (1f - sun))
                .graphicsLayer { rotationZ = turn },
        ) {
            val c = Offset(size.width / 2, size.height / 2)
            val rad = size.minDimension / 2
            for (i in 0 until 16) rotate(i * 22.5f, c) {
                drawLine(Color(0xFFFFC94D).copy(alpha = .55f), Offset(c.x, c.y - rad * .72f), Offset(c.x, c.y - rad * .98f), strokeWidth = rad * .05f, cap = StrokeCap.Round)
            }
            drawCircle(Brush.radialGradient(listOf(Color(0xFFFFF4C2), Color(0xFFFFD45E)), center = c, radius = rad * .62f), rad * .62f, c)
        }
        // The moon: a glowing quarter, with its seas showing.
        if (moon > 0f) Canvas(Modifier.align(Alignment.BottomStart).size(r * 2).offset(x = -r - r * (1f - moon), y = r + r * (1f - moon))) {
            val c = Offset(size.width / 2, size.height / 2)
            val rad = size.minDimension / 2 * .62f
            drawCircle(Brush.radialGradient(listOf(Color(0xFFEEF2FF).copy(alpha = .55f), Color(0xFFB9C4EC).copy(alpha = .18f), Color.Transparent), center = c, radius = rad * 1.6f), rad * 1.6f, c)
            drawCircle(Brush.radialGradient(listOf(Color(0xFFF7F9FF), Color(0xFFE2E7F5)), center = c, radius = rad), rad, c)
            // Its seas: faint, soft-edged smudges (not holes), a little darker than the face.
            val sea = Color(0xFFBCC4DD)
            fun mare(alpha: Float, r: Float, at: Offset) = drawCircle(Brush.radialGradient(listOf(sea.copy(alpha = alpha), sea.copy(alpha = alpha * .5f), Color.Transparent), center = at, radius = r), r, at)
            mare(.42f, rad * .26f, Offset(c.x + rad * .32f, c.y - rad * .28f))
            mare(.34f, rad * .17f, Offset(c.x + rad * .56f, c.y - rad * .6f))
            mare(.32f, rad * .2f, Offset(c.x + rad * .62f, c.y - rad * .05f))
            mare(.26f, rad * .12f, Offset(c.x + rad * .18f, c.y - rad * .68f))
        }
    }
}

/** Whether the moon is up in the board's sky corner (this evening's, or last night's before sunrise). */
internal fun moonUp(now: Long, rise: Long, set: Long): Boolean {
    val day = 86_400_000L
    return (if (now >= set) moonRise(now, set, rise + day) else moonRise(now, set - day, rise)) > 0f
}

/** The morning: from sunrise until mid-morning (10:30), or 6:30 to 10:30 without a sunrise to go by. */
internal fun morning(now: Long, rise: Long): Boolean {
    val c = java.util.Calendar.getInstance().apply { timeInMillis = now }
    val minutes = c.get(java.util.Calendar.HOUR_OF_DAY) * 60 + c.get(java.util.Calendar.MINUTE)
    val start = if (rise > 0) java.util.Calendar.getInstance().apply { timeInMillis = rise }.let { it.get(java.util.Calendar.HOUR_OF_DAY) * 60 + it.get(java.util.Calendar.MINUTE) } else 390
    return minutes in start until 630
}
