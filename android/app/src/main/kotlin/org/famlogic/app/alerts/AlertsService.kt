package org.famlogic.app.alerts

import android.app.Service
import android.content.Context
import android.content.Intent
import android.content.pm.ServiceInfo
import android.os.IBinder
import java.io.IOException
import kotlinx.coroutines.CancellationException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.Job
import kotlinx.coroutines.SupervisorJob
import kotlinx.coroutines.cancel
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch
import kotlinx.coroutines.sync.Mutex
import kotlinx.coroutines.sync.withLock
import org.famlogic.app.SharedPrefsSettings
import org.famlogic.core.alerts.AlertPump
import org.famlogic.core.session.ApiBackend
import org.famlogic.core.session.ShellProblem
import org.famlogic.core.session.StartState
import org.famlogic.core.store.KeystoreSessionStore
import org.famlogic.core.sync.LiveState
import org.famlogic.core.sync.LiveStream

/**
 * Keeps one connection to the family's own server while alerts are turned on, and shows each alert the server has
 * for this device as a system notification. It contacts no other service. When the connection drops it reconnects
 * with a growing wait, and every 15 minutes it also asks for what is waiting, in case a notice was missed.
 */
class AlertsService : Service() {
    private val scope = CoroutineScope(SupervisorJob() + Dispatchers.IO)
    private val gate = Mutex()
    private var running: Job? = null
    private var stream: LiveStream? = null

    override fun onBind(intent: Intent?): IBinder? = null

    override fun onStartCommand(intent: Intent?, flags: Int, startId: Int): Int {
        val notifier = AlertNotifier(this)
        notifier.createChannels()
        // A foreground service must show its notice at once, or the system stops the app.
        if (android.os.Build.VERSION.SDK_INT >= 34) {
            startForeground(AlertNotifier.LISTENING_ID, notifier.listening(), ServiceInfo.FOREGROUND_SERVICE_TYPE_SPECIAL_USE)
        } else {
            startForeground(AlertNotifier.LISTENING_ID, notifier.listening())
        }
        if (!AlertPrefs(this).enabled) {
            stopSelf()
            return START_NOT_STICKY
        }
        if (running?.isActive != true) running = scope.launch { listen(notifier) }
        return START_STICKY
    }

    private suspend fun listen(notifier: AlertNotifier) {
        val settings = SharedPrefsSettings(this)
        val url = settings.serverUrl ?: return finish()
        val sessions = KeystoreSessionStore(this)
        if (sessions.load() == null) return finish()
        val backend = ApiBackend(url, sessions, deviceName = android.os.Build.MODEL ?: "Android device")
        val sos = SosWatch(scope, { backend.safety }, notifier)
        val pump = AlertPump({ backend.alerts }) { a -> notifier.show(a); if (a.isSos) sos.watch(a) }

        suspend fun drain() {
            gate.withLock {
                try {
                    pump.drain()
                } catch (e: ShellProblem) {
                    if (e.signedOut) finish()
                } catch (_: IOException) {
                    // The next notice or the 15-minute look tries again.
                }
            }
        }

        // Starting checks the sign-in and sets the token the stream and the calls use.
        var waitMs = 15_000L
        while (scope.isActive) {
            when (backend.start()) {
                is StartState.SignedIn -> break
                is StartState.Unreachable -> { delay(waitMs); waitMs = minOf(waitMs * 2, 600_000L) }
                else -> return finish()
            }
        }
        val sync = backend.sync
        val transport = sync.transport ?: return finish()
        val live = LiveStream(
            token = { sync.token() },
            transport = transport,
            scope = scope,
            onHint = {},
            onState = { if (it == LiveState.Live) scope.launch { drain() } },
            onNotice = { if (it > 0) scope.launch { drain() } },
        )
        stream = live
        live.start()
        while (scope.isActive) {
            delay(CHECK_EVERY_MS)
            try {
                when (backend.start()) {
                    is StartState.SignedIn -> { live.start(); drain() }
                    is StartState.Unreachable -> {}
                    else -> return finish()
                }
            } catch (e: CancellationException) {
                throw e
            } catch (_: Exception) {
            }
        }
    }

    /** Stops listening for good: signed out, no server, or the device was revoked. Alerts stay off until turned on again. */
    private fun finish() {
        AlertPrefs(this).enabled = false
        stopForeground(STOP_FOREGROUND_REMOVE)
        stopSelf()
    }

    override fun onDestroy() {
        stream?.stop()
        scope.cancel()
        super.onDestroy()
    }

    companion object {
        private const val CHECK_EVERY_MS = 15 * 60 * 1000L
    }
}

/**
 * While an SOS notification is ringing, looks at it every 15 seconds and takes the notification away once I have
 * answered (on any device) or the SOS has ended, so the sound never rings on for something already dealt with.
 */
class SosWatch(
    private val scope: CoroutineScope,
    private val safety: () -> org.famlogic.core.safety.SafetyBackend?,
    private val notifier: AlertNotifier,
) {
    private val open = java.util.concurrent.ConcurrentHashMap<String, org.famlogic.core.alerts.Alert>()
    private var job: Job? = null

    fun watch(a: org.famlogic.core.alerts.Alert) {
        if (a.recordRef == null) return
        open[a.id] = a
        if (job?.isActive != true) job = scope.launch {
            while (isActive && open.isNotEmpty()) {
                delay(EVERY_MS)
                for (x in open.values) {
                    val v = try {
                        org.famlogic.core.alerts.SosPage(safety, x.groupId, x.recordRef!!).load()
                    } catch (e: CancellationException) {
                        throw e
                    } catch (_: Exception) {
                        continue
                    }
                    // A failed look (offline) keeps ringing: only a real answer from the server stops it.
                    if (!v.failed && !v.ringing) { notifier.clear(x); open.remove(x.id) }
                }
            }
        }
    }

    private companion object { const val EVERY_MS = 15_000L }
}

/** Turns alerts on and off for this device. A settings screen calls these; nothing else starts the service. */
object AlertsController {
    fun isOn(context: Context) = AlertPrefs(context).enabled

    fun turnOn(context: Context) {
        AlertPrefs(context).enabled = true
        start(context)
    }

    fun turnOff(context: Context) {
        AlertPrefs(context).enabled = false
        context.stopService(Intent(context, AlertsService::class.java))
    }

    /** Starts the service again after a restart of the phone or the app, when the person had it on. */
    fun resume(context: Context) {
        if (AlertPrefs(context).enabled) start(context)
    }

    /** True when Android 13 or later will drop notifications until the person allows them. */
    fun needsPermission(context: Context) =
        android.os.Build.VERSION.SDK_INT >= 33 &&
            context.checkSelfPermission(android.Manifest.permission.POST_NOTIFICATIONS) != android.content.pm.PackageManager.PERMISSION_GRANTED

    /** True when the phone allows an SOS to open over the lock screen. Android 14 and later lets the person take that away. */
    fun canShowSosOverLockScreen(context: Context) =
        android.os.Build.VERSION.SDK_INT < 34 || context.getSystemService(android.app.NotificationManager::class.java).canUseFullScreenIntent()

    /** The system page where the person allows full-screen alerts for this app; null before Android 14. */
    fun sosLockScreenSettings(context: Context): Intent? =
        if (android.os.Build.VERSION.SDK_INT < 34) null
        else Intent(android.provider.Settings.ACTION_MANAGE_APP_USE_FULL_SCREEN_INTENT, android.net.Uri.parse("package:${context.packageName}"))

    private fun start(context: Context) {
        androidx.core.content.ContextCompat.startForegroundService(context, Intent(context, AlertsService::class.java))
    }
}
