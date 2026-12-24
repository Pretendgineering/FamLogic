package org.famlogic.core.launcher

import java.time.Instant
import java.time.ZoneId

/**
 * The Launcher's guardian rules (spec 06AZ), the same rules as the server's `launcher.Decide`. The
 * Launcher runs them from the last snapshot of the policy and facts the server sent, so a restriction
 * still holds offline (04D). contracts/fixtures/launcher-access.json is the shared set of cases; the
 * server and this file must give the same answers.
 */
object Access {
    const val ALLOWED = "allowed"
    const val BLOCKED = "blocked"
    const val APPROVAL = "approval"
}

data class Window(val days: List<Int> = emptyList(), val start: Int = 0, val end: Int = 0)

data class Condition(
    val kind: String,
    val label: String = "",
    val state: String = "",
    val respKind: String = "",
    val respId: String = "",
)

data class Conditions(val mode: String = "all", val items: List<Condition> = emptyList())

data class AppRule(
    val app: String,
    val label: String = "",
    val access: String = Access.ALLOWED,
    val windows: List<Window> = emptyList(),
    val dailyMinutes: Int = 0,
    val conditions: Conditions? = null,
    /** Where a grown-up put the app: "home", "drawer" or "hidden"; empty is the usual app list. How it is shown, never whether it opens. */
    val place: String = "",
)

data class Bedtime(val enabled: Boolean = false, val start: Int = 0, val end: Int = 0, val windDownMinutes: Int = 0)

data class School(val enabled: Boolean = false, val days: List<Int> = emptyList(), val start: Int = 0, val end: Int = 0, val allowApps: List<String> = emptyList())

data class Policy(
    val default: String = Access.ALLOWED,
    val essentials: List<String> = emptyList(),
    val apps: List<AppRule> = emptyList(),
    val bedtime: Bedtime = Bedtime(),
    val school: School = School(),
    val dailyMinutes: Int = 0,
    /** Set by the server when these rules are a kind of day's. It names no kind; see [forDate]. */
    val day: DayRules? = null,
) {
    /**
     * The policy to use on a local date (yyyy-MM-dd). Rules made for another date are replaced by the usual
     * ones they carry, so a looser day never outlasts its date on a device that could not refresh.
     */
    fun forDate(date: String): Policy {
        val d = day ?: return this
        if (d.date == date) return this
        return copy(bedtime = d.base.bedtime, school = d.base.school, dailyMinutes = d.base.dailyMinutes, day = null)
    }
}

data class BaseRules(val bedtime: Bedtime = Bedtime(), val school: School = School(), val dailyMinutes: Int = 0)

data class DayRules(val date: String, val base: BaseRules)

data class Resp(val kind: String, val id: String, val title: String, val done: Boolean)

data class BlockFact(val label: String)

/** A nil [block] with [timelineKnown] means between blocks; an unknown source fails closed. */
data class Facts(
    val block: BlockFact? = null,
    val timelineKnown: Boolean = false,
    val wake: String = "",
    val resps: List<Resp>? = null,
    val respsKnown: Boolean = false,
)

data class Grant(val kind: String, val app: String = "", val minutes: Int = 0, val until: String = "")

data class Link(val kind: String, val id: String, val title: String)

data class Reason(val code: String, val words: String, val links: List<Link> = emptyList())

data class Decision(
    val app: String,
    val allowed: Boolean,
    val essential: Boolean = false,
    val reasons: List<Reason> = emptyList(),
    val remainingMinutes: Int? = null,
)

data class GlobalState(val bedtime: Boolean = false, val windDown: Boolean = false, val school: Boolean = false)

data class Inputs(
    val now: Instant,
    val zone: ZoneId,
    val facts: Facts = Facts(),
    val used: Map<String, Int> = emptyMap(),
    val usedTotal: Int = 0,
    val grants: List<Grant> = emptyList(),
)

object AccessRules {
    const val BLOCKED = "blocked"
    const val NEEDS_APPROVAL = "needs_approval"
    const val BEDTIME = "bedtime"
    const val SCHOOL_HOURS = "school_hours"
    const val OUTSIDE_TIMES = "outside_allowed_times"
    const val CONDITION = "condition"
    const val ALLOWANCE_USED = "allowance_used"

    private fun clock(i: Inputs): Pair<Int, Int> {
        val l = i.now.atZone(i.zone)
        return (l.dayOfWeek.value - 1) to (l.hour * 60 + l.minute)
    }

    private fun inSpan(min: Int, start: Int, end: Int) = if (start < end) min in start until end else min >= start || min < end

    /** An overnight window belongs to the weekday it began on. */
    fun inWindow(w: Window, day: Int, min: Int): Boolean {
        if (w.start < w.end) return day in w.days && min >= w.start && min < w.end
        if (min >= w.start) return day in w.days
        if (min < w.end) return ((day + 6) % 7) in w.days
        return false
    }

    private fun localDate(i: Inputs) = i.now.atZone(i.zone).toLocalDate().toString()

