package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Test

/** Moving tiles four ways on a four-across home screen (fourWays in HomeScreen.kt). */
class FourWayDragTest {
    private val cols = 4
    private fun at(tiles: List<HomeTile>) = placeTiles(tiles, cols).associate { it.tile.id to (it.row to it.col) }
    private fun spot(tiles: List<HomeTile>, id: String) = placeTiles(tiles, cols).first { it.tile.id == id }

    @Test fun dragUpSwapsWithTheSameSizeTileAbove() {
        // A B / C D, each 2x1: C carried up onto A.
        val tiles = listOf(HomeTile("chat", "2x1"), HomeTile("sos", "2x1"), HomeTile("clock", "2x1"), HomeTile("quiet", "2x1"))
        val placed = placeTiles(tiles, cols)
        val got = fourWays(tiles, placed, spot(tiles, "clock"), 0, 0, 2, cols)!!
        val now = at(got)
        assertEquals(0 to 0, now["clock"])
        assertEquals(1 to 0, now["chat"])
        assertEquals(0 to 2, now["sos"]) // the others stay put
        assertEquals(1 to 2, now["quiet"])
    }

    @Test fun dragLeftSwapsWithTheSameSizeTileBeside() {
        val tiles = listOf(HomeTile("chat", "2x2"), HomeTile("map", "2x2"))
        val got = fourWays(tiles, placeTiles(tiles, cols), spot(tiles, "map"), 0, 0, 2, cols)!!
        assertEquals(0 to 0, at(got)["map"])
        assertEquals(0 to 2, at(got)["chat"])
    }

    @Test fun scootingIntoAWideNeighbourNarrowsItInsteadOfPushingItDown() {
        // A 1x1 tile then a 3x1 tile in one row; the small one scoots right by one column.
        val tiles = listOf(HomeTile("sos", "1x1"), HomeTile("calendar", "3x1"))
        val got = fourWays(tiles, placeTiles(tiles, cols), spot(tiles, "sos"), 0, 1, 1, cols)!!
        val placed = placeTiles(got, cols).associateBy { it.tile.id }
        assertEquals(0, placed.getValue("calendar").row) // still in the same row
        assertEquals(2, placed.getValue("calendar").w)   // one column narrower
        assertEquals(0 to 1, placed.getValue("sos").row to placed.getValue("sos").col)
    }

    @Test fun overTwoTilesFallsBackToTheUsualFlow() {
        val tiles = listOf(HomeTile("sos", "1x1"), HomeTile("clock", "1x1"), HomeTile("map", "2x2"))
        // A 2-wide carried tile over both small ones: no single tile to swap with.
        assertNull(fourWays(tiles, placeTiles(tiles, cols), spot(tiles, "map"), 0, 0, 2, cols))
    }
}
