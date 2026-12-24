package org.famlogic.core.map

import java.time.OffsetDateTime
import kotlinx.coroutines.test.runTest
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.LocationReading
import org.famlogic.core.api.models.LocationSettings
import org.famlogic.core.api.models.SafetyPositionReport
import org.famlogic.core.api.models.SafetySos
import org.famlogic.core.safety.SafetyBackend
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Test

class BackgroundShareTest {
    private val now = OffsetDateTime.parse("2026-12-24T12:00:00Z")

    private fun member(group: String, archived: Boolean = false) = GroupMembership(
        groupId = group, groupName = "Cedar", membershipId = "m_$group", displayName = "Sam", isGroupAdmin = false, archived = archived, suspended = false, deletionState = GroupMembership.DeletionState.DeletionNone,
    )

    private fun settings(enabled: Boolean = true, paused: String = "", mode: LocationSettings.Mode = LocationSettings.Mode.indefinite, until: String = "") = LocationSettings(
        enabled = enabled, audience = LocationSettings.Audience.everyone, viewers = emptyList(), precision = LocationSettings.Precision.exact,
        mode = mode, until = until, history = false, pausedUntil = paused, sharing = enabled,
    )

    private class FakeMap(val by: Map<String, LocationSettings>, val keep: Boolean = true) : MapBackend by NoMapBackend {
        val reports = mutableListOf<Pair<String, LocationReading>>()
        override suspend fun settings(groupId: String) = by.getValue(groupId)
        override suspend fun report(groupId: String, reading: LocationReading): Boolean { reports += groupId to reading; return keep }
    }

    private class FakeSafety(val sos: List<SafetySos> = emptyList()) : SafetyBackend {
        val shared = mutableListOf<Pair<String, SafetyPositionReport>>()
        override suspend fun sos(groupId: String) = sos
        override suspend fun shareSosPosition(groupId: String, sosId: String, report: SafetyPositionReport): SafetySos { shared += sosId to report; return sos.first() }
    }

    private fun sos(subject: String, state: SafetySos.State = SafetySos.State.active, practice: Boolean = false) = SafetySos(
        id = "sos_1", subject = "Sam", subjectId = subject, note = "", practice = practice, state = state,
        at = "", lastSentAt = "", resolvedAt = "", recipients = emptyList(),
    )

    private fun share(map: FakeMap, safety: FakeSafety = FakeSafety(), groups: List<GroupMembership> = listOf(member("g1")), reads: MutableList<Int> = mutableListOf(), fix: PhoneFix? = PhoneFix(51.5, -0.1, 12.0, 80, false)) =
        BackgroundShare({ map }, { safety }, { groups }, { reads += 1; fix }, { now })

    @Test fun nothingIsReadWhenNoGroupIsSharingAndNoSosIsActive() = runTest {
        val reads = mutableListOf<Int>()
        val m = FakeMap(mapOf("g1" to settings(enabled = false)))
        val r = share(m, reads = reads).round()
        assertFalse(r.collecting)
        assertTrue(reads.isEmpty())
        assertTrue(m.reports.isEmpty())
        assertEquals(BackgroundShare.IDLE_MS, r.delayMs)
    }

    @Test fun aPausedOrEndedShareIsNotRead() = runTest {
        val paused = settings(paused = "2026-12-24T13:00:00Z")
        val ended = settings(mode = LocationSettings.Mode.until, until = "2026-12-24T11:00:00Z")
        val open = settings(mode = LocationSettings.Mode.until, until = "2026-12-24T18:00:00Z")
        assertFalse(BackgroundShare.shares(paused, now))
        assertFalse(BackgroundShare.shares(ended, now))
        assertTrue(BackgroundShare.shares(open, now))
        assertTrue(BackgroundShare.shares(settings(), now))
        assertFalse(BackgroundShare.shares(settings(mode = LocationSettings.Mode.until, until = "not a time"), now))
    }

    @Test fun oneReadingGoesToEveryGroupThatIsSharingAndOnlyThose() = runTest {
        val reads = mutableListOf<Int>()
        val m = FakeMap(mapOf("g1" to settings(), "g2" to settings(enabled = false), "g3" to settings()))
        val r = share(m, groups = listOf(member("g1"), member("g2"), member("g3"), member("g4", archived = true)), reads = reads).round()
        assertEquals(1, reads.size)
        assertEquals(listOf("g1", "g3"), m.reports.map { it.first })
        assertEquals(2, r.kept)
        assertEquals(BackgroundShare.NORMAL_MS, r.delayMs)
        assertEquals(80, m.reports.first().second.batteryPercent)
    }

    @Test fun aServerThatKeepsNothingMakesThePhoneWaitLonger() = runTest {
        val r = share(FakeMap(mapOf("g1" to settings()), keep = false)).round()
        assertEquals(1, r.reported)
        assertEquals(0, r.kept)
        assertEquals(BackgroundShare.IDLE_MS, r.delayMs)
    }

    @Test fun noFixSendsNothingAndTriesAgainSoon() = runTest {
        val m = FakeMap(mapOf("g1" to settings()))
        val r = share(m, fix = null).round()
        assertTrue(m.reports.isEmpty())
        assertFalse(r.collecting)
        assertEquals(BackgroundShare.NORMAL_MS, r.delayMs)
    }

    @Test fun myOwnActiveSosSharesEveryFifteenSecondsEvenWhenSharingIsOff() = runTest {
        val m = FakeMap(mapOf("g1" to settings(enabled = false)))
        val s = FakeSafety(listOf(sos("m_g1")))
        val b = share(m, s)
        val r = b.round()
        assertTrue(r.sos)
        assertEquals(BackgroundShare.SOS_MS, r.delayMs)
        assertTrue(m.reports.isEmpty())
        assertEquals(1, s.shared.size)
        assertEquals(51.5, s.shared.first().second.position!!.lat, 0.0)
        assertNull(s.shared.first().second.lastKnown)
        b.round()
        assertEquals(51.5, s.shared.last().second.lastKnown!!.lat, 0.0)
    }

    @Test fun anotherPersonsSosAPracticeSosAndAnEndedSosNeverMakeThePhoneShare() = runTest {
        for (x in listOf(sos("m_other"), sos("m_g1", practice = true), sos("m_g1", state = SafetySos.State.resolved))) {
            val reads = mutableListOf<Int>()
            val r = share(FakeMap(mapOf("g1" to settings(enabled = false))), FakeSafety(listOf(x)), reads = reads).round()
            assertFalse(r.collecting)
            assertTrue(reads.isEmpty())
        }
    }

    @Test fun aLostConnectionForTheGroupListTriesAgainInTwoMinutes() = runTest {
        val b = BackgroundShare({ FakeMap(emptyMap()) }, { FakeSafety() }, { throw java.io.IOException("offline") }, { PhoneFix(1.0, 1.0) }, { now })
        assertEquals(BackgroundShare.RETRY_MS, b.round().delayMs)
    }
}
