package org.famlogic.core.design

import org.junit.Test
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue

class TokensTest {
    @Test
    fun everyThemeHasTheSameTokens() {
        val names = Tokens.themes.getValue("light").keys
        for ((theme, tokens) in Tokens.themes) assertEquals(theme, names, tokens.keys)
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
