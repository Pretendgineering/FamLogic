package org.famlogic.core.trips

import java.time.LocalDate
import org.famlogic.core.api.models.TripStop

/** Pure helpers for a trip's itinerary, ported from web/src/trips/itinerary.ts: grouping by day and working out a new order for the server. */
object Itinerary {
    /** [day] is 2026-12-21, or empty for stops with no day yet. */
    data class DayGroup(val day: String, val stops: List<TripStop>)

    /** Where a stop now sits: the server wants every stop once, in order, each with its day. */
    data class Placed(val id: String, val day: String)

    /** Scheduled days in order, then the unscheduled stops; a day with no stops is not listed. */
    fun groupByDay(stops: List<TripStop>): List<DayGroup> {
        val by = LinkedHashMap<String, MutableList<TripStop>>()
        for (s in stops) by.getOrPut(s.day) { mutableListOf() }.add(s)
        val out = by.keys.filter { it.isNotEmpty() }.sorted().map { DayGroup(it, by.getValue(it)) }.toMutableList()
        by[""]?.let { out += DayGroup("", it) }
        return out
    }

    /** Every day from first to last, so a stop can be dropped on an empty day. Empty when undated. */
    fun tripDays(start: String, end: String): List<String> {
        val a = runCatching { LocalDate.parse(start) }.getOrNull() ?: return emptyList()
        val b = runCatching { LocalDate.parse(end) }.getOrNull() ?: return emptyList()
        val out = mutableListOf<String>()
        var d = a
        while (!d.isAfter(b) && out.size < 367) { out += d.toString(); d = d.plusDays(1) }
        return out
    }

    /** Every day of a dated trip plus any other day with stops, in order, then the unscheduled stops. */
    fun shown(stops: List<TripStop>, start: String, end: String): List<DayGroup> {
        val groups = groupByDay(stops)
        val have = groups.associate { it.day to it.stops }
        val days = (tripDays(start, end) + groups.map { it.day }.filter { it.isNotEmpty() }).toSortedSet()
        return days.map { DayGroup(it, have[it].orEmpty()) } + DayGroup("", have[""].orEmpty())
    }

    /**
     * Move one stop to sit before another (or at the end of a day when [before] is empty), on that day. The result lists every stop
     * once, in the order the server keeps: scheduled days first.
     */
    fun moveStop(stops: List<TripStop>, id: String, day: String, before: String): List<Placed> {
        val rest = stops.filter { it.id != id }.map { Placed(it.id, it.day) }.toMutableList()
        var at = if (before.isNotEmpty()) rest.indexOfFirst { it.id == before } else -1
        if (at < 0) {
            // After the last stop of that day, or after the last stop of the days before it.
            var last = -1
            rest.forEachIndexed { i, s -> if (s.day == day || (day.isNotEmpty() && s.day.isNotEmpty() && s.day < day)) last = i }
            at = last + 1
        }
        rest.add(at, Placed(id, day))
        return rest
    }

    /** One place earlier or later; across the edge of a day it joins the neighbour's day. Null at either end. */
    fun nudgeStop(stops: List<TripStop>, id: String, up: Boolean): List<Placed>? {
        val i = stops.indexOfFirst { it.id == id }
        val j = if (up) i - 1 else i + 1
        if (i < 0 || j < 0 || j >= stops.size) return null
        val list = stops.map { Placed(it.id, it.day) }.toMutableList()
        val a = list[i]; val b = list[j]
        if (a.day == b.day) { list[i] = b; list[j] = a; return list }
        return moveStop(stops, id, b.day, if (up) "" else stops[j].id)
    }
}
