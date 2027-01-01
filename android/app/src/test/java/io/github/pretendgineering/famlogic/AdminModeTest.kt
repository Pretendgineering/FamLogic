package io.github.pretendgineering.famlogic

import androidx.compose.ui.test.assertIsNotEnabled
import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.performClick
import androidx.test.core.app.ApplicationProvider
import org.junit.After
import org.junit.Assert.assertFalse
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config

/** Admin Mode is asked for with a password, never just switched on, and turns itself off when its time is up. */
@RunWith(RobolectricTestRunner::class)
@Config(sdk = [34])
class AdminModeTest {
    @get:Rule val rule = createComposeRule()
    private fun show() = rule.setContent { AdminModeHost(Prefs(ApplicationProvider.getApplicationContext())) }

    @Before @After fun reset() = resetShellState()

    @Test fun asksForThePassword() {
        show()
        rule.runOnIdle { AdminMode.ask() }
        rule.onNodeWithText("Your password").assertExists()
        rule.onNodeWithText("Switch on").assertIsNotEnabled() // nothing typed yet
        assertFalse(AdminMode.on)
        rule.onNodeWithText("Cancel").performClick()
        rule.waitForIdle()
        rule.onNodeWithText("Your password").assertDoesNotExist()
        assertFalse(AdminMode.on)
    }

    @Test fun endsByItself() {
        rule.mainClock.autoAdvance = false
        AdminMode.seconds = 60; AdminMode.on = true // before it's shown: with the clock held, a later change isn't noticed
        show()
        rule.mainClock.advanceTimeBy(59_000)
        assertTrue(AdminMode.on)
        rule.mainClock.advanceTimeBy(2_000)
        assertFalse(AdminMode.on)
    }
}
