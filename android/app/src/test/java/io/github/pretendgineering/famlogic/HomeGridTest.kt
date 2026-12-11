package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

/** Free placement on Home (HomeGrid), on a four-across home screen. */
class HomeGridTest {
    private val cols = 4
    private fun at(tiles: List<HomeTile>) = placeTiles(tiles, cols).associate { it.tile.id to (it.row to it.col) }
    private fun t(id: String, size: String) = HomeTile(id, size)

    @Test fun dragUpSwapsWithTheSameSizeTileAbove() {
        val tiles = listOf(t("chat", "2x1"), t("sos", "2x1"), t("clock", "2x1"), t("quiet", "2x1"))
        val now = at(HomeGrid.moveTo(tiles, cols, "clock", 0, 0))
        assertEquals(0 to 0, now["clock"])
        assertEquals(1 to 0, now["chat"])
        assertEquals(0 to 2, now["sos"])
        assertEquals(1 to 2, now["quiet"])
    }

    @Test fun dragLeftSwapsWithTheSameSizeTileBeside() {
        val now = at(HomeGrid.moveTo(listOf(t("chat", "2x2"), t("map", "2x2")), cols, "map", 0, 0))
        assertEquals(0 to 0, now["map"])
        assertEquals(0 to 2, now["chat"])
    }

    @Test fun scootingIntoAWideNeighbourNarrowsIt() {
        val got = HomeGrid.moveTo(listOf(t("sos", "1x1"), t("calendar", "3x1")), cols, "sos", 0, 1)
        val p = placeTiles(got, cols).associateBy { it.tile.id }
        assertEquals(0, p.getValue("calendar").row)
        assertEquals(2, p.getValue("calendar").w)
        assertEquals(0 to 1, p.getValue("sos").row to p.getValue("sos").col)
    }

    @Test fun pushOnlyWhenShrinkingIsOff() {
        HomeGrid.TRY_SHRINK = false
        try {
            val got = HomeGrid.moveTo(listOf(t("sos", "1x1"), t("calendar", "3x1")), cols, "sos", 0, 1)
            val p = placeTiles(got, cols).associateBy { it.tile.id }
            assertEquals(3, p.getValue("calendar").w) // kept its size, moved instead
            assertTrue(p.getValue("calendar").row > 0)
        } finally { HomeGrid.TRY_SHRINK = true }
    }

    @Test fun aGapStaysAGap() {
        // A tile carried down to row 3 leaves rows 0-2 empty, and stays down there.
        val got = HomeGrid.moveTo(listOf(t("map", "2x2"), t("chat", "2x2")), cols, "chat", 3, 0)
        val now = at(got)
        assertEquals(3 to 0, now["chat"])
        assertEquals(0 to 0, now["map"])
        assertEquals(3 to 0, at(got.reversed())["chat"]) // the order it's kept in doesn't matter
    }

    @Test fun onlyTheCoveredTileMovesAndTheRestStayPut() {
        // map 2x2 at (0,0), clock (0,2), sos (0,3), feed 2x1 at (2,0); the weather 2x2 dropped onto clock and sos.
        val tiles = HomeGrid.moveTo(
            HomeGrid.moveTo(listOf(t("map", "2x2"), t("clock", "1x1"), t("sos", "1x1"), t("weather", "2x2"), t("feed", "2x1")), cols, "weather", 4, 0),
            cols, "feed", 2, 0,
        )
        val before = at(tiles)
        val now = at(HomeGrid.moveTo(tiles, cols, "weather", 0, 2))
        assertEquals(0 to 2, now["weather"])
        assertEquals(before["map"], now["map"])
        assertEquals(before["feed"], now["feed"])
        // The two small tiles moved, each to the nearest free spot (just below, in their own columns).
        assertEquals(2 to 2, now["clock"])
        assertEquals(2 to 3, now["sos"])
    }

    @Test fun smallerTilesMoveFirst() {
        // A wide tile dropped over a 1x1 and a 2x1: the 1x1 picks its spot first and stays nearest.
        val tiles = listOf(t("clock", "1x1"), t("chat", "2x1"), t("map", "4x1"))
        val laid = HomeGrid.moveTo(tiles, cols, "map", 3, 0)
        val now = at(HomeGrid.moveTo(laid, cols, "map", 0, 0))
        assertEquals(0 to 0, now["map"])
        assertEquals(1, now.getValue("clock").first)
        assertEquals(1, now.getValue("chat").first)
    }

    @Test fun compactPacksUpAndCanBeUndone() {
        val spread = HomeGrid.moveTo(listOf(t("map", "2x2"), t("chat", "2x2")), cols, "chat", 5, 2)
        assertTrue(HomeGrid.hasGaps(spread, cols))
        val packed = HomeGrid.compact(spread, cols)
        assertEquals(0 to 2, at(packed)["chat"])
        assertFalse(HomeGrid.hasGaps(packed, cols))
    }

    @Test fun oldLayoutsStillPackInOrder() {
        // Saved before free placement: no rows, one pinned to a column.
        val now = at(listOf(t("map", "2x2"), t("chat", "2x2@0"), t("sos", "2x1")))
        assertEquals(0 to 0, now["map"])
        assertEquals(2 to 0, now["chat"])
        assertEquals(0 to 2, now["sos"])
    }

    @Test fun placesAreWrittenAndReadBack() {
        val got = HomeGrid.moveTo(listOf(t("map", "2x2"), t("sos", "2x1")), cols, "sos", 4, 1)
        val sos = got.first { it.id == "sos" }
        assertEquals("2x1@1,4", sos.size)
        assertEquals(1, sos.col())
        assertEquals(4, sos.row())
    }

    @Test fun aTakenPlaceAfterFewerColumnsFallsBackToTheFirstFreeSpot() {
        // Two tiles saved side by side on four across, shown three across: nothing overlaps.
        val tiles = listOf(t("map", "2x2@0,0"), t("chat", "2x2@2,0"))
        val p = placeTiles(tiles, 3)
        assertEquals(2, p.size)
        val a = p[0]; val b = p[1]
        assertFalse(a.row < b.row + b.h && b.row < a.row + a.h && a.col < b.col + b.w && b.col < a.col + a.w)
    }

    // Pages of 3 rows each: a 2-tall tile at row 2 would cross into page 2.
    @Test fun aTileCrossingIntoTheNextPageMovesToItsTop() {
        val tiles = listOf(t("chat", "2x2@0,0"), t("map", "2x2@2,2"), t("sos", "2x1@0,2"))
        val now = at(HomeGrid.fitPages(tiles, cols, 3))
        assertEquals(0 to 0, now["chat"])
        assertEquals(2 to 0, now["sos"])
        assertEquals(3 to 2, now["map"])
    }

    @Test fun pagesLeaveTilesThatFitWhereTheyAre() {
        val tiles = listOf(t("chat", "2x2@0,0"), t("sos", "2x1@2,2"), t("map", "4x2@0,3"))
        assertEquals(tiles, HomeGrid.fitPages(tiles, cols, 3))
    }

    @Test fun aMovedTileDoesNotLandOnOneAlreadyOnTheNextPage() {
        val tiles = listOf(t("map", "2x2@0,2"), t("clock", "2x1@2,3"), t("sos", "2x1@0,4"))
        val now = at(HomeGrid.fitPages(tiles, cols, 3))
        assertEquals(3 to 2, now["clock"])
        assertEquals(4 to 0, now["sos"])
        assertEquals(4 to 2, now["map"])
    }
}
