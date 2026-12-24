package org.famlogic.app

import android.app.Application
import android.os.Bundle
import androidx.activity.ComponentActivity
import androidx.activity.compose.setContent
import androidx.activity.enableEdgeToEdge
import androidx.activity.viewModels
import androidx.lifecycle.AndroidViewModel
import androidx.lifecycle.viewModelScope
import org.famlogic.core.session.ApiBackend
import org.famlogic.core.session.ShellModel
import org.famlogic.core.store.KeystoreKeys
import org.famlogic.core.store.KeystoreSessionStore
import org.famlogic.core.store.SharedPrefsCursors
import org.famlogic.feature.shell.ShellRoot

/**
 * Holds the app's behaviour across screen rotation and other recreations of the activity, so a turn of the phone
 * never loses what is on screen or leaves the app waiting on a start that never happens.
 */
class ShellViewModel(app: Application) : AndroidViewModel(app) {
    val model: ShellModel = run {
        val sessions = KeystoreSessionStore(app)
        ShellModel(
            SharedPrefsSettings(app),
            { url -> ApiBackend(url, sessions, deviceName = android.os.Build.MODEL ?: "Android device") },
            viewModelScope,
            // Changes made offline wait on this device, each one sealed with a Keystore key, until the connection returns.
            outbox = org.famlogic.core.sync.Outbox(
                org.famlogic.core.sync.SealedOutboxStorage(org.famlogic.core.sync.FileOutboxStorage(java.io.File(app.filesDir, "outbox")), KeystoreKeys.key("famlogic.outbox.key")),
            ),
            cursors = SharedPrefsCursors(app),
        )
    }

    init {
        model.start()
        watchConnection(app)
    }

    /** Tells the app when the device itself has no network, so the offline banner appears at once. */
    private fun watchConnection(app: Application) {
        val cm = app.getSystemService(android.net.ConnectivityManager::class.java) ?: return
        model.sync.setDeviceOnline(cm.activeNetwork != null)
        runCatching {
            cm.registerDefaultNetworkCallback(object : android.net.ConnectivityManager.NetworkCallback() {
                override fun onAvailable(network: android.net.Network) = model.sync.setDeviceOnline(true)
                override fun onLost(network: android.net.Network) = model.sync.setDeviceOnline(false)
            })
        }
    }

    override fun onCleared() = model.home.flushNow()
}

class MainActivity : ComponentActivity() {
    private val vm: ShellViewModel by viewModels()

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)
        enableEdgeToEdge()
        if (savedInstanceState == null) asked(intent)
        org.famlogic.app.alerts.AlertsController.resume(this)
        org.famlogic.app.location.LocationShareController.resume(this)
        setContent {
            androidx.compose.runtime.CompositionLocalProvider(org.famlogic.feature.notices.LocalDeviceAlerts provides deviceAlerts, org.famlogic.feature.notices.LocalDeviceLocation provides deviceLocation, org.famlogic.feature.chat.LocalChatDevice provides chatDevice) {
                ShellRoot(vm.model)
            }
        }
    }

    private var permissionDone: ((Boolean) -> Unit)? = null
    private val permissionAsk = registerForActivityResult(androidx.activity.result.contract.ActivityResultContracts.RequestPermission()) { ok ->
        permissionDone?.invoke(ok)
        permissionDone = null
    }

    private var filesDone: ((List<android.net.Uri>) -> Unit)? = null
    private val filesAsk = registerForActivityResult(androidx.activity.result.contract.ActivityResultContracts.GetMultipleContents()) { uris ->
        filesDone?.invoke(uris)
        filesDone = null
    }
    private var micDone: ((Boolean) -> Unit)? = null
    private val micAsk = registerForActivityResult(androidx.activity.result.contract.ActivityResultContracts.RequestPermission()) { ok ->
        micDone?.invoke(ok)
        micDone = null
    }

    /** Chat's file chooser, microphone and speaker. */
    private val chatDevice by lazy {
        org.famlogic.app.chat.AppChatDevice(
            this,
            chooseFiles = { done -> filesDone = done; filesAsk.launch("*/*") },
            askMicrophone = { done -> micDone = done; micAsk.launch(android.Manifest.permission.RECORD_AUDIO) },
        )
    }

    override fun onPause() {
        super.onPause()
        chatDevice.stopRecording()
        chatDevice.stopPlaying()
    }

    private var locationDone: ((Boolean) -> Unit)? = null
    private val locationAsk = registerForActivityResult(androidx.activity.result.contract.ActivityResultContracts.RequestMultiplePermissions()) { r ->
        locationDone?.invoke(r.values.any { it })
        locationDone = null
    }

    /** Sharing the position while the app is closed: the switch on the notifications screen calls these. */
    private val deviceLocation = object : org.famlogic.feature.notices.DeviceLocation {
        override fun isOn() = org.famlogic.app.location.LocationShareController.isOn(this@MainActivity)
        override fun turnOn() = org.famlogic.app.location.LocationShareController.turnOn(this@MainActivity)
        override fun turnOff() = org.famlogic.app.location.LocationShareController.turnOff(this@MainActivity)
        override fun hasLocation() = org.famlogic.app.location.LocationShareController.hasLocation(this@MainActivity)
        override fun needsAllTheTime() = org.famlogic.app.location.LocationShareController.needsAllTheTime(this@MainActivity)
        override fun requestLocation(done: (Boolean) -> Unit) {
            locationDone = done
            locationAsk.launch(arrayOf(android.Manifest.permission.ACCESS_FINE_LOCATION, android.Manifest.permission.ACCESS_COARSE_LOCATION))
        }
        override fun openAllTheTime() {
            startActivity(android.content.Intent(android.provider.Settings.ACTION_APPLICATION_DETAILS_SETTINGS, android.net.Uri.parse("package:$packageName")))
        }
    }

    /** Alerts while the app is closed: the switch on the notifications screen calls these. */
    private val deviceAlerts = object : org.famlogic.feature.notices.DeviceAlerts {
        override fun isOn() = org.famlogic.app.alerts.AlertsController.isOn(this@MainActivity)
        override fun turnOn() = org.famlogic.app.alerts.AlertsController.turnOn(this@MainActivity)
        override fun turnOff() = org.famlogic.app.alerts.AlertsController.turnOff(this@MainActivity)
        override fun needsPermission() = org.famlogic.app.alerts.AlertsController.needsPermission(this@MainActivity)
        override fun hasSosSetting() = org.famlogic.app.alerts.AlertsController.sosLockScreenSettings(this@MainActivity) != null
        override fun sosOverLockScreen() = org.famlogic.app.alerts.AlertsController.canShowSosOverLockScreen(this@MainActivity)
        override fun openSosSetting() {
            org.famlogic.app.alerts.AlertsController.sosLockScreenSettings(this@MainActivity)?.let { startActivity(it) }
        }
        override fun requestPermission(done: (Boolean) -> Unit) {
            permissionDone = done
            permissionAsk.launch(android.Manifest.permission.POST_NOTIFICATIONS)
        }
    }

    override fun onNewIntent(intent: android.content.Intent) {
        super.onNewIntent(intent)
        asked(intent)
    }

    /** A widget can ask Home to open a part, such as Quick add. Nothing else in the intent is read. */
    private fun asked(intent: android.content.Intent?) {
        if (intent?.getStringExtra(OPEN) == "quick") vm.model.openHome.value = "quick"
    }

    companion object {
        const val OPEN = "famlogic.open"
    }

    override fun onStop() {
        super.onStop()
        // Anything not yet saved is sent when the app goes out of view.
        vm.model.home.flushNow()
    }
}
