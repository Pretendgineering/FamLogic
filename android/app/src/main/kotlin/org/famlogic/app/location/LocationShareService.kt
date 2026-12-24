package org.famlogic.app.location

import android.Manifest
import android.app.Notification
import android.app.NotificationChannel
import android.app.NotificationManager
import android.app.PendingIntent
import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.PackageManager
import android.content.pm.ServiceInfo
import android.os.IBinder
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import org.famlogic.app.MainActivity
import org.famlogic.app.R
import org.famlogic.app.alerts.AlertSession
import org.famlogic.core.map.BackgroundShare
import org.famlogic.feature.map.readPhoneFix

/** Whether this phone shares its position while the app is closed. Off until the person turns it on, and per phone. */
class LocationSharePrefs(context: Context) {
    private val p = context.getSharedPreferences("famlogic.locationshare", Context.MODE_PRIVATE)

    var enabled: Boolean
        get() = p.getBoolean("enabled", false)
        set(v) { p.edit().putBoolean("enabled", v).apply() }
}

/**
 * Shares this phone's position with the family's own server while the app is closed, as the person's sharing choices
 * allow. It never decides who sees what: the server keeps or drops each reading by the person's audience, precision,
 * pause, end time and private zones. It reads the location only when a group has sharing on or my own SOS is active
 * (see [BackgroundShare]) and contacts no other service. The Android notice that it runs cannot be hidden.
 */
class LocationShareService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private var running: Job? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val notice = notice(this)
        if (android.os.Build.VERSION.SDK_INT >= 34) startForeground(NOTICE_ID, notice, ServiceInfo.FOREGROUND_SERVICE_TYPE_LOCATION) else startForeground(NOTICE_ID, notice)
        if (!LocationSharePrefs(this).enabled || !LocationShareController.hasLocation(this)) {
            stopForeground(STOP_FOREGROUND_REMOVE)
            stopSelf()
            return START_NOT_STICKY
        }
        if (running?.isActive != true) running = scope.launch { loop() }
        return START_STICKY
    }

    private suspend fun loop() {
        var wait = BackgroundShare.RETRY_MS
        while (scope.isActive && LocationSharePrefs(this).enabled) {
            try {
                val backend = AlertSession.open(this)
                wait = if (backend == null) BackgroundShare.RETRY_MS else {
                    val share = BackgroundShare({ backend.map }, { backend.safety }, { backend.groups() }, { readPhoneFix(this@LocationShareService) })
                    share.round().delayMs
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
                wait = BackgroundShare.RETRY_MS
            }
            delay(wait)
        }
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onDestroy() {
        scope.cancel()
        super.onDestroy()
    }

    companion object {
        const val CHANNEL = "location_share"
        const val NOTICE_ID = 4102

        fun notice(context: Context): Notification {
            val m = context.getSystemService(NotificationManager::class.java)
            m.createNotificationChannel(NotificationChannel(CHANNEL, "Sharing your location", NotificationManager.IMPORTANCE_LOW).apply {
                description = "Shown while this phone shares where you are with the people you chose, even when the app is closed."
            })
            val open = PendingIntent.getActivity(context, 2, Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK or Intent.FLAG_ACTIVITY_SINGLE_TOP), PendingIntent.FLAG_IMMUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            return Notification.Builder(context, CHANNEL)
                .setSmallIcon(R.drawable.ic_stat_alert)
                .setContentTitle("FamLogic can share where you are")
                .setContentText("Only with the people you chose, and only your own server is contacted.")
                .setContentIntent(open)
                .setOngoing(true)
                .build()
        }
    }
}

/** Turns background sharing on and off for this phone. A settings screen calls these; nothing else starts the service. */
object LocationShareController {
    fun isOn(context: Context) = LocationSharePrefs(context).enabled

    /** Starts only with the phone's location allowed; returns false when it is not, so the screen can ask first. */
    fun turnOn(context: Context): Boolean {
        if (!hasLocation(context)) return false
        LocationSharePrefs(context).enabled = true
        start(context)
        return true
    }

    fun turnOff(context: Context) {
        LocationSharePrefs(context).enabled = false
        context.stopService(Intent(context, LocationShareService::class.java))
    }

    /** Starts again after a restart or an update, when the person had it on and the phone still allows it. */
    fun resume(context: Context) {
        if (LocationSharePrefs(context).enabled && hasLocation(context)) runCatching { start(context) }
    }

    fun hasLocation(context: Context) =
        context.checkSelfPermission(Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED ||
            context.checkSelfPermission(Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED

    /** True when the phone would stop reading the position once the app is closed: "Allow all the time" is not given. */
    fun needsAllTheTime(context: Context) =
        android.os.Build.VERSION.SDK_INT >= 29 && context.checkSelfPermission(Manifest.permission.ACCESS_BACKGROUND_LOCATION) != PackageManager.PERMISSION_GRANTED

    private fun start(context: Context) {
        androidx.core.content.ContextCompat.startForegroundService(context, Intent(context, LocationShareService::class.java))
    }
}
