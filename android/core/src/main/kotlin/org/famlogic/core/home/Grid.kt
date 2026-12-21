package org.famlogic.core.home

/**
 * The Home grid engine (spec: Grid rules, design trial D10), the same rules as `web/src/home/grid.ts`.
 * Pure and deterministic, and proved by the same shared cases in `contracts/fixtures/home-grid.json`.
 *
 * A layout keeps each tile at a stable logical place. Rearranging tries, in order: an open drop, a swap with an
 * equal-sized tile, (when the policy allows) shrinking neighbours within their minimum, then pushing neighbours
 * down. Gaps the person left are never closed except by [HomeGridEngine.compact]. Every operation returns the
 * previous layout, so undo is exact.
 */
enum class GridPolicy { Push, Shrink }
enum class MoveMode { Open, Swap, Shrink, Push, Unchanged, Refused }

data class GridResult(val layout: HomeGrid, val undo: HomeGrid, val mode: MoveMode, val moved: List<String>)

/** Sizes a tile may take, as offered by the catalog. */
typealias SizesOf = (tile: String) -> List<Pair<Int, Int>>

object HomeGridEngine {
    private fun overlap(a: TileItem, b: TileItem) =
        a.col < b.col + b.w && b.col < a.col + a.w && a.row < b.row + b.h && b.row < a.row + a.h

    private fun page(row: Int, rows: Int) = Math.floorDiv(row, rows)
    private fun straddles(i: TileItem, rows: Int) = page(i.row, rows) != page(i.row + i.h - 1, rows)

    /** Null when the layout is sound; else why not (overlap, leaves the grid, crosses a page). */
    fun invalid(l: HomeGrid): String? {
        for (i in l.items) {
            if (i.col < 0 || i.col + i.w > l.columns) return "${i.id} leaves the grid"
            if (i.row < 0) return "${i.id} is above the grid"
            if (i.h > l.pageRows) return "${i.id} is taller than a page"
            if (straddles(i, l.pageRows)) return "${i.id} crosses a page boundary"
        }
        for (a in l.items.indices) for (b in a + 1 until l.items.size)
            if (overlap(l.items[a], l.items[b])) return "${l.items[a].id} overlaps ${l.items[b].id}"
        return null
    }

    /** The last column any item reaches, so a short page next to a blank page is still measured. */
    fun lastUsedColumn(l: HomeGrid): Int = l.items.fold(-1) { m, i -> maxOf(m, i.col + i.w - 1) }

    private fun clampItem(i: TileItem, l: HomeGrid): TileItem {
        val col = maxOf(0, minOf(i.col, l.columns - i.w))
        var row = maxOf(0, i.row)
        if (straddles(i.copy(row = row), l.pageRows)) row = (page(row, l.pageRows) + 1) * l.pageRows - i.h
        return i.copy(col = col, row = row)
    }

    /** Resolve overlaps by pushing the tiles that were in the way down, nearest first. */
    private fun pushClear(items: MutableList<TileItem>, rows: Int, fixedId: String, moved: MutableSet<String>) {
        repeat(10_000) {
            var staying: TileItem? = null
            var giving: TileItem? = null
            search@ for (a in items) for (b in items) {
                if (a === b || !overlap(a, b)) continue
                val aStays = a.id == fixedId || (b.id != fixedId && (a.row < b.row || (a.row == b.row && a.col <= b.col)))
                staying = if (aStays) a else b
                giving = if (aStays) b else a
                break@search
            }
            val s = staying ?: return
            val g = giving!!
            var row = s.row + s.h
            if (straddles(g.copy(row = row), rows)) row = (page(row, rows) + 1) * rows
            items[items.indexOf(g)] = g.copy(row = row)
            moved += g.id
        }
        error("grid did not settle")
    }

