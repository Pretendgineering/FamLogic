package org.famlogic.app.widget

import android.content.Context

/** Each widget's own settings, kept on this device and dropped when the widget is removed. */
class WidgetPrefs(context: Context) {
    private val p = context.getSharedPreferences("famlogic.widgets", Context.MODE_PRIVATE)

    fun showTitles(id: Int) = p.getBoolean("titles.$id", true)
    fun setShowTitles(id: Int, on: Boolean) { p.edit().putBoolean("titles.$id", on).apply() }
    fun forget(ids: IntArray) { p.edit().apply { ids.forEach { remove("titles.$it"); remove("task_titles.$it"); remove("shop_items.$it"); remove("routine_titles.$it"); remove("timer_names.$it"); remove("timeline_labels.$it") } }.apply() }
    fun showTimelineLabels(id: Int) = p.getBoolean("timeline_labels.$id", true)
    fun setShowTimelineLabels(id: Int, on: Boolean) { p.edit().putBoolean("timeline_labels.$id", on).apply() }
    fun showTimerNames(id: Int) = p.getBoolean("timer_names.$id", true)
    fun setShowTimerNames(id: Int, on: Boolean) { p.edit().putBoolean("timer_names.$id", on).apply() }
    fun showRoutineTitles(id: Int) = p.getBoolean("routine_titles.$id", true)
    fun setShowRoutineTitles(id: Int, on: Boolean) { p.edit().putBoolean("routine_titles.$id", on).apply() }
    fun showShopItems(id: Int) = p.getBoolean("shop_items.$id", true)
    fun setShowShopItems(id: Int, on: Boolean) { p.edit().putBoolean("shop_items.$id", on).apply() }
    fun showTaskTitles(id: Int) = p.getBoolean("task_titles.$id", true)
    fun setShowTaskTitles(id: Int, on: Boolean) { p.edit().putBoolean("task_titles.$id", on).apply() }
}
