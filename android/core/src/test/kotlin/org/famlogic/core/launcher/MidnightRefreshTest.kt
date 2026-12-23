package org.famlogic.core.launcher

import java.time.Instant
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import org.famlogic.core.session.ShellProblem
import org.junit.Assert.assertEquals
import org.junit.Assert.assertTrue
import org.junit.Test

/** The device asks for the new day's rules when its own date moves on, for a stricter day as much as a looser one. */
class MidnightRefreshTest {
    private class Backend(var fail: Boolean = false, var bedtimeStarts: Int = 1230) : LauncherBackend {
        var asked = 0
        var at: Instant = Instant.parse("2026-12-26T00:05:00Z")
        override suspend fun devices(groupId: String) = emptyList<DeviceInfo>()
        override suspend fun ask(groupId: String, deviceId: String, kind: String, app: String, label: String, minutes: Int) {}
        override suspend fun evaluate(groupId: String, deviceId: String, apps: List<String>, usage: Map<String, Int>): Snapshot {
            asked++
            if (fail) throw ShellProblem("Cannot reach the server.", false)
            return snap(Bedtime(true, bedtimeStarts, 420, 30), at)
        }
    }

    companion object {
        fun snap(b: Bedtime, taken: Instant, zone: String = "UTC", day: DayRules? = null) = Snapshot(
            "g1", "d1", "Casey tablet", true, zone, "launch", Policy(bedtime = b, day = day), 1, Facts(), emptyList(), emptyMap(), 0, taken,
        )
    }

    private fun model(backend: Backend, held: Snapshot, clock: () -> Instant): LauncherModel {
        val store = MemoryLauncherStore()
        store.save(held)
        store.choose("g1", "d1")
        return LauncherModel({ backend }, store, CoroutineScope(Dispatchers.Unconfined), clock)
    }

    @Test fun `the same day asks for nothing`() {
        val b = Backend()
        var now = Instant.parse("2026-12-25T10:00:00Z")
        val m = model(b, snap(Bedtime(), now)) { now }
        m.tick(); now = Instant.parse("2026-12-25T23:59:00Z"); m.tick()
        assertEquals(0, b.asked)
    }

    @Test fun `a new local date asks once and a stricter day arrives`() {
        val b = Backend(bedtimeStarts = 1000)
        var now = Instant.parse("2026-12-25T10:00:00Z")
        val m = model(b, snap(Bedtime(true, 1380, 420, 0), now)) { now }
        now = Instant.parse("2026-12-26T00:01:00Z")
        m.tick(); m.tick(); m.tick()
        assertEquals(1, b.asked)
        assertEquals(1000, m.state.value.snapshot!!.policy.bedtime.start)
    }

    @Test fun `a failed ask is tried again at the next tick and online catches up`() {
        val b = Backend(fail = true)
        var now = Instant.parse("2026-12-25T10:00:00Z")
        val m = model(b, snap(Bedtime(), now)) { now }
        now = Instant.parse("2026-12-26T08:00:00Z")
        m.tick(); m.tick()
        assertEquals(2, b.asked)
        assertTrue(m.state.value.stale)
        b.fail = false
        m.tick()
        assertEquals(3, b.asked)
        assertEquals(false, m.state.value.stale)
        m.tick()
        assertEquals(3, b.asked)
    }

    @Test fun `a time zone change moves the date`() {
        val b = Backend()
        // 23:30 in London on the 25th is already the 26th in Sydney.
        val taken = Instant.parse("2026-12-25T23:30:00Z")
        val m = model(b, snap(Bedtime(), taken, zone = "Europe/London")) { taken }
        m.tick()
        assertEquals(0, b.asked)
        val m2 = model(b, snap(Bedtime(), taken, zone = "Australia/Sydney").copy(takenAt = Instant.parse("2026-12-25T10:00:00Z"))) { taken }
        m2.tick()
        assertEquals(1, b.asked)
    }

    @Test fun `rules made for another date are asked for even if taken today`() {
        val b = Backend()
        val now = Instant.parse("2026-12-26T09:00:00Z")
        val day = DayRules("2026-12-25", BaseRules())
        val m = model(b, snap(Bedtime(), now, day = day)) { now }
        m.tick()
        assertEquals(1, b.asked)
    }
}
