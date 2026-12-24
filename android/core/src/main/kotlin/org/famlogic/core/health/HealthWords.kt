package org.famlogic.core.health

import java.time.Instant
import java.time.ZoneId
import java.time.ZonedDateTime
import java.time.format.DateTimeFormatter
import java.util.Locale
import org.famlogic.core.api.models.HealthEntry

/** What the Health screen says. Values and units are shown exactly as typed, so a number never changes through rounding or conversion. */
data class Metric(val id: String, val label: String, val units: List<String>)

object HealthWords {
    val metrics = listOf(
        Metric("weight", "Weight", listOf("kg", "lb", "st")),
        Metric("height", "Height", listOf("cm", "in", "ft")),
        Metric("blood_pressure", "Blood pressure", listOf("mmHg")),
        Metric("heart_rate", "Heart rate", listOf("bpm")),
        Metric("temperature", "Temperature", listOf("C", "F")),
        Metric("oxygen", "Oxygen", listOf("%")),
    )
    val waterUnits = listOf("ml", "oz", "cups", "L")
    const val PRIVATE = "Only you can see these entries. Not a Group Admin, not a parent, not anyone else in the group."
    const val KEPT_AS_TYPED = "Kept exactly as you type it. Nothing is converted or rounded."

    fun metricLabel(id: String?) = metrics.firstOrNull { it.id == id }?.label ?: id.orEmpty()

    /** The figure and unit as typed, for example "72.5 kg" or "120/80 mmHg". */
    fun figure(e: HealthEntry) = listOf(e.value, e.unit).filter { it.isNotEmpty() }.joinToString(" ")

    fun minutesWords(mins: Long): String {
        val h = mins / 60
        val m = mins % 60
        if (h == 0L) return "$m minutes"
        return if (m == 0L) "$h ${if (h == 1L) "hour" else "hours"}" else "$h h $m min"
    }

    fun sleepWords(e: HealthEntry): String {
        val began = e.startedAt ?: return "Sleep"
        val mins = runCatching { (Instant.parse(e.at).toEpochMilli() - Instant.parse(began).toEpochMilli()) / 60000 }.getOrDefault(0L)
        return (if (e.nap == true) "Nap" else "Sleep") + ", ${minutesWords(mins)}" + (e.quality?.let { ", quality $it of 5" } ?: "")
    }

    fun headline(e: HealthEntry) = when (e.kind) {
        HealthEntry.Kind.measure -> "${metricLabel(e.metric)}: ${figure(e)}"
        HealthEntry.Kind.water -> "Water: ${figure(e)}"
        else -> sleepWords(e)
    }

    /** A local date and time for display. */
    fun whenText(iso: String, zone: ZoneId = ZoneId.systemDefault()): String = runCatching {
        ZonedDateTime.ofInstant(Instant.parse(iso), zone).format(DateTimeFormatter.ofPattern("EEE d MMM, HH:mm", Locale.getDefault()))
    }.getOrDefault(iso)
}
