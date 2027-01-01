package io.github.pretendgineering.famlogic

import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class AccessTest {
    @After fun reset() { Access.denied = emptySet(); Access.allowed = null; Access.isChild = false }

    @Test fun aGrownUpHasEverythingButWhatWasTaken() {
        assertTrue(Access.can("chat"))
        assertEquals("full", Access.level("meals"))
        Access.denied = Access.deniedIn(mapOf("chat" to "off", "meals" to "view", "calendar" to "full"), mapOf("chat" to false, "map" to true, "voice" to false))
        assertFalse(Access.can("chat"))
        assertFalse(Access.can("voice"))
        assertTrue(Access.can("map"))
        assertTrue(Access.can("meals"))
        assertTrue(Access.can("something newer"))
        assertEquals("view", Access.level("meals"))
        assertEquals("full", Access.level("calendar"))
    }

    @Test fun aChildHasOnlyWhatIsOn() {
        Access.isChild = true
        Access.allowed = setOf("chat", "level:meals:add", "meals")
        Access.denied = setOf("chat")
        assertTrue(Access.can("chat"))
        assertFalse(Access.can("map"))
        assertEquals("add", Access.level("meals"))
    }
}
