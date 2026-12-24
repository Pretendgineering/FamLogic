package org.famlogic.app.alerts

import android.content.Context

/** Whether this device keeps its own connection to the family's server to show alerts while the app is closed. Off until the person turns it on. */
class AlertPrefs(context: Context) {
    private val p = context.getSharedPreferences("famlogic.alerts", Context.MODE_PRIVATE)

    var enabled: Boolean
        get() = p.getBoolean("enabled", false)
        set(v) { p.edit().putBoolean("enabled", v).apply() }
}
