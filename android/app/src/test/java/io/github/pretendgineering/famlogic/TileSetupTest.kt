package io.github.pretendgineering.famlogic

import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test
import java.util.Calendar

class TileSetupTest {
    @Test fun boardTileKeepsItsGroup() {
        val id = TileSetup.boardId("PYWr-Axf_")
        assertTrue(id.startsWith("board."))
        assertEquals("PYWr-Axf_", TileSetup.board(id))
        assertEquals("note", TileSetup.kind(id))
        assertTrue(TileSetup.configurable(id))
        // Everyone's board is the plain tile, and the plain tile is Everyone's.
        assertEquals("note", TileSetup.boardId("family"))
        assertEquals("note", TileSetup.boardId(""))
        assertEquals("family", TileSetup.board("note"))
        assertTrue(TileSetup.boardId("a") != TileSetup.boardId("b"))
    }

    @Test fun routineTileKeepsItsRoutineAndPeople() {
        val id = TileSetup.routineId("r-bed", listOf("kid1", "kid2"))
        assertTrue(Regex("^startroutine\\.[A-Za-z0-9_-]{1,240}$").matches(id)) // what the server keeps
        assertEquals("r-bed" to listOf("kid1", "kid2"), TileSetup.routine(id))
        assertEquals("startroutine", TileSetup.kind(id))
        assertNull(TileSetup.routine("startroutine")) // the plain tile (from before) has none
        assertNull(TileSetup.routine("startroutine.!!"))
    }

    @Test fun countdownTileKeepsItsDateAndLabel() {
        val id = TileSetup.countdownId("2027-01-31", "Beach trip 🏖")
        assertTrue(Regex("^countdown\\.[A-Za-z0-9_-]{1,240}$").matches(id))
        assertEquals("2027-01-31" to "Beach trip 🏖", TileSetup.countdown(id))
        // A very long label is cut to fit, never refused.
        val long = TileSetup.countdownId("2027-01-31", "🏖".repeat(200))
        assertTrue(long.length - "countdown.".length <= 240)
        assertNull(TileSetup.countdown("countdown"))
    }

    @Test fun twoCopiesAreTwoTiles() {
        val a = TileSetup.countdownId("2027-01-31", "Trip")
        val b = TileSetup.countdownId("2027-02-14", "Party")
        assertFalse(a == b)
        assertTrue(TileSetup.configurable(a) && TileSetup.configurable("convo.abc"))
        assertFalse(TileSetup.configurable("sos") || TileSetup.configurable("convo.new") || TileSetup.configurable("map"))
        // A plain one from an older layout can be set up from its Edit button too.
        assertTrue(TileSetup.configurable("countdown") && TileSetup.configurable("startroutine"))
    }

    @Test fun daysCountFromTodayAndPast() {
        val now = Calendar.getInstance().apply { clear(); set(2027, 0, 30, 15, 0) }.timeInMillis
        assertEquals(1, TileSetup.daysUntil("2027-01-31", now))
        assertEquals(0, TileSetup.daysUntil("2027-01-30", now))
        assertEquals(-5, TileSetup.daysUntil("2027-01-25", now))
        assertEquals(335, TileSetup.daysUntil("2027-12-31", now))
        assertEquals("5 days ago", TileSetup.howLong(-5))
        assertNull(TileSetup.daysUntil("soon", now))
    }
}
