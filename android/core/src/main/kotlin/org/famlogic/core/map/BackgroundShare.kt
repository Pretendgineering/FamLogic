package org.famlogic.core.map

import java.time.OffsetDateTime
import kotlinx.coroutines.CancellationException
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.api.models.LocationReading
import org.famlogic.core.api.models.LocationSettings
import org.famlogic.core.api.models.SafetyFix
import org.famlogic.core.api.models.SafetySos
import org.famlogic.core.safety.PositionBody
import org.famlogic.core.safety.PositionReader
import org.famlogic.core.safety.SafetyBackend

/**
 * One round of sharing this phone's position while the app is closed. The phone only reports readings: who may see
 * them, how rough they are, private zones, pauses and end times are all decided by the server, which drops a reading
 * it should not keep and says so. The phone adds one rule of its own, never to look where nobody could use the answer:
 * it reads the location only when a group has sharing switched on and not paused, or when my own SOS is active.
 */
class BackgroundShare(
    private val map: () -> MapBackend?,
    private val safety: () -> SafetyBackend?,
    private val groups: suspend () -> List<GroupMembership>,
    private val read: suspend () -> PhoneFix?,
    private val now: () -> OffsetDateTime = { OffsetDateTime.now() },
) {
    /** What happened and when to look again. [collecting] is false when nothing was read. */
    data class Round(val delayMs: Long, val reported: Int, val kept: Int, val collecting: Boolean, val sos: Boolean = false)

    private val sosPositions = PositionBody(timeoutMs = 1000)

    suspend fun round(): Round {
        val mine = try { groups().filter { !it.archived && !it.suspended && it.deletionState == GroupMembership.DeletionState.DeletionNone } } catch (e: CancellationException) { throw e } catch (_: Exception) { return Round(RETRY_MS, 0, 0, false) }
        val sosOf = ownActiveSos(mine)
        val active = mine.filter { g -> isActive(g.groupId) }
        if (sosOf.isEmpty() && active.isEmpty()) {
            sosPositions.clear()
            return Round(IDLE_MS, 0, 0, false)
        }
        val fix = try { read() } catch (e: CancellationException) { throw e } catch (_: Exception) { null }
            ?: return Round(if (sosOf.isNotEmpty()) SOS_MS else NORMAL_MS, 0, 0, false, sosOf.isNotEmpty())
        var reported = 0
        var kept = 0
        val b = map()
        for (g in active) {
            val bm = b ?: break
            reported++
            val ok = try { bm.report(g.groupId, LocationReading(fix.lat, fix.lng, fix.accuracyM, fix.batteryPercent, fix.charging)) } catch (e: CancellationException) { throw e } catch (_: Exception) { false }
            if (ok) kept++
        }
        if (sosOf.isNotEmpty()) {
            sosPositions.reader = PositionReader { SafetyFix(fix.lat, fix.lng, fix.accuracyM, now().toString()) }
            val body = sosPositions.next()
            val s = safety()
            if (body != null && s != null) for ((group, sos) in sosOf) {
                try { s.shareSosPosition(group, sos.id, body) } catch (e: CancellationException) { throw e } catch (_: Exception) {}
            }
        } else sosPositions.clear()
        // A server that kept nothing is told apart from one that could not be reached: wait longer, look again.
        val delay = when {
            sosOf.isNotEmpty() -> SOS_MS
            reported > 0 && kept == 0 -> IDLE_MS
            else -> NORMAL_MS
        }
        return Round(delay, reported, kept, true, sosOf.isNotEmpty())
    }

    private suspend fun ownActiveSos(mine: List<GroupMembership>): List<Pair<String, SafetySos>> {
        val s = safety() ?: return emptyList()
        val out = mutableListOf<Pair<String, SafetySos>>()
        for (g in mine) {
            val list = try { s.sos(g.groupId) } catch (e: CancellationException) { throw e } catch (_: Exception) { continue }
            list.firstOrNull { it.state == SafetySos.State.active && !it.practice && it.subjectId == g.membershipId }?.let { out += g.groupId to it }
        }
        return out
    }

    private suspend fun isActive(groupId: String): Boolean {
        val m = map() ?: return false
        val s = try { m.settings(groupId) } catch (e: CancellationException) { throw e } catch (_: Exception) { return false }
        return shares(s, now())
    }

    companion object {
        const val SOS_MS = 15_000L
        const val NORMAL_MS = 5 * 60_000L
        const val IDLE_MS = 10 * 60_000L
        const val RETRY_MS = 2 * 60_000L

        /** Sharing is on, not paused, and not past its end time. The server still has the last word on every reading. */
        fun shares(s: LocationSettings, at: OffsetDateTime): Boolean {
            if (!s.enabled) return false
            if (MapWords.paused(s, at)) return false
            if (s.mode == LocationSettings.Mode.until) {
                val end = runCatching { OffsetDateTime.parse(s.until) }.getOrNull() ?: return false
                if (!end.isAfter(at)) return false
            }
            return true
        }
    }
}
