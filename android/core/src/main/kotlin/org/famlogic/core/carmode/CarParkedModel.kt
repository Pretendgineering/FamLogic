package org.famlogic.core.carmode

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import org.famlogic.core.api.models.FillUp
import org.famlogic.core.api.models.FuelLog
import org.famlogic.core.api.models.MaintenanceDueItem
import org.famlogic.core.api.models.VehicleCard
import org.famlogic.core.maintenance.MaintenanceBackend

/** One line of a parked-only screen. */
data class ParkedLine(val label: String, val value: String)

/**
 * What the parked-only screens show for the car's vehicle. A section is null when this sign-in may not see it, with no
 * hint that it exists (maintenance, fuel and the driver card are three separate permissions). Never kept while driving.
 */
data class ParkedState(
    val maintenance: List<ParkedLine>? = null,
    val fuel: List<ParkedLine>? = null,
    val card: List<ParkedLine>? = null,
    val unreachable: Boolean = false,
) {
    val empty: Boolean get() = maintenance == null && fuel == null && card == null
}

object ParkedWords {
    fun due(i: MaintenanceDueItem): ParkedLine = ParkedLine(
        i.title,
        when {
            i.overdue -> "Overdue"
            i.soon -> "Due soon" + (i.dueOn?.let { ", $it" } ?: "")
            else -> "Due " + (i.dueOn ?: "later")
        },
    )

    fun lastFill(log: FuelLog): List<ParkedLine> {
        val last = log.fills.maxByOrNull { it.date } ?: return listOf(ParkedLine("Last fill", "No fill-ups yet."))
        return listOf(ParkedLine("Last fill", "${last.date}, ${trim(last.quantity)} ${unit(last.unit)}"))
    }

    private fun unit(u: FillUp.Unit) = when (u) { FillUp.Unit.l -> "litres"; FillUp.Unit.gal_us -> "US gallons"; FillUp.Unit.gal_uk -> "UK gallons" }
    private fun trim(d: Double) = if (d == d.toLong().toDouble()) d.toLong().toString() else "%.1f".format(d)

    /** Only lines ticked for the card, and never a line marked private: a shared head unit never shows the VIN by accident. */
    fun card(c: VehicleCard): List<ParkedLine> = c.fields.filter { it.onCard && !it.sensitive && it.value.isNotBlank() }.map { ParkedLine(it.label, it.value) }
}

class CarParkedModel(private val backend: () -> MaintenanceBackend?, private val scope: CoroutineScope) {
    private val _state = MutableStateFlow(ParkedState())
    val state: StateFlow<ParkedState> = _state
    private var token = 0

    fun load(groupId: String, vehicleId: String) {
        val b = backend() ?: return
        if (vehicleId.isBlank()) return
        val mine = ++token
        scope.launch {
            val next = try {
                ParkedState(
                    maintenance = b.due(groupId).filter { it.assetId == vehicleId }.map(ParkedWords::due).ifEmpty { listOf(ParkedLine("Maintenance", "Nothing due.")) },
                    fuel = b.fuel(groupId, vehicleId)?.let(ParkedWords::lastFill),
                    card = b.card(groupId, vehicleId)?.let(ParkedWords::card),
                )
            } catch (e: Exception) {
                ParkedState(unreachable = true)
            }
            if (mine == token) _state.value = next
        }
    }

    /** Driving again, a restart or a changed driver: nothing parked-only stays in memory or on screen. */
    fun clear() {
        token++
        _state.value = ParkedState()
    }
}