    fun globalState(policy: Policy, i: Inputs): GlobalState {
        val p = policy.forDate(localDate(i))
        val (day, min) = clock(i)
        var bedtime = false
        var windDown = false
        var school = false
        if (p.bedtime.enabled) {
            bedtime = inSpan(min, p.bedtime.start, p.bedtime.end)
            if (!bedtime && p.bedtime.windDownMinutes > 0) {
                val from = (((p.bedtime.start - p.bedtime.windDownMinutes) % 1440) + 1440) % 1440
                windDown = inSpan(min, from, p.bedtime.start)
            }
        }
        if (p.school.enabled && day in p.school.days) school = min >= p.school.start && min < p.school.end
        return GlobalState(bedtime, windDown, school)
    }

    /** FamLogic itself, the dialer, emergency calls and anything the guardian listed. */
    fun isEssential(p: Policy, app: String) = app.startsWith("org.famlogic.") || app == "emergency" || app == "dialer" || app in p.essentials

    private data class Held(val ok: Boolean, val links: List<Link> = emptyList(), val words: String = "")

    private fun holds(c: Condition, f: Facts): Held = when (c.kind) {
        "timeline_block" -> when {
            !f.timelineKnown -> Held(false, words = "No Timeline is set for this person.")
            f.block == null -> Held(false, words = "It is not in a planned block right now.")
            c.label.isNotEmpty() && !c.label.trim().equals(f.block.label.trim(), ignoreCase = true) -> Held(false, words = "It is not ${c.label} time.")
            else -> Held(true)
        }
        "wake" -> when {
            f.wake.isEmpty() -> Held(false, words = "No Wake Up Clock is set for this person.")
            f.wake != c.state -> Held(false, words = if (c.state == "up") "It is not time to get up yet." else "The Wake Up Clock is not showing ${c.state}.")
            else -> Held(true)
        }
        "responsibility" -> if (!f.respsKnown) {
            Held(false, words = "Today's list could not be checked.")
        } else {
            val matching = (f.resps ?: emptyList()).filter { it.kind == c.respKind && (c.respId.isEmpty() || it.id == c.respId) }
            val undone = matching.filter { !it.done }.map { Link(it.kind, it.id, it.title) }
            when {
                c.respId.isNotEmpty() && matching.isEmpty() -> Held(false, words = "That job is not on today's list.")
                undone.isNotEmpty() -> Held(false, undone, "Today's ${c.respKind} is not finished.")
                else -> Held(true)
            }
        }
        else -> Held(false, words = "A rule this version does not understand keeps this closed.")
    }

    private fun conditionsHold(cs: Conditions, f: Facts): Held {
        if (cs.items.isEmpty()) return Held(true)
        val links = mutableListOf<Link>()
        val words = mutableListOf<String>()
        for (c in cs.items) {
            val h = holds(c, f)
            if (h.ok && cs.mode == "any") return Held(true)
            if (!h.ok) {
                links += h.links
                words += h.words
            }
        }
        if (cs.mode == "any") return Held(false, links, "None of these are true yet: " + words.joinToString(" "))
        if (words.isEmpty()) return Held(true)
        return Held(false, links, words.joinToString(" "))
    }

    private fun active(g: Grant, i: Inputs): Boolean {
        if (g.until.isEmpty()) return true
        return runCatching { i.now.isBefore(Instant.parse(g.until)) }.getOrDefault(false)
    }

    fun decide(policy: Policy, app: String, i: Inputs): Decision {
        val p = policy.forDate(localDate(i))
        if (isEssential(p, app)) return Decision(app, allowed = true, essential = true)
        if (i.grants.any { it.kind == "temporary" && (it.app.isEmpty() || it.app == app) && active(it, i) }) return Decision(app, allowed = true)
        val (day, min) = clock(i)
        val glob = globalState(p, i)
        val rule = p.apps.firstOrNull { it.app == app }
        val reasons = mutableListOf<Reason>()
        when (rule?.access ?: p.default) {
            Access.BLOCKED -> reasons += Reason(BLOCKED, "A grown-up has turned this app off.")
            Access.APPROVAL -> if (i.grants.none { it.kind == "approval" && it.app == app && active(it, i) }) {
                reasons += Reason(NEEDS_APPROVAL, "A grown-up needs to say yes to this app first. You can ask.")
            }
        }
        if (glob.bedtime) reasons += Reason(BEDTIME, "It is bedtime.")
        if (glob.school && app !in p.school.allowApps) reasons += Reason(SCHOOL_HOURS, "This app is off during school hours.")
        if (rule != null && rule.windows.isNotEmpty() && rule.windows.none { inWindow(it, day, min) }) {
            reasons += Reason(OUTSIDE_TIMES, "This app is only for certain times of day.")
        }
        rule?.conditions?.let { cs ->
            val h = conditionsHold(cs, i.facts)
            if (!h.ok) reasons += Reason(CONDITION, h.words, h.links)
        }
        val extra = i.grants.filter { it.kind == "extra_time" && active(it, i) }.sumOf { it.minutes }
        var remaining: Int? = null
        fun tighten(limit: Int, used: Int) {
            val left = maxOf(0, limit + extra - used)
            if (remaining == null || left < remaining!!) remaining = left
        }
        if (rule != null && rule.dailyMinutes > 0) tighten(rule.dailyMinutes, i.used[app] ?: 0)
        if (p.dailyMinutes > 0) tighten(p.dailyMinutes, i.usedTotal)
        if (remaining == 0) reasons += Reason(ALLOWANCE_USED, "Today's time on this device is used up. You can ask for more.")
        return Decision(app, allowed = reasons.isEmpty(), reasons = reasons, remainingMinutes = remaining)
    }
}
