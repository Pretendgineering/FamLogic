package org.famlogic.feature.notices

import androidx.compose.ui.test.junit4.createComposeRule
import androidx.compose.ui.test.onNodeWithContentDescription
import androidx.compose.ui.test.onNodeWithText
import androidx.compose.ui.test.onRoot
import androidx.compose.ui.test.performClick
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.MySetting
import org.famlogic.core.notices.SettingsBackend
import org.famlogic.core.notices.NoticesModel
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Rule
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

private fun setting(key: String, value: Any?, type: MySetting.Type = MySetting.Type.string, source: MySetting.Source = MySetting.Source.default, locked: Boolean = false) =
    MySetting(key, key, type, value, source, locked, emptyList())

private class FakeSettings : SettingsBackend {
    val log = mutableListOf<String>()
    var all = mutableMapOf(
        "notice.mode" to setting("notice.mode", "all"),
        "notice.preview" to setting("notice.preview", "full", locked = true, source = MySetting.Source.lock),
        "notice.mute_until" to setting("notice.mute_until", ""),
        "notice.quiet.enabled" to setting("notice.quiet.enabled", false, MySetting.Type.boolean),
        "notice.quiet.start" to setting("notice.quiet.start", "22:00"),
        "notice.quiet.end" to setting("notice.quiet.end", "07:00"),
        "notice.timezone" to setting("notice.timezone", "UTC"),
        "profiles.size_reminders" to setting("profiles.size_reminders", true, MySetting.Type.boolean),
    )
    override suspend fun list(groupId: String) = all.values.toList()
    override suspend fun set(groupId: String, key: String, value: Any): MySetting { log += "set $key $value"; val n = all.getValue(key).copy(value = value, source = MySetting.Source.choice); all[key] = n; return n }
    override suspend fun reset(groupId: String, key: String): MySetting { log += "reset $key"; val n = all.getValue(key).copy(value = "", source = MySetting.Source.default); all[key] = n; return n }
}

@RunWith(RobolectricTestRunner::class)
@Config(sdk = [35], qualifiers = "w390dp-h3000dp-xxhdpi")
@GraphicsMode(GraphicsMode.Mode.NATIVE)
class NoticesCardTest {
    @get:Rule val rule = createComposeRule()

    @Test fun aGroupIsMutedAndALockedChoiceSaysWhoSetIt() {
        val b = FakeSettings()
        val model = NoticesModel({ b }, CoroutineScope(Dispatchers.Unconfined), deviceZone = { "Europe/London" })
        model.open("g1")
        rule.setContent { FamTheme(UiPrefs(), systemDark = false) { NoticesCard(model, "Cedar family") } }
        rule.onNodeWithText("Notifications in Cedar family").assertExists()
        rule.onNodeWithText("Urgent notices, such as an SOS, always come through, even when a group is muted, silent or in quiet hours.").assertExists()
        rule.onNodeWithText("A Group Admin set this for everyone in Cedar family.").assertExists()
        rule.onNodeWithText("Important only", substring = true).performClick()
        rule.waitForIdle()
        assertEquals("set notice.mode important", b.log.last())
        rule.onNodeWithText("Mute for 8 hours").performClick()
        rule.waitForIdle()
        assertEquals(true, b.log.last().startsWith("set notice.mute_until "))
        rule.onNodeWithText("Unmute").assertExists()
        val dir = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots").apply { mkdirs() }
        rule.onRoot().captureRoboImage(File(dir, "notifications-phone.png").path)
    }

    private class FakeAlerts(var needs: Boolean, val allow: Boolean) : DeviceAlerts {
        var on = false
        var asked = 0
        override fun isOn() = on
        override fun turnOn() { on = true }
        override fun turnOff() { on = false }
        override fun needsPermission() = needs
        var sosAllowed = false
        var sosOpened = 0
        override fun hasSosSetting() = true
        override fun sosOverLockScreen() = sosAllowed
        override fun openSosSetting() { sosOpened++ }
        override fun requestPermission(done: (Boolean) -> Unit) { asked++; if (allow) needs = false; done(allow) }
    }

    private fun show(alerts: DeviceAlerts) {
        val model = NoticesModel({ FakeSettings() }, CoroutineScope(Dispatchers.Unconfined), deviceZone = { "UTC" })
        model.open("g1")
        rule.setContent {
            FamTheme(UiPrefs(), systemDark = false) {
                androidx.compose.runtime.CompositionLocalProvider(LocalDeviceAlerts provides alerts) { NoticesCard(model, "Cedar family") }
            }
        }
    }

