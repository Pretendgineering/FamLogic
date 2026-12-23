package org.famlogic.app.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.os.SystemClock
import android.view.View
import android.widget.RemoteViews
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import org.famlogic.app.MainActivity
import org.famlogic.app.R
import org.famlogic.app.SharedPrefsSettings
import org.famlogic.core.session.ApiBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.session.StartState
import org.famlogic.core.store.KeystoreSessionStore
import org.famlogic.core.widgets.TimersBody
import org.famlogic.core.widgets.TimersWidget

/**
 * The Timers widget for other launchers: the countdown timers running or paused, read with this device's own sign-in at
 * each update; a running one counts down on its own between updates. It keeps nothing on disk, so losing the sign-in or the right to see timers
 * empties it at the next update. It cannot start, pause or stop anything; opening it opens FamLogic.
 */
class TimersWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                val prefs = WidgetPrefs(context)
                for (id in ids) manager.updateAppWidget(id, views(context, read(context, prefs.showTimerNames(id)), id))
            } finally {
                pending.finish()
            }
        }
    }

    override fun onDeleted(context: Context, ids: IntArray) = WidgetPrefs(context).forget(ids)

    companion object {
        private class Row(val row: Int, val name: Int, val clock: Int, val paused: Int)

        suspend fun read(context: Context, showNames: Boolean): TimersBody {
            val settings = SharedPrefsSettings(context)
            val url = settings.serverUrl ?: return TimersBody.SignedOut
            val group = settings.activeGroupId ?: return TimersBody.NoGroup
            val sessions = KeystoreSessionStore(context)
            if (sessions.load() == null) return TimersBody.SignedOut
            val backend = ApiBackend(url, sessions)
            when (backend.start()) {
                is StartState.SignedIn -> {}
                is StartState.Unreachable -> return TimersBody.Offline
                else -> return TimersBody.SignedOut
            }
            return try {
                TimersWidget.body(backend.timers.list(group), java.time.Instant.now(), showNames)
            } catch (e: ShellProblem) {
                when {
                    e.signedOut -> TimersBody.SignedOut
                    e.offline -> TimersBody.Offline
                    else -> TimersBody.NoAccess
                }
            }
        }

        fun views(context: Context, body: TimersBody, id: Int): RemoteViews {
            val v = RemoteViews(context.packageName, R.layout.widget_timers)
            v.setOnClickPendingIntent(
                R.id.timers_root,
                PendingIntent.getActivity(context, id, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT),
            )
            val lines = (body as? TimersBody.Lines)?.lines.orEmpty()
            v.setViewVisibility(R.id.timers_message, if (lines.isEmpty()) View.VISIBLE else View.GONE)
            v.setTextViewText(R.id.timers_message, TimersWidget.empty(body))
            val ids = listOf(
                Row(R.id.timers_row1, R.id.timers_name1, R.id.timers_clock1, R.id.timers_paused1),
                Row(R.id.timers_row2, R.id.timers_name2, R.id.timers_clock2, R.id.timers_paused2),
                Row(R.id.timers_row3, R.id.timers_name3, R.id.timers_clock3, R.id.timers_paused3),
            )
            ids.forEachIndexed { i, row ->
                val line = lines.getOrNull(i)
                v.setViewVisibility(row.row, if (line == null) View.GONE else View.VISIBLE)
                if (line == null) return@forEachIndexed
                v.setTextViewText(row.name, line.name ?: "Timer")
                // A running timer counts down on its own between updates, from the instant it ends.
                v.setViewVisibility(row.clock, if (line.running) View.VISIBLE else View.GONE)
                v.setViewVisibility(row.paused, if (line.running) View.GONE else View.VISIBLE)
                if (line.running) {
                    v.setChronometerCountDown(row.clock, true)
                    v.setChronometer(row.clock, SystemClock.elapsedRealtime() + (line.endsAtMs - System.currentTimeMillis()), null, true)
                } else {
                    v.setTextViewText(row.paused, TimersWidget.paused(line))
                }
            }
            val more = (body as? TimersBody.Lines)?.more ?: 0
            v.setViewVisibility(R.id.timers_more, if (more > 0) View.VISIBLE else View.GONE)
            if (more > 0) v.setTextViewText(R.id.timers_more, "$more more in FamLogic")
            return v
        }
    }
}
