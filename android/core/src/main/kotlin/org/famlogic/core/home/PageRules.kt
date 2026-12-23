package org.famlogic.core.home

import java.time.DayOfWeek
import java.time.LocalDateTime

/**
 * Time-of-day Home pages (IDEA-022), the same rules as the web (web/src/home/pagerules.ts). A layout may carry rules that choose which
 * of the person's own pages opens first, by weekday, time of day or the kind of day it is. They only choose a page: they never move a tile,
 * the person can always switch page by hand, and they are applied only when Home opens and when the person returns to it.
 */
data class PageRule(val page: Int, val days: List<String> = emptyList(), val from: String? = null, val to: String? = null, val kind: String? = null)

/** [mode] is "off", "suggest" or "automatic". */
data class PageRules(val mode: String = "off", val rules: List<PageRule> = emptyList())

object PageRulesLogic {
    const val MAX_RULES = 20
    val DAYS: List<Pair<String, String>> = listOf("mon" to "Mon", "tue" to "Tue", "wed" to "Wed", "thu" to "Thu", "fri" to "Fri", "sat" to "Sat", "sun" to "Sun")
    val MODES: List<Pair<String, String>> = listOf("off" to "Off", "suggest" to "Suggest the page", "automatic" to "Open the page")

    private fun dayId(d: DayOfWeek) = DAYS[d.value - 1].first

    private fun minutes(t: String): Int = t.split(":").let { it[0].toInt() * 60 + it[1].toInt() }

    /** Whether one rule holds at a moment on the person's own clock, on a day of the given kind (if known). */
    fun holds(r: PageRule, now: LocalDateTime, kind: String?): Boolean {
        if (r.days.isNotEmpty() && dayId(now.dayOfWeek) !in r.days) return false
        val from = r.from
        val to = r.to
        if (!from.isNullOrEmpty() && !to.isNullOrEmpty()) {
            val at = now.hour * 60 + now.minute
            val a = minutes(from)
            val b = minutes(to)
            // A window that ends before it starts runs past midnight; it is judged by the day it is now.
            val inside = if (a == b) true else if (a < b) at >= a && at < b else at >= a || at < b
            if (!inside) return false
        }
        if (r.kind != null && r.kind != kind) return false
        return true
    }

    /** The page the rules choose now, or null when they are off or none holds. Only pages that exist count. */
    fun pick(rules: PageRules?, now: LocalDateTime, kind: String?, pages: Int): Int? {
        if (rules == null || rules.mode == "off") return null
        return rules.rules.firstOrNull { it.page < pages && holds(it, now, kind) }?.page
    }

    /** Whether any rule needs to know the kind of day, so the day is only asked for when it matters. */
    fun usesKind(rules: PageRules?) = rules != null && rules.mode != "off" && rules.rules.any { it.kind != null }

    /** A new rule for a page: weekdays in the early morning, until the person changes it. */
    fun newRule(page: Int = 0) = PageRule(page, listOf("mon", "tue", "wed", "thu", "fri"), "06:00", "09:00")

    /** Whether a rule has something to hold on; the server refuses one that does not. */
    fun isComplete(r: PageRule) = r.days.isNotEmpty() || (!r.from.isNullOrEmpty() && !r.to.isNullOrEmpty()) || r.kind != null

    /** A rule as words, such as "Mon, Tue, 06:30 to 08:30". */
    fun describe(r: PageRule, kindName: String? = null): String {
        val parts = mutableListOf<String>()
        if (r.days.isNotEmpty()) parts += DAYS.filter { it.first in r.days }.joinToString(", ") { it.second }
        if (!r.from.isNullOrEmpty() && !r.to.isNullOrEmpty()) parts += "${r.from} to ${r.to}"
        if (r.kind != null) parts += kindName ?: "a kind of day"
        return parts.joinToString(", ").ifEmpty { "Needs a day, a time or a kind of day" }
    }

    /** A time typed as HH:MM, or null. */
    fun time(v: String): String? = Regex("^([01]\\d|2[0-3]):[0-5]\\d$").matchEntire(v.trim())?.value
}
