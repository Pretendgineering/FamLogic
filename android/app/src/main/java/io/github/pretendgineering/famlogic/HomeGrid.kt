package io.github.pretendgineering.famlogic

import kotlin.math.abs

/**
 * Free placement on Home: each tile stays where it was put, gaps included. Moving or resizing a
 * tile moves only the tiles it would cover, each to the nearest spot that's free (smaller tiles
 * first), so nothing else shifts and nothing cascades. Before anything is pushed, a same-size tile
 * swaps places with it, and a tile beside it on the same row line gets narrower to make room
 * ([TRY_SHRINK]: Taylor's to try; switch it off for push-only). **Compact** packs everything up.
 *
 * A tile's place is kept in its size, "2x2@1,3": two by two, in column 1, row 3. Layouts from
 * before keep "2x2@1" or "2x2" and are packed in order until something is moved.
 */
object HomeGrid {
    /** Make room by narrowing a neighbour on the same row line before pushing anything. */
    var TRY_SHRINK = true

    private class Box(val id: String, var row: Int, var col: Int, var w: Int, var h: Int) {
        fun hits(r: Int, c: Int, ww: Int, hh: Int) = row < r + hh && r < row + h && col < c + ww && c < col + w
        fun hits(o: Box) = hits(o.row, o.col, o.w, o.h)
    }

    private fun boxes(tiles: List<HomeTile>, cols: Int) = placeTiles(tiles, cols).map { Box(it.tile.id, it.row, it.col, it.w, it.h) }

    /** Every tile written with its place, in reading order (top to bottom, left to right). */
    private fun write(tiles: List<HomeTile>, boxes: List<Box>): List<HomeTile> {
        val by = tiles.associateBy { it.id }
        return boxes.sortedWith(compareBy({ it.row }, { it.col })).mapNotNull { b -> by[b.id]?.placed(b.w, b.h, b.col, b.row) }
    }

    /** The nearest place [b] fits without covering [taken]: the same row first, then the same column, then below. */
    private fun nearest(b: Box, taken: List<Box>, cols: Int): Pair<Int, Int> {
        val maxRow = (taken.maxOfOrNull { it.row + it.h } ?: 0) + b.h
        for (d in 0..(maxRow + cols + 1)) {
            val tries = mutableListOf<Pair<Int, Int>>()
            for (dr in -d..d) {
                val dc = d - abs(dr)
                for (c in if (dc == 0) listOf(b.col) else listOf(b.col - dc, b.col + dc)) tries += (b.row + dr) to c
            }
            tries.sortWith(compareBy({ it.first != b.row }, { it.second != b.col }, { it.first < b.row }))
            for ((r, c) in tries) {
                if (r < 0 || c < 0 || c + b.w > cols) continue
                if (taken.none { it.hits(r, c, b.w, b.h) }) return r to c
            }
        }
        return maxRow to 0
    }

    /** Moves whatever [me] now covers out of its way, smallest first, leaving everything else where it is. */
    private fun makeRoom(all: List<Box>, me: Box, cols: Int) {
        val hit = all.filter { it !== me && it.hits(me) }.sortedWith(compareBy({ it.w * it.h }, { abs(it.row - me.row) + abs(it.col - me.col) }))
        val taken = (all - hit.toSet()).toMutableList()
        for (b in hit) {
            val (r, c) = nearest(b, taken, cols)
            b.row = r; b.col = c
            taken += b
        }
    }

    /** [id] carried to (row, col). Unchanged if it isn't there. */
    fun moveTo(tiles: List<HomeTile>, cols: Int, id: String, row: Int, col: Int): List<HomeTile> {
        val all = boxes(tiles, cols)
        val me = all.firstOrNull { it.id == id } ?: return tiles
        val r = row.coerceAtLeast(0)
        val c = col.coerceIn(0, cols - me.w)
        if (me.row == r && me.col == c) return write(tiles, all)
        val fromRow = me.row
        val fromCol = me.col
        me.row = r; me.col = c
        val hit = all.filter { it !== me && it.hits(me) }
        if (hit.size == 1) {
            val o = hit[0]
            // The same size: the two swap places.
            if (o.w == me.w && o.h == me.h) {
                val oRow = o.row
                val oCol = o.col
                o.row = fromRow; o.col = fromCol
                if (all.none { it !== o && it.hits(o) }) return write(tiles, all)
                o.row = oRow; o.col = oCol
            }
            if (TRY_SHRINK && shrinkAside(all, me, o, cols)) return write(tiles, all)
        }
        makeRoom(all, me, cols)
        return write(tiles, all)
    }

