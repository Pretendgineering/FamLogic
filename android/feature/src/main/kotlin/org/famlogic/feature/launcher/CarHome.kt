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
import org.famlogic.core.carmode.CarTripState
import org.famlogic.core.carmode.DriveState
import org.famlogic.core.carmode.ParkedLine
import org.famlogic.core.carmode.ParkedState
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamCard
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
    val trips by model.trips.state.collectAsState()
    CarHomeContent(
        car = s.car,
        parked = parked,
        trips = trips,
        onQuiet = model.trips::startQuietly,
        onTell = model.trips::startAndTell,
        onArrived = model.trips::arrived,
        onCancel = model.trips::cancel,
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
    trips: CarTripState,
    onQuiet: (String) -> Unit,
    onTell: (String) -> Unit,
    onArrived: (String) -> Unit,
    onCancel: (String) -> Unit,
    accountName: String,
    drivers: List<Pair<String, String>>,
    onDriver: (String?) -> Unit,
    onPark: () -> Unit,
    onOpen: (CarFunction) -> Unit,
    onFamLogic: () -> Unit,
) {
    Column(Modifier.fillMaxSize().background(Fam.colors.bg).verticalScroll(rememberScrollState()).padding(Fam.space(4)), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            FamText(if (car.effective == DriveState.Parked) "Parked" else "Driving", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
            FamText(if (car.effective == DriveState.Parked) "The car is parked." else "Most things are closed while the car is moving.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        }
        car.notificationLine()?.let { FamBanner(BannerKind.Info, it) }
        val driver = car.driver
        if (driver == null) {
            FamCard(title = "Who is driving?") {
                if (drivers.isEmpty()) FamBanner(BannerKind.Warn, "No one has been chosen to drive this car. Ask an adult to set it up in FamLogic.")
                drivers.forEach { (id, name) -> FamButton(name, { onDriver(id) }, Modifier.fillMaxWidth().heightIn(min = 72.dp), kind = ButtonKind.Secondary) }
            }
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
        TripsSection(car, trips, onQuiet, onTell, onArrived, onCancel)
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
    FamCard(title = title) {
        lines.forEach { FamText(it.label + ": " + it.value) }
    }
}

/**
 * Trips: tell people I have left and when I will arrive, never where I am. Each trip starts without telling anyone;
 * telling the people saved with it is a second, separate button for that trip. Closed while driving unless the car's
 * profile opens it.
 */
@Composable
internal fun TripsSection(car: CarState, trips: CarTripState, onQuiet: (String) -> Unit, onTell: (String) -> Unit, onArrived: (String) -> Unit, onCancel: (String) -> Unit) {
    if (car.driver == null || (trips.saved.isEmpty() && trips.going.isEmpty())) return
    val gate = car.gate(CarFunction.Rides)
    FamCard(title = "Trips") {
        if (!gate.allowed) { FamText(gate.words, color = Fam.colors.muted); return@FamCard }
        TripLines(trips, onQuiet, onTell, onArrived, onCancel)
    }
}

@Composable
private fun TripLines(trips: CarTripState, onQuiet: (String) -> Unit, onTell: (String) -> Unit, onArrived: (String) -> Unit, onCancel: (String) -> Unit) {
    if (trips.error.isNotEmpty()) FamBanner(BannerKind.Warn, trips.error)
    if (trips.note.isNotEmpty()) FamBanner(BannerKind.Info, trips.note)
    trips.going.forEach { g ->
        FamText("On the way to " + g.destination + ". " + g.told)
        FamButton("I have arrived", { onArrived(g.id) }, Modifier.fillMaxWidth().heightIn(min = 72.dp), kind = ButtonKind.Primary, enabled = !trips.busy)
        FamButton("Cancel this trip", { onCancel(g.id) }, Modifier.fillMaxWidth(), kind = ButtonKind.Secondary, enabled = !trips.busy)
    }
    trips.saved.forEach { t ->
        FamText(t.name + ": " + t.destination)
        FamButton("Go, tell nobody", { onQuiet(t.id) }, Modifier.fillMaxWidth().heightIn(min = 72.dp), kind = ButtonKind.Primary, enabled = !trips.busy)
        if (t.told.isNotEmpty()) FamButton("Go and tell " + t.told, { onTell(t.id) }, Modifier.fillMaxWidth().heightIn(min = 72.dp), kind = ButtonKind.Secondary, enabled = !trips.busy)
    }
}
