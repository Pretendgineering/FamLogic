package io.github.pretendgineering.famlogic

import java.time.DayOfWeek
import java.time.LocalDateTime
import java.time.LocalTime

/**
 * The rules a kids' tablet keeps (FamLogic Launcher): how long each app was on screen today,
 * whether it's bedtime, and so whether an app may stay open. Kept apart from Android so they can
 * be tested; the Launcher feeds them the tablet's own usage events and the parents' settings.
 */
object ScreenRules {
    /** A bedtime: from [from] until [to] (the next morning when [to] is earlier). */
    data class Bedtime(val from: LocalTime, val to: LocalTime)

    data class Settings(
        val dailyMinutes: Int = 0, // 0: no daily limit
        val appMinutes: Map<String, Int> = emptyMap(),
        val school: Bedtime? = null, // Sunday to Thursday nights
        val weekend: Bedtime? = null, // Friday and Saturday nights
        val extraToday: Int = 0, // minutes a parent gave today
    )

    /** One app moving to the front or away from it. */
    data class Event(val pkg: String, val foreground: Boolean, val at: Long)

    fun parseTime(s: String?): LocalTime? = runCatching { LocalTime.parse(s.orEmpty()) }.getOrNull()

    fun bedtime(from: String?, to: String?): Bedtime? {
        val f = parseTime(from) ?: return null
        val t = parseTime(to) ?: return null
        return if (f == t) null else Bedtime(f, t)
    }

    /**
     * Milliseconds on screen per app between [start] and [now], from the tablet's events. An app
     * still in front at [now] counts until now; one already in front at [start] counts from
     * [start] (its event came before). Apps in [ignore] (FamLogic itself) never count.
     */
    fun usage(events: List<Event>, start: Long, now: Long, ignore: Set<String>, inFrontAtStart: String? = null): Map<String, Long> {
        val out = mutableMapOf<String, Long>()
        var front: String? = inFrontAtStart
        var since = start
        fun close(at: Long) {
            val p = front ?: return
            if (p !in ignore && at > since) out[p] = (out[p] ?: 0L) + (at - since)
        }
        for (e in events.sortedBy { it.at }) {
            if (e.at < start || e.at > now) continue
            if (e.foreground) {
                close(e.at)
                front = e.pkg
                since = e.at
            } else if (e.pkg == front) {
                close(e.at)
                front = null
                since = e.at
            }
        }
        close(now)
        return out
    }

    /** The app in front at the end of [events] (null if none, or it went away). */
    fun inFront(events: List<Event>): String? {
        var front: String? = null
        for (e in events.sortedBy { it.at }) {
            if (e.foreground) front = e.pkg else if (e.pkg == front) front = null
        }
        return front
    }

    /**
     * Whether [now] is in bedtime. A night belongs to the evening it starts on: Sunday to
     * Thursday evenings are school nights, Friday and Saturday evenings weekends. Early morning
     * belongs to the night before (Monday 6am is Sunday's school night).
     */
    fun isBedtime(now: LocalDateTime, s: Settings): Boolean {
        fun nightKind(day: DayOfWeek) = if (day == DayOfWeek.FRIDAY || day == DayOfWeek.SATURDAY) s.weekend else s.school
        val t = now.toLocalTime()
        // Tonight's (started this evening, or a daytime span today).
        nightKind(now.dayOfWeek)?.let { b ->
            if (b.from < b.to) { if (t >= b.from && t < b.to) return true } else if (t >= b.from) return true
        }
        // Last night's, running on into this morning.
        nightKind(now.dayOfWeek.minus(1))?.let { b -> if (b.from > b.to && t < b.to) return true }
        return false
    }

    sealed class Verdict {
        object Open : Verdict()
        data class Bedtime(val until: LocalTime?) : Verdict()
        object DayUsed : Verdict()
        data class AppUsed(val pkg: String) : Verdict()
    }

    /** Whether [pkg] may be open now, given today's [used] minutes per app. */
    fun verdict(pkg: String, used: Map<String, Int>, now: LocalDateTime, s: Settings): Verdict {
        if (isBedtime(now, s)) {
            val today = if (now.dayOfWeek == DayOfWeek.FRIDAY || now.dayOfWeek == DayOfWeek.SATURDAY) s.weekend else s.school
            val last = if (now.dayOfWeek.minus(1).let { it == DayOfWeek.FRIDAY || it == DayOfWeek.SATURDAY }) s.weekend else s.school
            val until = if (last != null && last.from > last.to && now.toLocalTime() < last.to) last.to else today?.to
            return Verdict.Bedtime(until)
        }
        if (s.dailyMinutes > 0 && used.values.sum() >= s.dailyMinutes + s.extraToday) return Verdict.DayUsed
        val appLimit = s.appMinutes[pkg] ?: 0
        if (appLimit > 0 && (used[pkg] ?: 0) >= appLimit + s.extraToday) return Verdict.AppUsed(pkg)
        return Verdict.Open
    }

    /** Minutes left for [pkg] today (null: no limit applies). */
    fun minutesLeft(pkg: String, used: Map<String, Int>, s: Settings): Int? {
        val left = listOfNotNull(
            if (s.dailyMinutes > 0) s.dailyMinutes + s.extraToday - used.values.sum() else null,
            s.appMinutes[pkg]?.takeIf { it > 0 }?.let { it + s.extraToday - (used[pkg] ?: 0) },
        )
        return left.minOrNull()?.coerceAtLeast(0)
    }
}
