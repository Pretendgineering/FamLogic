package org.famlogic.feature.map

import android.Manifest
import android.annotation.SuppressLint
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.content.pm.PackageManager
import android.location.Location
import android.location.LocationManager
import android.os.BatteryManager
import android.os.Build
import android.os.CancellationSignal
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import androidx.core.content.ContextCompat
import kotlin.coroutines.resume
import kotlinx.coroutines.suspendCancellableCoroutine
import org.famlogic.core.map.PhoneFix

/**
 * This phone's own location, read only while a screen that needs it is open. [allowed] is whether the person has
 * granted location to the app; [ask] shows the system prompt and is only ever called from a button the person pressed.
 */
interface PhoneLocation {
    val allowed: Boolean
    fun ask()
    suspend fun fix(): PhoneFix?
}

/** For screens and tests with no phone behind them. */
object NoPhoneLocation : PhoneLocation {
    override val allowed = false
    override fun ask() {}
    override suspend fun fix(): PhoneFix? = null
}

@Composable
fun rememberPhoneLocation(): PhoneLocation {
    val context = LocalContext.current
    var granted by remember { mutableStateOf(hasLocation(context)) }
    val launcher = rememberLauncherForActivityResult(ActivityResultContracts.RequestMultiplePermissions()) { granted = hasLocation(context) }
    return remember(context, granted) {
        object : PhoneLocation {
            override val allowed get() = granted
            override fun ask() = launcher.launch(arrayOf(Manifest.permission.ACCESS_FINE_LOCATION, Manifest.permission.ACCESS_COARSE_LOCATION))
            override suspend fun fix() = if (granted) readFix(context) else null
        }
    }
}

private fun hasLocation(c: Context) =
    ContextCompat.checkSelfPermission(c, Manifest.permission.ACCESS_FINE_LOCATION) == PackageManager.PERMISSION_GRANTED ||
        ContextCompat.checkSelfPermission(c, Manifest.permission.ACCESS_COARSE_LOCATION) == PackageManager.PERMISSION_GRANTED

/** The phone's own location service, so it works without Google; the battery is read in the same breath. */
@SuppressLint("MissingPermission")
suspend fun readPhoneFix(c: Context): PhoneFix? = readFix(c)

@SuppressLint("MissingPermission")
private suspend fun readFix(c: Context): PhoneFix? {
    val lm = c.getSystemService(Context.LOCATION_SERVICE) as? LocationManager ?: return null
    val providers = listOf(LocationManager.GPS_PROVIDER, LocationManager.NETWORK_PROVIDER).filter { runCatching { lm.isProviderEnabled(it) }.getOrDefault(false) }
    if (providers.isEmpty()) return null
    val loc: Location? = if (Build.VERSION.SDK_INT >= 30) {
        suspendCancellableCoroutine { cont ->
            val stop = CancellationSignal()
            cont.invokeOnCancellation { stop.cancel() }
            lm.getCurrentLocation(providers.first(), stop, ContextCompat.getMainExecutor(c)) { cont.resume(it) }
        }
    } else providers.mapNotNull { runCatching { lm.getLastKnownLocation(it) }.getOrNull() }.maxByOrNull { it.time }
    loc ?: return null
    val battery = c.registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
    val level = battery?.getIntExtra(BatteryManager.EXTRA_LEVEL, -1) ?: -1
    val scale = battery?.getIntExtra(BatteryManager.EXTRA_SCALE, -1) ?: -1
    val status = battery?.getIntExtra(BatteryManager.EXTRA_STATUS, -1) ?: -1
    return PhoneFix(
        loc.latitude, loc.longitude, loc.takeIf { it.hasAccuracy() }?.accuracy?.toDouble(),
        if (level >= 0 && scale > 0) level * 100 / scale else null,
        if (status >= 0) status == BatteryManager.BATTERY_STATUS_CHARGING || status == BatteryManager.BATTERY_STATUS_FULL else null,
    )
}
