package org.famlogic.core.safety

import java.time.OffsetDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import kotlinx.coroutines.withTimeoutOrNull
import org.famlogic.core.api.models.SafetyFix
import org.famlogic.core.api.models.SafetyPosition
import org.famlogic.core.api.models.SafetyPositionReport

/** One reading of where this phone is, or nothing when it cannot say soon (no permission, no signal). */
fun interface PositionReader {
    suspend fun read(): SafetyFix?
}

object NoPositionReader : PositionReader {
    override suspend fun read(): SafetyFix? = null
}

/**
 * Where this phone is, for an SOS or a Safe Journey that shares it. The phone only reports readings; the server decides
 * which ones may be shared, so nothing here knows about private places. Two readings are sent, the current one and the
 * one before it, so a person who walks into a hidden place still has a reading from outside it on record.
 */
class PositionBody(var reader: PositionReader = NoPositionReader, private val timeoutMs: Long = 8000) {
    private var previous: SafetyFix? = null

    suspend fun next(): SafetyPositionReport? {
        val now = withTimeoutOrNull(timeoutMs) { runCatching { reader.read() }.getOrNull() } ?: return null
        val body = SafetyPositionReport(position = now, lastKnown = previous)
        previous = now
        return body
    }

    fun clear() { previous = null }
}

object SafetyPositionWords {
    /**
     * Where someone is, in words. A reading older than three minutes is called the last known position, and the line
     * never says why: whether the person is somewhere hidden is nobody else's to know.
     */
    fun line(p: SafetyPosition, zone: ZoneId = ZoneId.systemDefault()): String {
        val spot = "%.5f, %.5f".format(java.util.Locale.ROOT, p.lat, p.lng)
        val near = if (p.accuracyM > 0) ", within about ${p.accuracyM.toLong()} metres" else ""
        val at = runCatching { OffsetDateTime.parse(p.at).atZoneSameInstant(zone).format(DateTimeFormatter.ofPattern("HH:mm")) }.getOrDefault("")
        return if (p.live) "Where they are now: $spot$near, as of $at." else "Last known position: $spot$near, from $at. They may be somewhere else now."
    }
}
