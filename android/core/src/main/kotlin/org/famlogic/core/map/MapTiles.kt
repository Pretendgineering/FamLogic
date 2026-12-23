package org.famlogic.core.map

import kotlin.math.PI
import kotlin.math.floor
import kotlin.math.ln
import kotlin.math.max
import kotlin.math.min
import kotlin.math.pow
import kotlin.math.sin

/** A point to show on a map picture. */
data class MapPoint(val lat: Double, val lng: Double, val label: String)

/**
 * Which map pictures to show for a handful of points, and where each point sits on them: Web Mercator, 256-pixel tiles, a 3 by 3
 * block centred on the points. Pure maths with no network, the same as web/src/map/tiles.ts.
 */
object MapTiles {
    const val TILE = 256
    private const val MAX_LAT = 85.0511

    data class Tile(val x: Int, val y: Int, val left: Int, val top: Int)
    data class Pin(val left: Double, val top: Double, val label: String)
    data class Plan(val zoom: Int, val tiles: List<Tile>, val pins: List<Pin>, val size: Int)

    private fun px(lat: Double, lng: Double, z: Int): Pair<Double, Double> {
        val la = max(-MAX_LAT, min(MAX_LAT, lat))
        val n = 2.0.pow(z)
        val x = (lng + 180) / 360 * n * TILE
        val s = sin(la * PI / 180)
        val y = (0.5 - ln((1 + s) / (1 - s)) / (4 * PI)) * n * TILE
        return x to y
    }

    /** A 3 by 3 block of tiles with the points on it, at the highest zoom that keeps every point inside the block. Null for no points. */
    fun plan(points: List<MapPoint>): Plan? {
        if (points.isEmpty()) return null
        var zoom = 3
        for (z in 16 downTo 3) {
            val p = points.map { px(it.lat, it.lng, z) }
            val w = p.maxOf { it.first } - p.minOf { it.first }
            val h = p.maxOf { it.second } - p.minOf { it.second }
            if (max(w, h) <= TILE * 1.5) { zoom = z; break }
        }
        val p = points.map { px(it.lat, it.lng, zoom) }
        val cx = (p.maxOf { it.first } + p.minOf { it.first }) / 2
        val cy = (p.maxOf { it.second } + p.minOf { it.second }) / 2
        val n = 2.0.pow(zoom).toInt()
        val tx = floor(cx / TILE).toInt()
        val ty = floor(cy / TILE).toInt()
        val tiles = mutableListOf<Tile>()
        for (dy in -1..1) for (dx in -1..1) {
            val y = ty + dy
            if (y < 0 || y >= n) continue
            tiles += Tile(((tx + dx) % n + n) % n, y, (dx + 1) * TILE, (dy + 1) * TILE)
        }
        val originX = (tx - 1) * TILE
        val originY = (ty - 1) * TILE
        return Plan(zoom, tiles, points.mapIndexed { i, q -> Pin(p[i].first - originX, p[i].second - originY, q.label) }, TILE * 3)
    }

    /** The tile address with its numbers filled in. */
    fun url(template: String, z: Int, x: Int, y: Int) = template.replace("{z}", z.toString()).replace("{x}", x.toString()).replace("{y}", y.toString())
}
