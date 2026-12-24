package org.famlogic.feature.notices

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** What this phone can do about alerts while the app is closed. The app supplies it; screens only ask. */
interface DeviceAlerts {
    fun isOn(): Boolean
    fun turnOn()
    fun turnOff()

    /** True when Android 13 or later will hide notifications until the person allows them. */
    fun needsPermission(): Boolean

    /** Shows the system permission dialog, then calls [done] with the answer. */
    fun requestPermission(done: (Boolean) -> Unit)

    /** False before Android 14, where an SOS may always open over the lock screen and there is nothing to choose. */
    fun hasSosSetting(): Boolean = false
    fun sosOverLockScreen(): Boolean = true

    /** Opens the system page where the person allows full-screen alerts for this app. */
    fun openSosSetting() {}
}

/** Null where the device cannot do this, as on the web or in tests that do not care. */
val LocalDeviceAlerts = staticCompositionLocalOf<DeviceAlerts?> { null }

object DeviceAlertsWords {
    const val LABEL = "Alerts on this device"
    const val HELP = "Shows alerts even when FamLogic is closed. This phone keeps one connection to your own server and uses no other service."
    const val PERMISSION = "Without permission to show notifications, this phone will hide FamLogic alerts. The next screen asks Android for it."
    const val SOS = "Show an SOS over the lock screen."
    const val SOS_HELP = "Only applies to an SOS, and it rings until you answer. Android asks you to allow it on its own page."
    const val DENIED = "Alerts stay off until notifications are allowed for FamLogic in the phone's settings."
}

/** The switch for alerts while the app is closed, with a plain line before Android asks for permission. */
@Composable
fun DeviceAlertsBlock(alerts: DeviceAlerts) {
    var on by remember { mutableStateOf(alerts.isOn()) }
    var explaining by remember { mutableStateOf(false) }
    var denied by remember { mutableStateOf(false) }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamSwitch(on, {
            denied = false
            if (!it) { alerts.turnOff(); on = false; explaining = false }
            else if (alerts.needsPermission()) explaining = true
            else { alerts.turnOn(); on = true }
        }, DeviceAlertsWords.LABEL)
        FamText(DeviceAlertsWords.HELP, style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (explaining) {
            FamText(DeviceAlertsWords.PERMISSION)
            FamButton("Continue", {
                explaining = false
                alerts.requestPermission { ok -> if (ok) { alerts.turnOn(); on = true } else denied = true }
            })
            FamButton("Not now", { explaining = false }, kind = ButtonKind.Secondary)
        }
        if (on && alerts.hasSosSetting()) SosSwitch(alerts)
        if (denied) FamText(DeviceAlertsWords.DENIED, style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}

@Composable
private fun SosSwitch(alerts: DeviceAlerts) {
    var allowed by remember { mutableStateOf(alerts.sosOverLockScreen()) }
    val owner = androidx.lifecycle.compose.LocalLifecycleOwner.current
    androidx.compose.runtime.DisposableEffect(owner) {
        val watch = androidx.lifecycle.LifecycleEventObserver { _, e -> if (e == androidx.lifecycle.Lifecycle.Event.ON_RESUME) allowed = alerts.sosOverLockScreen() }
        owner.lifecycle.addObserver(watch)
        onDispose { owner.lifecycle.removeObserver(watch) }
    }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamSwitch(allowed, { alerts.openSosSetting() }, DeviceAlertsWords.SOS)
        FamText(DeviceAlertsWords.SOS_HELP, style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}
