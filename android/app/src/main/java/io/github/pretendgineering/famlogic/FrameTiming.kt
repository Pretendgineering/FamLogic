package io.github.pretendgineering.famlogic

import kotlin.math.roundToInt

/** The picture frame's timer: how long each photo stays, the choices offered, and what's left of a photo's turn. */
object FrameTiming {
    const val DEFAULT = 20
    private const val MIN = 5
    private const val MAX = 24 * 3600

    /** The usual choices, in seconds. */
    val presets = listOf(10, 20, 60, 5 * 60, 15 * 60, 3600)

    fun clamp(seconds: Int): Int = seconds.coerceIn(MIN, MAX)

    /** "20 seconds", "1 minute", "1 hour 30 minutes". */
    fun label(seconds: Int): String {
        val h = seconds / 3600
        val m = seconds % 3600 / 60
        val s = seconds % 60
        fun unit(n: Int, w: String) = if (n == 0) null else "$n $w" + if (n == 1) "" else "s"
        return listOfNotNull(unit(h, "hour"), unit(m, "minute"), unit(s, "second")).joinToString(" ").ifEmpty { "0 seconds" }
    }

    /** A custom choice typed in minutes ("2", "0.5", "90"), or null if it isn't one (up to a day). */
    fun parseMinutes(text: String): Int? {
        val m = text.trim().replace(',', '.').toDoubleOrNull() ?: return null
        if (m <= 0 || m > 24 * 60) return null
        return clamp((m * 60).roundToInt())
    }

    /** How much longer a photo shown at [shownAt] stays, at [now], when each stays [seconds]. */
    fun remainingMs(shownAt: Long, now: Long, seconds: Int): Long {
        val turn = seconds * 1000L
        return (shownAt + turn - now).coerceIn(0L, turn)
    }
}
