package org.famlogic.app.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.text.format.DateFormat
import android.view.View
import android.widget.RemoteViews
import java.time.Instant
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
import org.famlogic.core.tasks.TaskTab
import org.famlogic.core.widgets.TasksBody
import org.famlogic.core.widgets.TasksWidget

/**
 * The Tasks and chores widget for other launchers: the open tasks and chores assigned to this person in the chosen
 * group, read with this device's own sign-in at each update. It keeps nothing on disk, so losing the sign-in or the right
 * to see tasks empties it at the next update. It cannot tick a task off; opening it opens FamLogic.
 */
class TasksWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                val prefs = WidgetPrefs(context)
                for (id in ids) manager.updateAppWidget(id, views(context, read(context, prefs.showTaskTitles(id)), id))
            } finally {
                pending.finish()
            }
        }
    }

    override fun onDeleted(context: Context, ids: IntArray) = WidgetPrefs(context).forget(ids)

    companion object {
        private val rows = intArrayOf(R.id.tasks_line1, R.id.tasks_line2, R.id.tasks_line3, R.id.tasks_line4, R.id.tasks_line5)

        suspend fun read(context: Context, showTitles: Boolean): TasksBody {
            val settings = SharedPrefsSettings(context)
            val url = settings.serverUrl ?: return TasksBody.SignedOut
            val group = settings.activeGroupId ?: return TasksBody.NoGroup
            val sessions = KeystoreSessionStore(context)
            if (sessions.load() == null) return TasksBody.SignedOut
            val backend = ApiBackend(url, sessions)
            when (backend.start()) {
                is StartState.SignedIn -> {}
                is StartState.Unreachable -> return TasksBody.Offline
                else -> return TasksBody.SignedOut
            }
            return try {
                val me = backend.groups().firstOrNull { it.groupId == group && !it.archived }?.membershipId ?: return TasksBody.NoGroup
                val tasks = backend.tasks.list(group, TaskTab.Tasks) + backend.tasks.list(group, TaskTab.Chores)
                TasksWidget.body(tasks, me, Instant.now(), ZoneId.systemDefault(), DateFormat.is24HourFormat(context), showTitles)
            } catch (e: ShellProblem) {
                when {
                    e.signedOut -> TasksBody.SignedOut
                    e.offline -> TasksBody.Offline
                    else -> TasksBody.NoAccess
                }
            }
        }

        fun views(context: Context, body: TasksBody, id: Int): RemoteViews {
            val v = RemoteViews(context.packageName, R.layout.widget_tasks)
            v.setOnClickPendingIntent(
                R.id.tasks_root,
                PendingIntent.getActivity(context, id, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT),
            )
            val lines = (body as? TasksBody.Lines)?.lines.orEmpty()
            v.setViewVisibility(R.id.tasks_message, if (lines.isEmpty()) View.VISIBLE else View.GONE)
            v.setTextViewText(R.id.tasks_message, TasksWidget.empty(body))
            rows.forEachIndexed { i, row ->
                val line = lines.getOrNull(i)
                v.setViewVisibility(row, if (line == null) View.GONE else View.VISIBLE)
                if (line != null) v.setTextViewText(row, line.dueText + "  " + (line.title ?: line.what))
            }
            val more = (body as? TasksBody.Lines)?.more ?: 0
            v.setViewVisibility(R.id.tasks_more, if (more > 0) View.VISIBLE else View.GONE)
            if (more > 0) v.setTextViewText(R.id.tasks_more, "$more more in FamLogic")
            return v
        }
    }
}
