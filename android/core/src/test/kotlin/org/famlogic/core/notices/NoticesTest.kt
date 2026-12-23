package org.famlogic.core.notices

import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.api.models.MySetting
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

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
    var homes = emptyList<HomeZone>()
    override suspend fun homes(groupId: String) = homes
    override suspend fun list(groupId: String) = all.values.toList()
    override suspend fun set(groupId: String, key: String, value: Any): MySetting { log += "set $key $value"; val n = all.getValue(key).copy(value = value, source = MySetting.Source.choice); all[key] = n; return n }
    override suspend fun reset(groupId: String, key: String): MySetting { log += "reset $key"; val n = all.getValue(key).copy(value = "", source = MySetting.Source.default); all[key] = n; return n }
}

class NoticesTest {
    @Test fun aMuteIsWordedOnlyWhileItRuns() {
        val now = Instant.parse("2026-12-23T10:00:00Z")
        assertNull(NoticeWords.muteEnd("", now))
        assertNull(NoticeWords.muteEnd("2026-12-23T09:00:00Z", now))
        assertTrue(NoticeWords.muteEnd("2026-12-23T11:00:00Z", now)!!.isNotEmpty())
        assertTrue(NoticeWords.clockOk("21:30"))
        assertFalse(NoticeWords.clockOk("25:00"))
        assertFalse(NoticeWords.clockOk("9:30"))
    }

    @Test fun quietHoursUseTheHomeZoneAndAskWhenHomesDisagree() {
        val b = FakeSettings().apply { homes = listOf(HomeZone("Cedar house", "America/Chicago")) }
        val m = NoticesModel({ b }, CoroutineScope(Dispatchers.Unconfined), deviceZone = { "Europe/London" })
        m.open("g1")
        m.quiet(true)
        assertEquals(listOf("set notice.timezone America/Chicago", "set notice.quiet.enabled true"), b.log.takeLast(2))
        val c = FakeSettings().apply { homes = listOf(HomeZone("Cedar house", "America/Chicago"), HomeZone("Lake cabin", "America/Denver")) }
        val n = NoticesModel({ c }, CoroutineScope(Dispatchers.Unconfined), deviceZone = { "Europe/London" })
        n.open("g1")
        n.quiet(true)
        assertEquals(2, n.state.value.homeChoices!!.size)
        assertTrue(c.log.none { it.startsWith("set notice.quiet.enabled") })
        n.chooseZone("America/Denver")
        assertEquals(listOf("set notice.timezone America/Denver", "set notice.quiet.enabled true"), c.log.takeLast(2))
        assertEquals(null, n.state.value.homeChoices)
    }

    @Test fun choicesAreSavedOneAtATimeAndTheZoneFollowsTheDeviceWhenQuietHoursStart() {
        val b = FakeSettings()
        val m = NoticesModel({ b }, CoroutineScope(Dispatchers.Unconfined), deviceZone = { "Europe/London" })
        m.open("g1")
        assertEquals("all", m.text("notice.mode"))
        assertTrue(m.locked("notice.preview"))
        m.put("notice.mode", "important")
        assertEquals("set notice.mode important", b.log.last())
        m.muteFor(3_600_000, Instant.parse("2026-12-23T10:00:00Z"))
        assertEquals("set notice.mute_until 2026-12-23T11:00:00Z", b.log.last())
        m.reset("notice.mute_until")
        assertEquals("reset notice.mute_until", b.log.last())
        m.quiet(true)
        assertEquals(listOf("set notice.timezone Europe/London", "set notice.quiet.enabled true"), b.log.takeLast(2))
        m.editQuiet("21:30", "6:00")
        assertFalse(m.quietReady())
        m.saveQuietTimes()
        assertEquals("Enter the times as hours and minutes, such as 21:30.", m.state.value.error)
        m.editQuiet("21:30", "06:30")
        m.saveQuietTimes()
        assertEquals(listOf("set notice.quiet.start 21:30", "set notice.quiet.end 06:30"), b.log.takeLast(2))
        m.put("profiles.size_reminders", false)
        assertEquals(false, m.value("profiles.size_reminders"))
    }
}
