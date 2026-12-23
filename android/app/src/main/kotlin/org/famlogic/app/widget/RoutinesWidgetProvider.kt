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
import org.famlogic.core.widgets.RoutinesBody
import org.famlogic.core.widgets.RoutinesWidget

/**
 * The Routines widget for other launchers: the routines under way for this person and the ones they may start, read with
 * this device's own sign-in at each update. It keeps nothing on disk, so losing the sign-in or the right to see routines
 * empties it at the next update. It cannot start or tick anything; opening it opens FamLogic.
 */
class RoutinesWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                val prefs = WidgetPrefs(context)
                for (id in ids) manager.updateAppWidget(id, views(context, read(context, prefs.showRoutineTitles(id)), id))
            } finally {
                pending.finish()
            }
        }
    }

    override fun onDeleted(context: Context, ids: IntArray) = WidgetPrefs(context).forget(ids)

    companion object {
        private val rows = intArrayOf(R.id.routines_line1, R.id.routines_line2, R.id.routines_line3, R.id.routines_line4)

        suspend fun read(context: Context, showTitles: Boolean): RoutinesBody {
            val settings = SharedPrefsSettings(context)
            val url = settings.serverUrl ?: return RoutinesBody.SignedOut
            val group = settings.activeGroupId ?: return RoutinesBody.NoGroup
            val sessions = KeystoreSessionStore(context)
            if (sessions.load() == null) return RoutinesBody.SignedOut
            val backend = ApiBackend(url, sessions)
            when (backend.start()) {
                is StartState.SignedIn -> {}
                is StartState.Unreachable -> return RoutinesBody.Offline
                else -> return RoutinesBody.SignedOut
            }
            return try {
                val me = backend.groups().firstOrNull { it.groupId == group && !it.archived }?.membershipId ?: return RoutinesBody.NoGroup
                RoutinesWidget.body(backend.routines.book(group, me), showTitles)
            } catch (e: ShellProblem) {
                when {
                    e.signedOut -> RoutinesBody.SignedOut
                    e.offline -> RoutinesBody.Offline
                    else -> RoutinesBody.NoAccess
                }
            }
        }

        fun views(context: Context, body: RoutinesBody, id: Int): RemoteViews {
            val v = RemoteViews(context.packageName, R.layout.widget_routines)
            v.setOnClickPendingIntent(
                R.id.routines_root,
                PendingIntent.getActivity(context, id, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT),
            )
            val lines = (body as? RoutinesBody.Lines)?.lines.orEmpty()
            v.setViewVisibility(R.id.routines_message, if (lines.isEmpty()) View.VISIBLE else View.GONE)
            v.setTextViewText(R.id.routines_message, RoutinesWidget.empty(body))
            rows.forEachIndexed { i, row ->
                val line = lines.getOrNull(i)
                v.setViewVisibility(row, if (line == null) View.GONE else View.VISIBLE)
                if (line != null) v.setTextViewText(row, RoutinesWidget.words(line))
            }
            val more = (body as? RoutinesBody.Lines)?.more ?: 0
            v.setViewVisibility(R.id.routines_more, if (more > 0) View.VISIBLE else View.GONE)
            if (more > 0) v.setTextViewText(R.id.routines_more, "$more more in FamLogic")
            return v
        }
    }
}
