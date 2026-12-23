package org.famlogic.app.widget

import android.app.PendingIntent
import android.appwidget.AppWidgetManager
import android.appwidget.AppWidgetProvider
import android.content.Context
import android.content.Intent
import android.widget.RemoteViews
import org.famlogic.app.MainActivity
import org.famlogic.app.R

/**
 * The Quick Add widget for other launchers: one tap opens FamLogic's Quick add. It reads nothing from the server and
 * shows nothing of the group, so there is nothing to hide or to lose; what is typed is checked and saved by the app after
 * it opens, with the same permissions as everywhere else.
 */
class QuickAddWidget : AppWidgetProvider() {
    override fun onUpdate(context: Context, manager: AppWidgetManager, ids: IntArray) {
        for (id in ids) {
            val open = Intent(context, MainActivity::class.java)
                .putExtra(MainActivity.OPEN, "quick")
                .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP or Intent.FLAG_ACTIVITY_CLEAR_TOP)
            val v = RemoteViews(context.packageName, R.layout.widget_quickadd)
            v.setOnClickPendingIntent(R.id.quickadd_root, PendingIntent.getActivity(context, id, open, PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT))
            manager.updateAppWidget(id, v)
        }
    }
}