    /** [id] at a new size, its top-left corner at [col] (and its row as it is). */
    fun resizeTo(tiles: List<HomeTile>, cols: Int, id: String, w: Int, h: Int, col: Int): List<HomeTile> {
        val all = boxes(tiles, cols)
        val me = all.firstOrNull { it.id == id } ?: return tiles
        val t = tiles.first { it.id == id }
        me.w = w.coerceIn(1, maxW(t.id, cols))
        me.h = h.coerceIn(1, maxH(t.id))
        me.col = col.coerceIn(0, cols - me.w)
        val hit = all.filter { it !== me && it.hits(me) }
        if (!(TRY_SHRINK && hit.size == 1 && shrinkAside(all, me, hit[0], cols))) makeRoom(all, me, cols)
        return write(tiles, all)
    }

    /** A neighbour on the same row line, as tall as [me], gets narrower on its own side if that leaves room. */
    private fun shrinkAside(all: List<Box>, me: Box, o: Box, cols: Int): Boolean {
        if (o.row != me.row || o.h != me.h) return false
        val takes = minOf(me.col + me.w, o.col + o.w) - maxOf(me.col, o.col)
        val newW = o.w - takes
        if (takes <= 0 || newW < 1) return false
        val newCol = if (o.col < me.col) o.col else me.col + me.w
        if (newCol < 0 || newCol + newW > cols) return false
        val was = Triple(o.col, o.w, o.row)
        o.col = newCol; o.w = newW
        if (all.none { it !== o && it.hits(o) }) return true
        o.col = was.first; o.w = was.second
        return false
    }

    /**
     * Home in pages: no tile crosses from one page ([rows] rows each) to the next. Tiles that fit
     * stay put; one that would cross goes to the nearest free spot that doesn't, below it if need be
     * (usually the top of the next page). A tile taller than a page is left as it is.
     */
    fun fitPages(tiles: List<HomeTile>, cols: Int, rows: Int): List<HomeTile> {
        if (rows < 1) return tiles
        val all = boxes(tiles, cols).sortedWith(compareBy({ it.row }, { it.col }))
        fun crosses(r: Int, h: Int) = h <= rows && r / rows != (r + h - 1) / rows
        if (all.none { crosses(it.row, it.h) }) return tiles
        // Everything that fits stays put; then each that crosses finds a spot.
        val placed = mutableListOf<Box>()
        for (b in all) if (!crosses(b.row, b.h) && placed.none { it.hits(b) }) placed += b
        for (b in all) {
            if (b in placed) continue
            var spot: Pair<Int, Int>? = null
            var r = b.row
            while (spot == null) {
                if (!crosses(r, b.h)) {
                    val tries = (0 until cols - b.w + 1).sortedBy { abs(it - b.col) }
                    tries.firstOrNull { c -> placed.none { it.hits(r, c, b.w, b.h) } }?.let { spot = r to it }
                }
                r++
            }
            b.row = spot!!.first; b.col = spot!!.second
            placed += b
        }
        return write(tiles, placed)
    }

    /** Compact: everything packed up together, in reading order. */
    fun compact(tiles: List<HomeTile>, cols: Int): List<HomeTile> {
        val order = boxes(tiles, cols).sortedWith(compareBy({ it.row }, { it.col })).map { it.id }
        val by = tiles.associateBy { it.id }
        val loose = order.mapNotNull { by[it] }.map { it.copy(size = it.size.substringBefore('@')) }
        return write(loose, boxes(loose, cols))
    }

    /** Whether Compact would change anything (so the button can say so). */
    fun hasGaps(tiles: List<HomeTile>, cols: Int): Boolean =
        compact(tiles, cols).map { it.size } != write(tiles, boxes(tiles, cols)).map { it.size }
}
