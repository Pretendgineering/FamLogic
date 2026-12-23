package org.famlogic.app.widget

import android.app.Activity
import android.appwidget.AppWidgetManager
import android.content.Intent
import android.os.Bundle
import android.widget.Button
import android.widget.CheckBox
import org.famlogic.app.R

/** Asked once when a Daily Timeline widget is placed: whether it may show what is planned on the home screen. */
class TimelineWidgetSetup : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setResult(RESULT_CANCELED)
        val id = intent?.extras?.getInt(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID) ?: AppWidgetManager.INVALID_APPWIDGET_ID
        if (id == AppWidgetManager.INVALID_APPWIDGET_ID) { finish(); return }
        setContentView(R.layout.widget_timeline_setup)
        val titles = findViewById<CheckBox>(R.id.setup_titles)
        titles.isChecked = true
        findViewById<Button>(R.id.setup_done).setOnClickListener {
            WidgetPrefs(this).setShowTimelineLabels(id, titles.isChecked)
            sendBroadcast(Intent(this, TimelineWidgetProvider::class.java).setAction(AppWidgetManager.ACTION_APPWIDGET_UPDATE).putExtra(AppWidgetManager.EXTRA_APPWIDGET_IDS, intArrayOf(id)))
            setResult(RESULT_OK, Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, id))
            finish()
        }
    }
}
