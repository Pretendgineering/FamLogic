package io.github.pretendgineering.famlogic

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.widget.Toast
import androidx.core.app.NotificationCompat
import androidx.core.app.NotificationManagerCompat
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext

/**
 * Putting an alert off: two buttons on alerts that are something to do or answer. The server
 * keeps it and sends it again later, unless it's been dealt with by then (snooze.go).
 */
object Snooze {
    /** What the server is asked for, and the button's words. */
    val choices = listOf("hour" to "Snooze 1 hour", "tomorrow" to "Until tomorrow")

    /** The same alerts the server allows. */
    fun can(e: AppEvent): Boolean = when (e.type) {
        "reminder", "ask_parent", "place_prompt", "board" -> true
        "chore" -> e.kind in listOf("new", "due", "barter")
        "reward" -> e.kind == "asked"
        else -> false
    }

    fun addButtons(context: Context, b: NotificationCompat.Builder, e: AppEvent, notificationId: Int) {
        if (!can(e)) return
        choices.forEach { (until, label) ->
            // The action tells the two buttons' intents apart; the request code, one alert's from another's.
            val intent = Intent(context, SnoozeReceiver::class.java).setAction("snooze.$until")
                .putExtra(SnoozeReceiver.EXTRA_EVENT, e.id).putExtra(SnoozeReceiver.EXTRA_UNTIL, until)
                .putExtra(SnoozeReceiver.EXTRA_NOTIFICATION, notificationId)
            b.addAction(0, label, PendingIntent.getBroadcast(context, notificationId, intent,
                PendingIntent.FLAG_UPDATE_CURRENT or PendingIntent.FLAG_IMMUTABLE))
        }
    }

    fun said(until: String, at: Long): String =
        if (until == "tomorrow") "Coming back in the morning, at ${Clock.time(at)}" else "Coming back at ${Clock.time(at)}"
}

class SnoozeReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        val event = intent.getLongExtra(EXTRA_EVENT, 0)
        val until = intent.getStringExtra(EXTRA_UNTIL) ?: return
        val prefs = Prefs(context)
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                // The alert only goes once the server has it, so none is lost without a connection.
                val said = runCatching { Api(prefs.serverUrl, prefs.token).snooze(event, until) }.fold(
                    onSuccess = {
                        NotificationManagerCompat.from(context).cancel(intent.getIntExtra(EXTRA_NOTIFICATION, 0))
                        Snooze.said(until, it)
                    },
                    onFailure = { if (it is ApiException) "Couldn't snooze: ${it.message}" else "Couldn't snooze: no connection to your server" },
                )
                withContext(Dispatchers.Main) { Toast.makeText(context, said, Toast.LENGTH_LONG).show() }
            } finally {
                pending.finish()
            }
        }
    }

    companion object {
        const val EXTRA_EVENT = "event"
        const val EXTRA_UNTIL = "until"
        const val EXTRA_NOTIFICATION = "notification"
    }
}
