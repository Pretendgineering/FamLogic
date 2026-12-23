package org.famlogic.app.widget

import android.app.Activity
import android.appwidget.AppWidgetManager
import android.content.Intent
import android.os.Bundle
import android.widget.Button
import android.widget.CheckBox
import org.famlogic.app.R

/** Asked once when a Routines widget is placed: whether it may show the routine titles on the home screen. */
class RoutinesWidgetSetup : Activity() {
    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        setResult(RESULT_CANCELED)
        val id = intent?.extras?.getInt(AppWidgetManager.EXTRA_APPWIDGET_ID, AppWidgetManager.INVALID_APPWIDGET_ID) ?: AppWidgetManager.INVALID_APPWIDGET_ID
        if (id == AppWidgetManager.INVALID_APPWIDGET_ID) { finish(); return }
        setContentView(R.layout.widget_routines_setup)
        val titles = findViewById<CheckBox>(R.id.setup_titles)
        titles.isChecked = true
        findViewById<Button>(R.id.setup_done).setOnClickListener {
            WidgetPrefs(this).setShowRoutineTitles(id, titles.isChecked)
            sendBroadcast(Intent(this, RoutinesWidgetProvider::class.java).setAction(AppWidgetManager.ACTION_APPWIDGET_UPDATE).putExtra(AppWidgetManager.EXTRA_APPWIDGET_IDS, intArrayOf(id)))
            setResult(RESULT_OK, Intent().putExtra(AppWidgetManager.EXTRA_APPWIDGET_ID, id))
            finish()
        }
    }
}
