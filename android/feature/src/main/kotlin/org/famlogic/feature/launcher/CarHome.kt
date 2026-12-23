package org.famlogic.feature.launcher

import androidx.compose.foundation.background
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import org.famlogic.core.carmode.CarFunction
import org.famlogic.core.carmode.CarHomeModel
import org.famlogic.core.carmode.CarState
import org.famlogic.core.carmode.DriveState
import org.famlogic.core.carmode.ParkedLine
import org.famlogic.core.carmode.ParkedState
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** What the car screen offers, in the words it shows. Only what is built is listed. */
internal data class CarTile(val function: CarFunction, val label: String)

internal val carTiles = listOf(
    CarTile(CarFunction.Navigation, "Navigation"),
    CarTile(CarFunction.Calls, "Calls"),
)

/**
 * The Car Home screen (spec "Car mode"). Large controls, no lists to scroll, no typing. While driving it shows only what
 * the car state lets through; with no driver chosen it is the most restricted view. Parking is a deliberate choice by a
 * chosen driver, and parked opens all of FamLogic. Notifications are a count and never their words.
 */
@Composable
fun CarHome(model: CarHomeModel, accountName: String, onOpen: (CarFunction) -> Unit, onFamLogic: () -> Unit) {
    val s by model.state.collectAsState()
    val parked by model.parked.state.collectAsState()
    CarHomeContent(
        car = s.car,
        parked = parked,
        accountName = accountName,
        drivers = s.profile?.drivers?.map { it.membershipId to it.name }.orEmpty(),
        onDriver = model::chooseDriver,
        onPark = model::confirmParked,
        onOpen = onOpen,
        onFamLogic = onFamLogic,
    )
}

@Composable
internal fun CarHomeContent(
    car: CarState,
    parked: ParkedState,
    accountName: String,
    drivers: List<Pair<String, String>>,
    onDriver: (String?) -> Unit,
    onPark: () -> Unit,
    onOpen: (CarFunction) -> Unit,
    onFamLogic: () -> Unit,
) {
    Column(Modifier.fillMaxSize().background(Fam.colors.bg).verticalScroll(rememberScrollState()).padding(Fam.space(4)), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        FamText(if (car.effective == DriveState.Parked) "Parked" else "Driving", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
        car.notificationLine()?.let { FamBanner(BannerKind.Info, it) }
        val driver = car.driver
        if (driver == null) {
            FamText("Who is driving?")
            if (drivers.isEmpty()) FamBanner(BannerKind.Warn, "No one has been chosen to drive this car. Ask an adult to set it up in FamLogic.")
            drivers.forEach { (id, name) -> FamButton(name, { onDriver(id) }, Modifier.fillMaxWidth().heightIn(min = 72.dp), kind = ButtonKind.Secondary) }
        } else {
            FamText("Driver: ${driver.name}", color = Fam.colors.muted)
        }
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(Fam.space(3))) {
            carTiles.forEach { t ->
                val gate = car.gate(t.function)
                Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
                    FamButton(t.label, { onOpen(t.function) }, Modifier.fillMaxWidth().heightIn(min = 96.dp), kind = ButtonKind.Primary, enabled = gate.allowed)
                    if (!gate.allowed) FamText(gate.words, color = Fam.colors.muted)
                }
            }
        }
        if (car.effective == DriveState.Parked) {
            // Each section is drawn only if the car state lets it through now and this sign-in may see it, with no hint of one it may not.
            if (!parked.empty) FamText("Shown for the account signed in on this screen (" + accountName + "), not for the driver.", color = Fam.colors.muted)
            if (parked.unreachable) FamBanner(BannerKind.Warn, "Cannot reach the server. Check the connection and try again.")
            if (car.gate(CarFunction.Maintenance).allowed) parked.maintenance?.let { ParkedSection("Maintenance", it) }
            if (car.gate(CarFunction.Fuel).allowed) parked.fuel?.let { ParkedSection("Fuel", it) }
            if (car.gate(CarFunction.DriverCard).allowed) parked.card?.let { ParkedSection("Driver card", it) }
            FamButton("Open FamLogic", onFamLogic, Modifier.fillMaxWidth().heightIn(min = 72.dp), kind = ButtonKind.Secondary)
        } else if (driver != null) {
            FamButton("The car is parked", onPark, Modifier.fillMaxWidth().heightIn(min = 72.dp), kind = ButtonKind.Secondary)
        }
        if (driver != null) FamButton("Someone else is driving", { onDriver(null) }, Modifier.fillMaxWidth(), kind = ButtonKind.Secondary)
    }
}

@Composable
internal fun ParkedSection(title: String, lines: List<ParkedLine>) {
    FamText(title, style = FamTextStyle.Title)
    lines.forEach { FamText(it.label + ": " + it.value) }
}
