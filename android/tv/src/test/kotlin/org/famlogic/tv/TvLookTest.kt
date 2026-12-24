package org.famlogic.tv

import org.famlogic.core.design.Tokens
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotEquals
import org.junit.Assert.assertNull
import org.junit.Test

class TvLookTest {
    @Test
    fun everyThemeHasALightAndADarkPaletteFromTheTokens() {
        for (id in Tokens.themes.keys) {
            for (scheme in listOf("light", "dark")) {
                val p = TvLook.paletteOf(id, scheme)
                assertEquals("$id $scheme background", Tokens.themes.getValue(id).getValue(scheme).getValue("bg").toInt(), p.bg)
            }
        }
    }

    @Test
    fun anUnknownThemeOrSchemeFallsBackToTheDefaultDarkNeverToAGuess() {
        val def = TvLook.paletteOf("dracula", "dark")
        assertEquals(def.bg, TvLook.paletteOf("neon", "dark").bg)
        assertEquals(def.bg, TvLook.paletteOf(null, null).bg)
        assertEquals(def.bg, TvLook.paletteOf("dracula", "sepia").bg)
        assertNotEquals(def.bg, TvLook.paletteOf("dracula", "light").bg)
    }

    @Test
    fun theTvKeepsOnlyAKnownThemeWithLightOrDarkFromThePage() {
        assertEquals("forest" to "dark", TvLook.parseLook("\"forest|dark\""))
        assertEquals("dracula" to "light", TvLook.parseLook("\"dracula|light\""))
        assertNull(TvLook.parseLook("\"|light\""))
        assertNull(TvLook.parseLook("\"forest|\""))
        assertNull(TvLook.parseLook("\"neon|dark\""))
        assertNull(TvLook.parseLook("\"forest|system\""))
        assertNull(TvLook.parseLook("null"))
        assertNull(TvLook.parseLook(null))
        assertNull(TvLook.parseLook("\"a|b|c\""))
    }
}
