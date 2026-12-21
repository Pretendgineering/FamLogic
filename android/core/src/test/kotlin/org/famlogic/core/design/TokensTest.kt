package org.famlogic.core.design

import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

class TokensTest {
    @Test
    fun twelveThemesWithTheDesignatedOneLast() {
        assertEquals(12, Tokens.themeNames.size)
        assertEquals("hannah", Tokens.themeNames.last().first)
        assertEquals(Tokens.themeNames.map { it.first }.toSet(), Tokens.themes.keys)
    }

    @Test
    fun everySchemeHasTheSameTokens() {
        val names = Tokens.themes.getValue("dracula").getValue("light").keys
        for ((theme, schemes) in Tokens.themes) {
            assertEquals(setOf("light", "dark"), schemes.keys)
            for ((scheme, tokens) in schemes) assertEquals("$theme/$scheme", names, tokens.keys)
        }
    }

    @Test
    fun controlsMeetTheProposedMinimums() {
        assertTrue(Tokens.modes.getValue("standard").getValue("control-min") >= 48)
        assertTrue(Tokens.modes.getValue("easy").getValue("control-min") >= 56)
    }

    @Test
    fun breakpointsAreOrdered() {
        assertTrue(Tokens.MEDIUM_BREAKPOINT < Tokens.WIDE_BREAKPOINT)
    }
}
