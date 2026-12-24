package org.famlogic.tv

import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Test

class TvSetupTest {
    private val all = listOf(TvSetup.TITLE, TvSetup.STEP_ONE, TvSetup.STEP_TWO, TvSetup.CONNECT, TvSetup.REMOTE_HINT)

    @Test fun setupGoesStraightToPairingWithNoBrowser() {
        assertTrue(TvSetup.STEP_ONE.startsWith("1."))
        assertTrue("code" in TvSetup.STEP_TWO && "Family Display" in TvSetup.STEP_TWO)
        assertTrue("arrows" in TvSetup.REMOTE_HINT && "Menu" in TvSetup.REMOTE_HINT)
    }

    @Test fun wordsAreScreenSafe() {
        for (w in all) {
            assertFalse(w, w.lowercase().contains("please") || w.lowercase().contains("sorry") || w.lowercase().contains("oops"))
            assertTrue(w, w.all { it.code in 32..126 })
        }
    }
}
