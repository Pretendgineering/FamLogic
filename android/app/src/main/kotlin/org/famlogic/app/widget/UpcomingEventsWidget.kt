package org.famlogic.app.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.text.format.DateFormat
import android.view.View
import android.widget.RemoteViews
import java.time.OffsetDateTime
import java.time.ZoneId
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
import org.famlogic.core.widgets.UpcomingBody
import org.famlogic.core.widgets.UpcomingWidget

/**
 * The Upcoming events widget for other launchers: the next few events of the chosen group, read with this device's
 * own sign-in each time it updates. It keeps nothing on disk, so losing the sign-in or the right to see the calendar
 * empties it at the next update. It never changes FamLogic's own Home.
 */
class UpcomingEventsWidget : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                val body = read(context)
                val prefs = WidgetPrefs(context)
                for (id in ids) manager.updateAppWidget(id, views(context, body, prefs.showTitles(id), id))
            } finally {
                pending.finish()
            }
        }
    }

    override fun onDeleted(context: Context, ids: IntArray) = WidgetPrefs(context).forget(ids)

    companion object {
        private val rows = intArrayOf(R.id.upcoming_line1, R.id.upcoming_line2, R.id.upcoming_line3, R.id.upcoming_line4, R.id.upcoming_line5)

        suspend fun read(context: Context): UpcomingBody {
            val settings = SharedPrefsSettings(context)
            val url = settings.serverUrl ?: return UpcomingBody.SignedOut
            val group = settings.activeGroupId ?: return UpcomingBody.NoGroup
            val sessions = KeystoreSessionStore(context)
            if (sessions.load() == null) return UpcomingBody.SignedOut
            val backend = ApiBackend(url, sessions)
            when (backend.start()) {
                is StartState.SignedIn -> {}
                is StartState.Unreachable -> return UpcomingBody.Offline
                else -> return UpcomingBody.SignedOut
            }
            val now = OffsetDateTime.now()
            return try {
                val lines = UpcomingWidget.lines(
                    backend.calendar.occurrences(group, now, now.plusDays(UpcomingWidget.LOOK_AHEAD_DAYS)),
                    now, ZoneId.systemDefault(), DateFormat.is24HourFormat(context), showTitles = true,
                )
                if (lines.isEmpty()) UpcomingBody.Nothing else UpcomingBody.Lines(lines)
            } catch (e: ShellProblem) {
                when {
                    e.signedOut -> UpcomingBody.SignedOut
                    e.offline -> UpcomingBody.Offline
                    else -> UpcomingBody.NoAccess
                }
            }
        }

        fun views(context: Context, body: UpcomingBody, showTitles: Boolean, id: Int): RemoteViews {
            val v = RemoteViews(context.packageName, R.layout.widget_upcoming)
            v.setOnClickPendingIntent(
                R.id.upcoming_root,
                PendingIntent.getActivity(context, id, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT),
            )
            val lines = (body as? UpcomingBody.Lines)?.lines.orEmpty()
            v.setViewVisibility(R.id.upcoming_message, if (lines.isEmpty()) View.VISIBLE else View.GONE)
            v.setTextViewText(R.id.upcoming_message, UpcomingWidget.empty(body))
            rows.forEachIndexed { i, row ->
                val line = lines.getOrNull(i)
                v.setViewVisibility(row, if (line == null) View.GONE else View.VISIBLE)
                if (line != null) v.setTextViewText(row, if (showTitles && line.title != null) line.whenText + "  " + line.title else line.whenText)
            }
            return v
        }
    }
}
