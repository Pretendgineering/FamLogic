package org.famlogic.app

import android.content.Context
import org.famlogic.core.session.DeviceSettings
import org.famlogic.core.ui.UiPrefs

/** Server address, remembered group and the chosen look, in the app's private preferences. */
class SharedPrefsSettings(context: Context) : DeviceSettings {
    private val p = context.getSharedPreferences("famlogic.settings", Context.MODE_PRIVATE)

    override var serverUrl: String?
        get() = p.getString("serverUrl", null)
        set(v) { p.edit().putString("serverUrl", v).apply() }

    override var activeGroupId: String?
        get() = p.getString("activeGroupId", null)
        set(v) { p.edit().putString("activeGroupId", v).apply() }
    override var calendarView: String?
        get() = p.getString("calendarView", null)
        set(v) { p.edit().putString("calendarView", v).apply() }

    override var calendarHints: Boolean
        get() = p.getBoolean("calendarHints", true)
        set(v) { p.edit().putBoolean("calendarHints", v).apply() }
    override var calendarRoutines: Boolean
        get() = p.getBoolean("calendarRoutines", false)
        set(v) { p.edit().putBoolean("calendarRoutines", v).apply() }

    override var heldCards: String?
        get() = p.getString("heldCards", null)
        set(v) { p.edit().putString("heldCards", v).apply() }

    override fun load() = UiPrefs.from(p.getString("mode", null), p.getString("theme", null), p.getString("scheme", null))

    override fun save(prefs: UiPrefs) {
        p.edit().putString("mode", prefs.mode.id).putString("theme", prefs.theme).putString("scheme", prefs.scheme.id).apply()
    }
}
