package org.famlogic.feature.notices

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Sharing this phone's position while the app is closed. The app supplies it; the server still applies each group's own choices. */
interface DeviceLocation {
    fun isOn(): Boolean

    /** Returns false when the phone does not yet allow location, so the screen asks first. */
    fun turnOn(): Boolean
    fun turnOff()
    fun hasLocation(): Boolean

    /** True until the person has chosen "Allow all the time". */
    fun needsAllTheTime(): Boolean

    /** Shows the system location dialog, then calls [done] with the answer. */
    fun requestLocation(done: (Boolean) -> Unit)

    /** Opens the place where Android lets the person choose "Allow all the time". */
    fun openAllTheTime()
}

val LocalDeviceLocation = staticCompositionLocalOf<DeviceLocation?> { null }

object DeviceLocationWords {
    const val LABEL = "Share my location while the app is closed."
    const val HELP = "Only with the people and places you chose in Map. A notice stays on screen while this is on."
    const val ASK = "Android asks first whether this phone may use your location. The next screen is Android's own."
    const val ALL_TIME = "Android stops reading your position once the app is closed unless you choose Allow all the time."
    const val DENIED = "Sharing stays off until location is allowed for FamLogic in the phone's settings."
}

@Composable
fun DeviceLocationBlock(loc: DeviceLocation) {
    var on by remember { mutableStateOf(loc.isOn()) }
    var explaining by remember { mutableStateOf(false) }
    var denied by remember { mutableStateOf(false) }
    var allTime by remember { mutableStateOf(loc.needsAllTheTime()) }
    val owner = LocalLifecycleOwner.current
    DisposableEffect(owner) {
        val watch = LifecycleEventObserver { _, e -> if (e == Lifecycle.Event.ON_RESUME) allTime = loc.needsAllTheTime() }
        owner.lifecycle.addObserver(watch)
        onDispose { owner.lifecycle.removeObserver(watch) }
    }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamSwitch(on, {
            denied = false
            if (!it) { loc.turnOff(); on = false; explaining = false }
            else if (loc.turnOn()) on = true
            else explaining = true
        }, DeviceLocationWords.LABEL)
        FamText(DeviceLocationWords.HELP, style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (explaining) {
            FamText(DeviceLocationWords.ASK)
            FamButton("Continue", {
                explaining = false
                loc.requestLocation { ok -> if (ok && loc.turnOn()) { on = true; allTime = loc.needsAllTheTime() } else denied = true }
            })
            FamButton("Not now", { explaining = false }, kind = ButtonKind.Secondary)
        }
        if (on && allTime) {
            FamText(DeviceLocationWords.ALL_TIME)
            FamButton("Allow all the time", { loc.openAllTheTime() }, kind = ButtonKind.Secondary)
        }
        if (denied) FamText(DeviceLocationWords.DENIED, style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}
