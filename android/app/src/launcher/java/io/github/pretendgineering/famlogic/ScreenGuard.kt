package io.github.pretendgineering.famlogic

import android.app.AppOpsManager
import android.app.usage.UsageEvents
import android.app.usage.UsageStatsManager
import android.content.Context
import android.content.Intent
import android.os.Build
import android.os.Process
import android.provider.Settings
import android.widget.Toast
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.setValue
import org.json.JSONObject
import java.time.LocalDate
import java.time.LocalDateTime
import java.time.ZoneId

/**
 * Screen time on a kids' tablet (FamLogic Launcher). The parents' limits and bedtime come from the
 * server; the tablet counts its own apps' time from Android's usage access, closes an app whose
 * time is up by bringing the Launcher back in front, and greys it out until tomorrow. FamLogic
 * itself never counts. As firm as a home-screen app can be, no firmer: Android's usage access and
 * "display over other apps" must be allowed once, in its own settings.
 */
object ScreenGuard {
    /** Why the last app was closed or refused ("" when nothing was), and which app it was. */
    var stopped by mutableStateOf("")
    var stoppedPkg by mutableStateOf("")
    /** Apps that may not open now (greyed out on the Launcher). */
    var closed by mutableStateOf(setOf<String>())
    var bedtime by mutableStateOf(false)
    /** The parents' settings, as the server last sent them. */
    var settings by mutableStateOf(ScreenRules.Settings())
    var active by mutableStateOf(false)
    private var used: Map<String, Int> = emptyMap()
    private val warned = mutableSetOf<String>()

    fun hasUsageAccess(context: Context): Boolean {
        val ops = context.getSystemService(Context.APP_OPS_SERVICE) as AppOpsManager
        @Suppress("DEPRECATION")
        val mode = if (Build.VERSION.SDK_INT >= 29) ops.unsafeCheckOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), context.packageName)
        else ops.checkOpNoThrow(AppOpsManager.OPSTR_GET_USAGE_STATS, Process.myUid(), context.packageName)
        return mode == AppOpsManager.MODE_ALLOWED
    }

    fun canBringBack(context: Context) = Settings.canDrawOverlays(context)

    /** The server's "screen" settings, for today. */
    fun apply(screen: JSONObject?, kids: Boolean) {
        active = kids && screen != null
        if (screen == null) return
        val apps = screen.optJSONObject("appMinutes")
        val today = LocalDate.now().toString()
        settings = ScreenRules.Settings(
            dailyMinutes = screen.optInt("dailyMinutes"),
            appMinutes = apps?.keys()?.asSequence()?.associateWith { apps.optInt(it) }.orEmpty(),
            school = screen.optJSONObject("school")?.let { ScreenRules.bedtime(it.optString("from"), it.optString("to")) },
            weekend = screen.optJSONObject("weekend")?.let { ScreenRules.bedtime(it.optString("from"), it.optString("to")) },
            extraToday = screen.optJSONObject("extra")?.optInt(today) ?: 0,
        )
    }

    /** Today's minutes per app, from Android's usage events (empty without usage access). */
    fun usageToday(context: Context): Pair<Map<String, Int>, String?> {
        if (!hasUsageAccess(context)) return emptyMap<String, Int>() to null
        val usm = context.getSystemService(Context.USAGE_STATS_SERVICE) as UsageStatsManager
        val start = LocalDate.now().atStartOfDay(ZoneId.systemDefault()).toInstant().toEpochMilli()
        val now = System.currentTimeMillis()
        // What was in front at midnight: the last move before it (a short look back is enough).
        val before = collect(usm, start - 6 * 3_600_000L, start)
        val events = collect(usm, start, now)
        val ms = ScreenRules.usage(events, start, now, setOf(context.packageName), ScreenRules.inFront(before))
        return ms.mapValues { (it.value / 60_000L).toInt() }.filterValues { it > 0 } to ScreenRules.inFront(events)
    }

    @Suppress("DEPRECATION")
    private fun collect(usm: UsageStatsManager, from: Long, to: Long): List<ScreenRules.Event> {
        val out = mutableListOf<ScreenRules.Event>()
        val q = runCatching { usm.queryEvents(from, to) }.getOrNull() ?: return out
        val e = UsageEvents.Event()
        while (q.hasNextEvent()) {
            q.getNextEvent(e)
            when (e.eventType) {
                UsageEvents.Event.MOVE_TO_FOREGROUND -> out += ScreenRules.Event(e.packageName, true, e.timeStamp)
                UsageEvents.Event.MOVE_TO_BACKGROUND -> out += ScreenRules.Event(e.packageName, false, e.timeStamp)
            }
        }
        return out
    }

    /** Whether [pkg] may open now; if not, says why (and returns false). */
    fun mayOpen(context: Context, pkg: String, label: String): Boolean {
        if (!active) return true
        val v = ScreenRules.verdict(pkg, used, LocalDateTime.now(), settings)
        if (v == ScreenRules.Verdict.Open) return true
        stop(pkg, why(v, label))
        Toast.makeText(context, stopped, Toast.LENGTH_LONG).show()
        return false
    }

    private fun why(v: ScreenRules.Verdict, label: String) = when (v) {
        is ScreenRules.Verdict.Bedtime -> "It's bedtime" + (v.until?.let { " until ${it.hour}:%02d".format(it.minute) } ?: "") + ". Only FamLogic is open."
        ScreenRules.Verdict.DayUsed -> "That's today's screen time used up."
        is ScreenRules.Verdict.AppUsed -> "That's today's time on $label used up."
        ScreenRules.Verdict.Open -> ""
    }

    private fun stop(pkg: String, message: String) { stopped = message; stoppedPkg = pkg }

    /**
     * One check: count today's time, grey out what may not open, close the app in front if its
     * time is up (or it's bedtime), and warn 5 minutes before. Returns today's minutes per app.
     */
    fun check(context: Context, labels: Map<String, String>): Map<String, Int> {
        val (minutes, front) = usageToday(context)
        used = minutes
        if (!active) { closed = emptySet(); bedtime = false; return minutes }
        val now = LocalDateTime.now()
        bedtime = ScreenRules.isBedtime(now, settings)
        closed = labels.keys.filter { ScreenRules.verdict(it, minutes, now, settings) != ScreenRules.Verdict.Open }.toSet()
        if (front != null && front != context.packageName && front in labels) {
            val label = labels[front].orEmpty()
            val v = ScreenRules.verdict(front, minutes, now, settings)
            if (v != ScreenRules.Verdict.Open) {
                stop(front, why(v, label))
                bringBack(context)
            } else {
                val left = ScreenRules.minutesLeft(front, minutes, settings)
                val key = "${LocalDate.now()}:$front:${settings.extraToday}"
                if (left != null && left in 1..5 && warned.add(key)) Toast.makeText(context, "$left minutes left on $label today", Toast.LENGTH_LONG).show()
            }
        }
        return minutes
    }

    private fun bringBack(context: Context) {
        runCatching {
            context.startActivity(Intent(context, TvActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_REORDER_TO_FRONT))
        }
    }
}
