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
import org.famlogic.core.tasks.TaskTab
import org.famlogic.core.widgets.ShoppingBody
import org.famlogic.core.widgets.ShoppingWidget

/**
 * The Shopping lists widget for other launchers: what is still to buy on the group's shopping checklist, read with this
 * device's own sign-in at each update. It keeps nothing on disk, so losing the sign-in or the right to see the list
 * empties it at the next update. It cannot tick anything off; opening it opens FamLogic.
 */
class ShoppingWidgetProvider : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        val pending = goAsync()
        CoroutineScope(Dispatchers.IO).launch {
            try {
                val prefs = WidgetPrefs(context)
                for (id in ids) manager.updateAppWidget(id, views(context, read(context, prefs.showShopItems(id)), id))
            } finally {
                pending.finish()
            }
        }
    }

    override fun onDeleted(context: Context, ids: IntArray) = WidgetPrefs(context).forget(ids)

    companion object {
        private val rows = intArrayOf(R.id.shop_line1, R.id.shop_line2, R.id.shop_line3, R.id.shop_line4, R.id.shop_line5, R.id.shop_line6)

        suspend fun read(context: Context, showItems: Boolean): ShoppingBody {
            val settings = SharedPrefsSettings(context)
            val url = settings.serverUrl ?: return ShoppingBody.SignedOut
            val group = settings.activeGroupId ?: return ShoppingBody.NoGroup
            val sessions = KeystoreSessionStore(context)
            if (sessions.load() == null) return ShoppingBody.SignedOut
            val backend = ApiBackend(url, sessions)
            when (backend.start()) {
                is StartState.SignedIn -> {}
                is StartState.Unreachable -> return ShoppingBody.Offline
                else -> return ShoppingBody.SignedOut
            }
            return try {
                ShoppingWidget.body(backend.tasks.list(group, TaskTab.Checklists), showItems)
            } catch (e: ShellProblem) {
                when {
                    e.signedOut -> ShoppingBody.SignedOut
                    e.offline -> ShoppingBody.Offline
                    else -> ShoppingBody.NoAccess
                }
            }
        }

        fun views(context: Context, body: ShoppingBody, id: Int): RemoteViews {
            val v = RemoteViews(context.packageName, R.layout.widget_shopping)
            v.setOnClickPendingIntent(
                R.id.shop_root,
                PendingIntent.getActivity(context, id, Intent(context, MainActivity::class.java), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT),
            )
            val list = body as? ShoppingBody.List
            // With the items hidden the widget says only how many are left; with none to show it says why.
            val message = when {
                list == null -> ShoppingWidget.empty(body)
                list.items.isEmpty() -> ShoppingWidget.countWords(list.open)
                else -> ""
            }
            v.setViewVisibility(R.id.shop_message, if (message.isEmpty()) View.GONE else View.VISIBLE)
            v.setTextViewText(R.id.shop_message, message)
            val lines = list?.items.orEmpty()
            rows.forEachIndexed { i, row ->
                val line = lines.getOrNull(i)
                v.setViewVisibility(row, if (line == null) View.GONE else View.VISIBLE)
                if (line != null) v.setTextViewText(row, line)
            }
            val more = list?.more ?: 0
            v.setViewVisibility(R.id.shop_more, if (more > 0) View.VISIBLE else View.GONE)
            if (more > 0) v.setTextViewText(R.id.shop_more, "$more more in FamLogic")
            return v
        }
    }
}