    /** Move one item so its top-left corner is at ([col],[row]). */
    fun move(layout: HomeGrid, id: String, col: Int, row: Int, policy: GridPolicy = GridPolicy.Push, sizesOf: SizesOf? = null): GridResult {
        val undo = layout
        val me = layout.items.firstOrNull { it.id == id } ?: return GridResult(undo, undo, MoveMode.Refused, emptyList())
        val target = clampItem(me.copy(col = col, row = row), layout)
        if (target.col == me.col && target.row == me.row) return GridResult(undo, undo, MoveMode.Unchanged, emptyList())
        val others = layout.items.filter { it.id != id }
        val hits = others.filter { overlap(target, it) }

        fun withItems(f: (MutableList<TileItem>) -> Unit) = layout.copy(items = layout.items.toMutableList().also(f))

        if (hits.isEmpty()) {
            return GridResult(withItems { it[it.indexOf(me)] = me.copy(col = target.col, row = target.row) }, undo, MoveMode.Open, listOf(id))
        }

        if (hits.size == 1 && hits[0].w == me.w && hits[0].h == me.h && target.col == hits[0].col && target.row == hits[0].row) {
            val other = hits[0]
            val next = withItems {
                it[it.indexOf(other)] = other.copy(col = me.col, row = me.row)
                it[it.indexOf(me)] = me.copy(col = target.col, row = target.row)
            }
            return GridResult(next, undo, MoveMode.Swap, listOf(id, other.id))
        }

        if (policy == GridPolicy.Shrink && sizesOf != null) {
            val shrunk = mutableListOf<TileItem>()
            var ok = true
            for (h in hits) {
                val smaller = sizesOf(h.tile)
                    .filter { it.first * it.second < h.w * h.h }
                    .sortedByDescending { it.first * it.second }
                    .firstOrNull { !overlap(target, h.copy(w = it.first, h = it.second)) }
                if (smaller == null) { ok = false; break }
                shrunk += h.copy(w = smaller.first, h = smaller.second)
            }
            if (ok) {
                val next = withItems {
                    it[it.indexOf(me)] = me.copy(col = target.col, row = target.row)
                    for (s in shrunk) { val o = it.first { x -> x.id == s.id }; it[it.indexOf(o)] = o.copy(w = s.w, h = s.h) }
                }
                if (invalid(next) == null) return GridResult(next, undo, MoveMode.Shrink, listOf(id) + shrunk.map { it.id })
            }
        }
        return finishPush(layout, undo, id, target)
    }

    private fun finishPush(layout: HomeGrid, undo: HomeGrid, id: String, target: TileItem): GridResult {
        val items = layout.items.toMutableList()
        val me = items.first { it.id == id }
        items[items.indexOf(me)] = me.copy(col = target.col, row = target.row)
        val moved = linkedSetOf(id)
        pushClear(items, layout.pageRows, id, moved)
        return GridResult(layout.copy(items = items), undo, MoveMode.Push, moved.toList())
    }

    /** Pack every page's tiles upward, left to right. This is the only operation that closes gaps. */
    fun compact(layout: HomeGrid): GridResult {
        val undo = layout
        val rows = layout.pageRows
        val order = layout.items.sortedWith(compareBy({ page(it.row, rows) }, { it.row }, { it.col }))
        val placed = mutableListOf<TileItem>()
        val moved = mutableListOf<String>()
        for (it0 in order) {
            val top = page(it0.row, rows) * rows
            var row = it0.row
            while (row > top && placed.none { p -> overlap(it0.copy(row = row - 1), p) }) row--
            val it1 = it0.copy(row = row)
            if (row != it0.row) moved += it0.id
            placed += it1
        }
        // Keep the original order of items, with the new rows.
        val byId = placed.associateBy { it.id }
        val next = layout.copy(items = layout.items.map { byId.getValue(it.id) })
        return GridResult(next, undo, if (moved.isEmpty()) MoveMode.Unchanged else MoveMode.Open, moved)
    }

    /** Add a tile at the first free place, scanning pages top to bottom. */
    fun add(layout: HomeGrid, id: String, tile: String, w: Int, h: Int): GridResult {
        val undo = layout
        for (row in 0 until 10_000) {
            if (straddles(TileItem(id, tile, w, h, 0, row), layout.pageRows)) continue
            for (col in 0..layout.columns - w) {
                val cand = TileItem(id, tile, w, h, col, row)
                if (layout.items.none { overlap(cand, it) }) return GridResult(layout.copy(items = layout.items + cand), undo, MoveMode.Open, listOf(id))
            }
        }
        return GridResult(undo, undo, MoveMode.Refused, emptyList())
    }

    fun remove(layout: HomeGrid, id: String): GridResult {
        val next = layout.copy(items = layout.items.filter { it.id != id })
        return GridResult(next, layout, if (next.items.size == layout.items.size) MoveMode.Unchanged else MoveMode.Open, listOf(id))
    }
}
