package org.famlogic.app.alerts

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent

/** Brings alerts back after the phone restarts or the app is updated, if the person had them on. */
class AlertsBootReceiver : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        if (intent.action == Intent.ACTION_BOOT_COMPLETED || intent.action == Intent.ACTION_MY_PACKAGE_REPLACED) {
            AlertsController.resume(context)
            org.famlogic.app.location.LocationShareController.resume(context)
        }
    }
}
