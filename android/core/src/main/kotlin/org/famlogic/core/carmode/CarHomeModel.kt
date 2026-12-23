package org.famlogic.core.carmode

import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import org.famlogic.core.api.apis.LauncherApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.maintenance.MaintenanceBackend
import org.famlogic.core.map.JourneysBackend

/** What a guardian saved for one car screen: who may drive and what stays open while driving. */
data class CarProfile(val vehicleId: String, val drivers: List<Driver>, val openWhileDriving: Set<CarFunction>)

sealed interface CarLookup {
    /** The chosen device is not in car mode. */
    data object NotCar : CarLookup
    data class Car(val profile: CarProfile) : CarLookup
    /** The server could not be reached; the last profile, if any, keeps holding. */
    data object Unreachable : CarLookup
}

interface CarBackend {
    suspend fun profile(groupId: String, deviceId: String): CarLookup
}

class ApiCarBackend(baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : CarBackend {
    private val api = LauncherApi(baseUrl, client)

    override suspend fun profile(groupId: String, deviceId: String): CarLookup = try {
        val p = api.getLauncherCarProfile(groupId, deviceId)
        CarLookup.Car(CarProfile(p.vehicleId, p.drivers.map { Driver(it.membershipId, it.name) }, p.openWhileDriving.mapNotNull(::functionOf).toSet()))
    } catch (e: ClientException) {
        if (e.statusCode == 400) CarLookup.NotCar else CarLookup.Unreachable
    } catch (e: Exception) {
        CarLookup.Unreachable
    }

    private fun functionOf(id: String) = when (id) {
        "navigation" -> CarFunction.Navigation
        "calls" -> CarFunction.Calls
        "media" -> CarFunction.Media
        "safety" -> CarFunction.Safety
        "rides" -> CarFunction.Rides
        "settings" -> CarFunction.Settings
        else -> null
    }
}

data class CarHomeState(
    /** True once the chosen device is known to be a car screen. */
    val active: Boolean = false,
    val profile: CarProfile? = null,
    val car: CarState = CarState(),
)

/**
 * Holds the state of a car screen. The driving signal is a replaceable source: whatever it is calls [sample]; until
 * one exists, parked comes only from [confirmParked]. A signal source, a restart or a reconnect always starts again
 * as driving (spec "Car mode", Proposed defaults in docs/decisions/2026-12-23-S25-car-mode-defaults.md).
 */
class CarHomeModel(
    private val backend: () -> CarBackend?,
    private val scope: CoroutineScope,
    private val clock: () -> Long = System::currentTimeMillis,
    maintenance: () -> MaintenanceBackend? = { null },
    journeys: () -> JourneysBackend? = { null },
    names: suspend (String) -> Map<String, String> = { emptyMap() },
) {
    private val _state = MutableStateFlow(CarHomeState())
    val state: StateFlow<CarHomeState> = _state
    /** Maintenance, fuel and the driver card of the car's vehicle. Filled only while parked, emptied the moment it is not. */
    val parked = CarParkedModel(maintenance, scope)
    /** Telling people I left and my ETA for a trip. Never a position; off unless chosen for each trip. */
    val trips = CarTripModel(journeys, scope, names)
    private var currentGroup = ""

    /** Every change of state ends here, so the parked-only data can never outlive being parked. */
    private fun mutate(change: (CarHomeState) -> CarHomeState) {
        val before = _state.value
        val after = change(before)
        _state.value = after
        val wasParked = before.car.effective == DriveState.Parked
        val isParked = after.active && after.car.effective == DriveState.Parked
        if (isParked && !wasParked) after.profile?.let { parked.load(currentGroup, it.vehicleId) }
        if (!isParked && wasParked) parked.clear()
    }

    fun load(groupId: String, deviceId: String) {
        val b = backend() ?: return
        scope.launch {
            when (val r = b.profile(groupId, deviceId)) {
                is CarLookup.Car -> { currentGroup = groupId; trips.load(groupId); mutate { s ->
                    val keep = s.car.driver?.takeIf { d -> r.profile.drivers.any { it.membershipId == d.membershipId } }
                    s.copy(active = true, profile = r.profile, car = s.car.chooseDriver(keep).withRestrictions(CarRestrictions(r.profile.openWhileDriving)))
                } }
                CarLookup.NotCar -> { trips.clear(); mutate { CarHomeState() } }
                CarLookup.Unreachable -> Unit
            }
        }
    }

    fun chooseDriver(membershipId: String?) = mutate { s ->
        val d = s.profile?.drivers?.firstOrNull { it.membershipId == membershipId }
        s.copy(car = s.car.chooseDriver(d))
    }

    fun confirmParked() = mutate { it.copy(car = it.car.confirmParked(clock())) }
    fun sample(x: Sample) = mutate { it.copy(car = it.car.sample(x)) }
    fun tick() = mutate { it.copy(car = it.car.tick(clock())) }
    fun notified(count: Int) = _state.update { it.copy(car = it.car.notified(count)) }
    /** The head unit reconnected or restarted: driving again until parked is proven. */
    fun reconnected() = mutate { it.copy(car = it.car.reset()) }
}
