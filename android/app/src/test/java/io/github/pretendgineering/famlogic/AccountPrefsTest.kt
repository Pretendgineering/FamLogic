package io.github.pretendgineering.famlogic

import androidx.test.core.app.ApplicationProvider
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** App choices kept with the account: a new phone takes the account's; a phone's own go up. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class AccountPrefsTest {
    private val context get() = ApplicationProvider.getApplicationContext<android.content.Context>()

    @Test fun aFreshPhoneTakesTheAccountsChoices() {
        val p = Prefs(context)
        AccountPrefs.apply(context, mapOf("theme" to "forest", "navTabs" to "Map,Chat", "homeColumns" to "5", "stewardSide" to "left"))
        assertEquals("forest", p.appTheme)
        assertEquals("Map,Chat", p.navTabs)
        assertEquals(5, p.homeColumns)
        assertEquals("left", p.assistantSide)
        // Applying them isn't a change of this phone's own to send back.
        assertTrue(p.accountPrefsPending.isEmpty())
    }

    @Test fun aChoiceMadeHereWinsUntilItIsSent() {
        val p = Prefs(context)
        p.appTheme = "ocean" // not signed in here: waits to be sent
        assertTrue("theme" in p.accountPrefsPending)
        AccountPrefs.apply(context, mapOf("theme" to "forest"))
        assertEquals("ocean", p.appTheme)
    }

    @Test fun aPhonesOwnChoiceGoesUpWhenTheAccountHasNone() {
        val p = Prefs(context)
        p.homeColumns = 3
        p.accountPrefsPending = emptySet()
        AccountPrefs.apply(context, emptyMap())
        assertTrue("homeColumns" in p.accountPrefsPending)
        assertEquals(3, p.homeColumns)
    }

    @Test fun oddValuesFromTheAccountAreIgnored() {
        val p = Prefs(context)
        val side = p.assistantSide // kept app-wide between tests, so compare with what it was
        AccountPrefs.apply(context, mapOf("homeColumns" to "9", "stewardSide" to "up", "darkMode" to "purple"))
        assertEquals(0, p.homeColumns)
        assertEquals(side, p.assistantSide)
        assertEquals("system", p.darkMode)
    }
}
