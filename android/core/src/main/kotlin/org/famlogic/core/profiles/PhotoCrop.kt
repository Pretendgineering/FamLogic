package org.famlogic.core.profiles

import kotlin.math.max
import kotlin.math.min

/**
 * Cropping a chosen picture to a square for a profile photo, the same way the web does it: the picture covers the
 * square, zoom 1 to [MAX_ZOOM], turned in quarter turns, and moved by [panX] and [panY] (in the square's own units).
 * What shows in the circle is exactly what is kept, so every client shows the same photo.
 */
data class PhotoCrop(val width: Int, val height: Int, val zoom: Float = 1f, val turn: Int = 0, val panX: Float = 0f, val panY: Float = 0f) {
    private val w get() = if (turn % 2 == 0) width else height
    private val h get() = if (turn % 2 == 0) height else width

    /** How much the picture is scaled so it covers a square of [size], after turning and zooming. */
    fun scale(size: Float): Float = size / min(w, h) * zoom

    /** The furthest the picture may be moved on each side while still covering the square. */
    fun maxPan(size: Float): Pair<Float, Float> {
        val k = scale(size)
        return max(0f, (w * k - size) / 2) to max(0f, (h * k - size) / 2)
    }

    /** The same crop with the movement held inside the picture. */
    fun clamped(size: Float): PhotoCrop {
        val (mx, my) = maxPan(size)
        return copy(panX = panX.coerceIn(-mx, mx), panY = panY.coerceIn(-my, my))
    }

    fun zoomed(z: Float, size: Float) = copy(zoom = z.coerceIn(1f, MAX_ZOOM)).clamped(size)
    fun turned(size: Float) = copy(turn = (turn + 1) % 4, panX = 0f, panY = 0f).clamped(size)
    fun moved(dx: Float, dy: Float, size: Float) = copy(panX = panX + dx, panY = panY + dy).clamped(size)

    companion object {
        const val MAX_ZOOM = 4f
        /** The kept picture is this many pixels on a side. */
        const val OUT = 512
    }
}
