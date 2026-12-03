package io.github.pretendgineering.famlogic

import android.content.Context
import java.text.SimpleDateFormat
import java.util.Date
import java.util.Locale

/** The family's clock: "12", "24", or "" for the phone's own choice. Set by the server. */
object Clock {
    @Volatile var style: String = ""
    @Volatile private var phone24 = false

    fun learn(context: Context) { phone24 = android.text.format.DateFormat.is24HourFormat(context) }
    fun is24(context: Context? = null): Boolean = when (style) {
        "12" -> false
        "24" -> true
        else -> context?.let { android.text.format.DateFormat.is24HourFormat(it) } ?: phone24
    }
    /** A time of day: "3:30 PM" or "15:30". */
    fun time(t: Long): String = SimpleDateFormat(if (is24()) "HH:mm" else "h:mm a", Locale.getDefault()).format(Date(t))
    /** Just the hour, for tight spaces: "3pm" or "15". */
    fun hour(t: Long): String = if (is24()) SimpleDateFormat("HH", Locale.getDefault()).format(Date(t))
        else SimpleDateFormat("ha", Locale.getDefault()).format(Date(t)).lowercase()
}
