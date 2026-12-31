package io.github.pretendgineering.famlogic.launcher

import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import io.github.pretendgineering.famlogic.*
import java.text.SimpleDateFormat
import java.util.Calendar
import java.util.Date
import java.util.Locale
import org.json.JSONArray
import org.json.JSONObject

// Small helpers for reading and writing what the server sends.

internal fun time(ms: Long) = Clock.time(ms)

/** "07:30" as the TV's own clock shows times ("7:30 AM"). */
internal fun clock(hhmm: String): String {
    val (h, m) = hhmm.split(":").map { it.toIntOrNull() ?: 0 }.let { it.getOrElse(0) { 0 } to it.getOrElse(1) { 0 } }
    return time(Calendar.getInstance().apply { set(Calendar.HOUR_OF_DAY, h); set(Calendar.MINUTE, m) }.timeInMillis)
}

internal fun objs(a: JSONArray?) = (0 until (a?.length() ?: 0)).map { a!!.getJSONObject(it) }

internal fun strs(a: JSONArray?) = (0 until (a?.length() ?: 0)).map { a!!.getString(it) }

/** The family's people (not displays, not members who don't use the app), by id. */
internal fun boardNames(board: JSONObject?): Map<String, String> =
    objs(board?.optJSONObject("members")?.optJSONArray("members"))
        .filter { it.optString("access") != "display" && it.optString("role") != "dependent" }.associate { it.optString("id") to it.optString("name") }

internal fun todayIso(): String = SimpleDateFormat("yyyy-MM-dd", Locale.US).format(Date())
