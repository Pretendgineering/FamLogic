package org.famlogic.launcher

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.net.ConnectivityManager
import android.net.Network
import org.famlogic.core.launcher.LauncherModel

/**
 * Keeps the rules to today's. While the launcher is open it listens for the date, the clock or the time zone
 * changing, and for the connection coming back, and asks the server for the new day's rules (see
 * [LauncherModel.refreshIfNewDay]). After a restart the launcher opens straight away and checks the same way.
 */
class DayWatch(private val context: Context, private val model: LauncherModel, private val apps: () -> List<org.famlogic.core.launcher.AppInfo>) {
    private val clock = object : BroadcastReceiver() {
        override fun onReceive(c: Context?, i: Intent?) {
            // A new date, a moved clock or another zone can change which day's rules apply, either way round.
            model.refresh(apps())
        }
    }
    private val network = object : ConnectivityManager.NetworkCallback() {
        override fun onAvailable(n: Network) = model.refreshIfNewDay()
    }
    private var on = false

    fun start() {
        if (on) return
        on = true
        androidx.core.content.ContextCompat.registerReceiver(
            context, clock,
            IntentFilter().apply {
                addAction(Intent.ACTION_DATE_CHANGED)
                addAction(Intent.ACTION_TIME_CHANGED)
                addAction(Intent.ACTION_TIMEZONE_CHANGED)
            },
            androidx.core.content.ContextCompat.RECEIVER_NOT_EXPORTED,
        )
        context.getSystemService(ConnectivityManager::class.java)?.registerDefaultNetworkCallback(network)
        model.refreshIfNewDay()
    }

    fun stop() {
        if (!on) return
        on = false
        runCatching { context.unregisterReceiver(clock) }
        runCatching { context.getSystemService(ConnectivityManager::class.java)?.unregisterNetworkCallback(network) }
    }
}