    @Test fun alertsOnThisDeviceExplainsThePermissionBeforeAndroidAsks() {
        val a = FakeAlerts(needs = true, allow = true)
        show(a)
        rule.onNodeWithText(DeviceAlertsWords.HELP).assertExists()
        rule.onNodeWithContentDescription(DeviceAlertsWords.LABEL).performClick()
        rule.onNodeWithText(DeviceAlertsWords.PERMISSION).assertExists()
        assertEquals(0, a.asked)
        rule.onNodeWithText("Continue").performClick()
        rule.waitForIdle()
        assertEquals(1, a.asked)
        assertEquals(true, a.on)
        rule.onNodeWithContentDescription(DeviceAlertsWords.LABEL).performClick()
        assertEquals(false, a.on)
    }

    @Test fun refusingThePermissionLeavesAlertsOffAndSaysHow() {
        val a = FakeAlerts(needs = true, allow = false)
        show(a)
        rule.onNodeWithContentDescription(DeviceAlertsWords.LABEL).performClick()
        rule.onNodeWithText("Continue").performClick()
        rule.waitForIdle()
        assertEquals(false, a.on)
        rule.onNodeWithText(DeviceAlertsWords.DENIED).assertExists()
    }

    @Test fun withPermissionAlreadyGivenTheSwitchTurnsThemOnAtOnce() {
        val a = FakeAlerts(needs = false, allow = true)
        show(a)
        rule.onNodeWithContentDescription(DeviceAlertsWords.LABEL).performClick()
        assertEquals(true, a.on)
        assertEquals(0, a.asked)
    }

    @Test fun theSosLockScreenSwitchAppearsOnlyWithAlertsOnAndSendsThePersonToAndroid() {
        val a = FakeAlerts(needs = false, allow = true)
        show(a)
        rule.onNodeWithText(DeviceAlertsWords.SOS_HELP).assertDoesNotExist()
        rule.onNodeWithContentDescription(DeviceAlertsWords.LABEL).performClick()
        rule.onNodeWithText(DeviceAlertsWords.SOS_HELP).assertExists()
        rule.onNodeWithContentDescription(DeviceAlertsWords.SOS).performClick()
        assertEquals(1, a.sosOpened)
    }

    private class FakeLocation(var allowed: Boolean, val allow: Boolean) : DeviceLocation {
        var on = false
        var opened = 0
        override fun isOn() = on
        override fun turnOn(): Boolean { if (!allowed) return false; on = true; return true }
        override fun turnOff() { on = false }
        override fun hasLocation() = allowed
        override fun needsAllTheTime() = true
        override fun requestLocation(done: (Boolean) -> Unit) { if (allow) allowed = true; done(allow) }
        override fun openAllTheTime() { opened++ }
    }

    private fun showLocation(l: DeviceLocation) {
        val model = NoticesModel({ FakeSettings() }, CoroutineScope(Dispatchers.Unconfined), deviceZone = { "UTC" })
        model.open("g1")
        rule.setContent {
            FamTheme(UiPrefs(), systemDark = false) {
                androidx.compose.runtime.CompositionLocalProvider(LocalDeviceLocation provides l) { NoticesCard(model, "Cedar family") }
            }
        }
    }

    @Test fun locationSharingAsksFirstThenPointsToAllowAllTheTime() {
        val l = FakeLocation(allowed = false, allow = true)
        showLocation(l)
        rule.onNodeWithText(DeviceLocationWords.HELP).assertExists()
        rule.onNodeWithContentDescription(DeviceLocationWords.LABEL).performClick()
        rule.onNodeWithText(DeviceLocationWords.ASK).assertExists()
        rule.onNodeWithText("Continue").performClick()
        rule.waitForIdle()
        assertEquals(true, l.on)
        rule.onNodeWithText(DeviceLocationWords.ALL_TIME).assertExists()
        rule.onNodeWithText("Allow all the time").performClick()
        assertEquals(1, l.opened)
    }

    @Test fun refusingLocationKeepsSharingOff() {
        val l = FakeLocation(allowed = false, allow = false)
        showLocation(l)
        rule.onNodeWithContentDescription(DeviceLocationWords.LABEL).performClick()
        rule.onNodeWithText("Continue").performClick()
        rule.waitForIdle()
        assertEquals(false, l.on)
        rule.onNodeWithText(DeviceLocationWords.DENIED).assertExists()
    }
}
