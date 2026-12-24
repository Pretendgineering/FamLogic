package org.famlogic.feature.launcher

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.staticCompositionLocalOf
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import org.famlogic.core.launcher.DeviceKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * The first thing after signing in on a device: what is it? One question, one tap, and the answer can be changed
 * later from the top of Groups, "This device". Nothing is saved on the server and nothing is restricted by it.
 */
@Composable
fun SetUpDevice(onChoose: (DeviceKind) -> Unit, modifier: Modifier = Modifier) {
    Column(modifier.verticalScroll(rememberScrollState()).padding(Fam.space(4)), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        FamText("Set up this device", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
        FamText("What is this device? You can change this later at the top of Groups.", color = Fam.colors.muted)
        DeviceKind.entries.forEach { k ->
            FamCard {
                FamText(k.title, style = FamTextStyle.Card)
                FamText(k.words, style = FamTextStyle.Hint, color = Fam.colors.muted)
                FamButton("Use as ${k.title.lowercase()}", { onChoose(k) })
            }
        }
    }
}

/** Offered once: making FamLogic the Home app, which Android only lets the person do themselves. */
@Composable
fun HomeAppStep(onChoose: () -> Unit, onLater: () -> Unit, modifier: Modifier = Modifier) {
    Column(modifier.verticalScroll(rememberScrollState()).padding(Fam.space(4)), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        FamCard(title = "Make FamLogic your Home app") {
            FamText("Then the Home button on this device opens FamLogic. Android asks you to confirm, and you can pick another Home app at any time.")
            FamText("To change it later, open Groups, the first page in Settings, and look for This device at the top.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            FamButton("Choose the Home app", onChoose)
            FamButton("Not now", onLater, kind = ButtonKind.Secondary)
        }
    }
}

/** A TV or shared screen runs the Family Display page, which pairs with a code from the web and needs no sign-in. */
@Composable
fun SharedScreenStep(address: String, onOpen: () -> Unit, onBack: () -> Unit, modifier: Modifier = Modifier) {
    Column(modifier.verticalScroll(rememberScrollState()).padding(Fam.space(4)), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        FamCard(title = "Use this device as a family screen") {
            FamText("A family screen shows the day for everyone in the room. A grown-up pairs it with a code under Family Display on the web.")
            if (address.isNotEmpty()) FamText("Screen page: $address/#/screen", style = FamTextStyle.Hint, color = Fam.colors.muted)
            FamButton("Open the screen page", onOpen)
            FamButton("Back to what this device is", onBack, kind = ButtonKind.Secondary)
        }
    }
}

/** What the launcher tells Settings about this device, so Settings can show it and offer the changes. */
class ThisDevice(
    val kind: DeviceKind?,
    val isHomeApp: Boolean,
    val onChangeKind: () -> Unit,
    val onHomeSettings: () -> Unit,
)

/** Set by the launcher only; the phone app has no Home screen of its own to set up, so it shows nothing there. */
val LocalThisDevice = staticCompositionLocalOf<ThisDevice?> { null }

/** At the top of Groups: what this device is, and the two ways back. */
@Composable
fun ThisDeviceCard(d: ThisDevice) {
    FamCard(title = "This device") {
        FamText(d.kind?.let { "Set up as: ${it.title}." } ?: "Not set up yet.")
        FamText(if (d.isHomeApp) "FamLogic is your Home app." else "FamLogic is not your Home app. The Home button opens another one.")
        FamButton("Choose the Home app", d.onHomeSettings, kind = ButtonKind.Secondary)
        FamButton("Change what this device is", d.onChangeKind, kind = ButtonKind.Secondary)
        FamText("Changing it asks again after you confirm. A child's tablet leaves its list of rules until it is picked again.", style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}
