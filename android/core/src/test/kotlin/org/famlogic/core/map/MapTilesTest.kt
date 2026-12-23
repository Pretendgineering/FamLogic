package org.famlogic.core.map

import org.junit.Assert.assertEquals
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class MapTilesTest {
    @Test fun fillsInTheTileAddress() {
        assertEquals("https://t.example/3/4/5.png", MapTiles.url("https://t.example/{z}/{x}/{y}.png", 3, 4, 5))
    }

    @Test fun putsASinglePointInTheMiddleOfTheBlockAtACloseZoom() {
        val p = MapTiles.plan(listOf(MapPoint(10.0, 20.0, "Home")))!!
        assertEquals(16, p.zoom)
        assertEquals(9, p.tiles.size)
        assertTrue(p.pins[0].left >= MapTiles.TILE && p.pins[0].left < MapTiles.TILE * 2)
        assertTrue(p.pins[0].top >= MapTiles.TILE && p.pins[0].top < MapTiles.TILE * 2)
    }

    @Test fun zoomsOutUntilEveryPointIsInsideTheBlock() {
        val p = MapTiles.plan(listOf(MapPoint(10.0, 20.0, "A"), MapPoint(10.5, 20.5, "B")))!!
        assertTrue(p.zoom < 16)
        for (pin in p.pins) {
            assertTrue(pin.left > 0 && pin.left < p.size)
            assertTrue(pin.top > 0 && pin.top < p.size)
        }
    }

    @Test fun hasNothingToShowWithoutPoints() {
        assertNull(MapTiles.plan(emptyList()))
    }
}
