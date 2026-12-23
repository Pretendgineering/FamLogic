package org.famlogic.app.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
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
import org.famlogic.core.widgets.TimelineBody
import org.famlogic.core.widgets.TimelineWidget

/**
 * The Daily Timeline widget for other launchers: what is planned now and next on this person's timeline today, read with
 * this device's own sign-in at each update. It keeps nothing on disk, so losing the sign-in or the right to see the timeline
 * empties it at the next update. It changes nothing; opening it opens FamLogic.
 */
class TimelineWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                val prefs = WidgetPrefs(context)
                for (id in ids) manager.updateAppWidget(id, views(context, read(context, prefs.showTimelineLabels(id)), id))
            } finally {
                pending.finish()
            }
        }
    }

    override fun onDeleted(context: Context, ids: IntArray) = WidgetPrefs(context).forget(ids)

    companion object {
        suspend fun read(context: Context, showLabels: Boolean): TimelineBody {
            val settings = SharedPrefsSettings(context)
            val url = settings.serverUrl ?: return TimelineBody.SignedOut
            val group = settings.activeGroupId ?: return TimelineBody.NoGroup
            val sessions = KeystoreSessionStore(context)
            if (sessions.load() == null) return TimelineBody.SignedOut
            val backend = ApiBackend(url, sessions)
            when (backend.start()) {
                is StartState.SignedIn -> {}
                is StartState.Unreachable -> return TimelineBody.Offline
                else -> return TimelineBody.SignedOut
            }
            return try {
                TimelineWidget.body(backend.timelines.now(group), showLabels)
            } catch (e: ShellProblem) {
                when {
                    e.signedOut -> TimelineBody.SignedOut
                    e.offline -> TimelineBody.Offline
                    else -> TimelineBody.NoAccess
                }
            }
        }

        fun views(context: Context, body: TimelineBody, id: Int): RemoteViews {
            val v = RemoteViews(context.packageName, R.layout.widget_timeline)
            v.setOnClickPendingIntent(
                R.id.timeline_root,
                PendingIntent.getActivity(context, id, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT),
            )
            val day = body as? TimelineBody.Day
            v.setViewVisibility(R.id.timeline_message, if (day == null) View.VISIBLE else View.GONE)
            v.setTextViewText(R.id.timeline_message, TimelineWidget.empty(body))
            v.setViewVisibility(R.id.timeline_now, if (day == null) View.GONE else View.VISIBLE)
            v.setTextViewText(R.id.timeline_now, day?.now.orEmpty())
            v.setViewVisibility(R.id.timeline_next, if (day?.next == null) View.GONE else View.VISIBLE)
            v.setTextViewText(R.id.timeline_next, day?.next.orEmpty())
            return v
        }
    }
}
