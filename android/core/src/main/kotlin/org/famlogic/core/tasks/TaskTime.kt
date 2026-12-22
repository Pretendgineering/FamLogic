package org.famlogic.core.tasks

import java.time.Instant
import java.time.LocalDateTime
import java.time.ZoneId
import java.time.format.DateTimeFormatter
import java.time.format.DateTimeParseException
import java.time.format.FormatStyle

/** Due times: typed and shown in the device's time zone, stored by the server as UTC (RFC 3339). */
object TaskTime {
    private val typed = DateTimeFormatter.ofPattern("yyyy-MM-dd HH:mm")

    /** What a person types for a due time, for example `2026-12-24 18:00`. Null for a blank box. */
    fun toServer(local: String, zone: ZoneId = ZoneId.systemDefault()): String? {
        val t = local.trim()
        if (t.isEmpty()) return ""
        return try {
            LocalDateTime.parse(t.replace('T', ' '), typed).atZone(zone).toInstant().toString()
        } catch (_: DateTimeParseException) {
            null
        }
    }

    /** The server's time as the person types it (empty when there is none). */
    fun toLocalInput(iso: String, zone: ZoneId = ZoneId.systemDefault()): String =
        parse(iso)?.atZone(zone)?.format(typed) ?: ""

    /** For a card: `Dec 24, 2026, 6:00 PM`. */
    fun show(iso: String, zone: ZoneId = ZoneId.systemDefault()): String =
        parse(iso)?.atZone(zone)?.format(DateTimeFormatter.ofLocalizedDateTime(FormatStyle.MEDIUM, FormatStyle.SHORT)) ?: ""

    private fun parse(iso: String): Instant? = if (iso.isEmpty()) null else try { Instant.parse(iso) } catch (_: DateTimeParseException) { null }
}
