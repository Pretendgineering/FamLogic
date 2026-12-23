package org.famlogic.core.carmode

/**
 * The rules of Car mode on a head unit (spec "Car mode", IDEA-304). Pure and testable: they know nothing of Android.
 *
 * Every default here is Proposed (the coordinator's strictest picks, 23 December 2026, not yet Taylor's):
 * while driving only navigation, calls, media controls and Safety are open and nobody can override that; unknown counts
 * as driving; parked needs a deliberate confirmation and any sign of movement ends it; the driver is chosen by hand and
 * with no driver the most restricted view shows; notifications are never read out and the screen says only that
 * something arrived.
 */
enum class DriveState { Driving, Parked }

/** What a car screen can do. Maintenance, Fuel and the DriverCard are parked-only screens. */
enum class CarFunction(val parkedOnly: Boolean = false, val alwaysOpen: Boolean = false) {
    Navigation, Calls, Media, Safety(alwaysOpen = true),
    Maintenance(parkedOnly = true), Fuel(parkedOnly = true), DriverCard(parkedOnly = true),
    Rides, Settings,
}

/** Which functions stay open while driving. A person with the right may loosen this only for the plain ones. */
data class CarRestrictions(val openWhileDriving: Set<CarFunction> = DEFAULT_OPEN) {
    /** Safety and Calls never close, and a parked-only screen can never be opened while driving, whatever was saved. */
    fun clean() = CarRestrictions(openWhileDriving.filter { !it.parkedOnly }.toSet() + CarFunction.Safety + CarFunction.Calls)

    companion object {
        val DEFAULT_OPEN = setOf(CarFunction.Navigation, CarFunction.Calls, CarFunction.Media, CarFunction.Safety)
    }
}

/** One reading from whatever tells the car how it is moving. A source that cannot tell sends no speed. */
data class Sample(val atMs: Long, val speedKmh: Double? = null, val movingSignal: Boolean? = null)

data class Driver(val membershipId: String, val name: String)

data class Gate(val allowed: Boolean, val words: String = "")

/** The state of one car screen. Immutable; each event returns the next state. */
data class CarState(
    val drive: DriveState = DriveState.Driving,
    val driver: Driver? = null,
    val restrictions: CarRestrictions = CarRestrictions(),
    /** True once the source has ever sent a speed or a moving signal, so a silent source can be told from none. */
    val sourceSeen: Boolean = false,
    val lastSampleMs: Long = 0,
    val moving: Boolean? = null,
    val unreadNotifications: Int = 0,
) {
    /** A reading from the source. Any sign of movement ends parked at once. */
    fun sample(s: Sample): CarState {
        val isMoving = s.movingSignal ?: s.speedKmh?.let { it >= MOVING_KMH }
        val known = s.movingSignal != null || s.speedKmh != null
        val next = copy(sourceSeen = sourceSeen || known, lastSampleMs = s.atMs, moving = if (known) isMoving else moving)
        return if (isMoving == true) next.copy(drive = DriveState.Driving) else next
    }

    /**
     * The person says the car is parked. Refused while the source reports movement, and while it has gone quiet
     * after having spoken. With no source at all this is the only way to be parked.
     */
    fun confirmParked(nowMs: Long): CarState {
        if (driver == null) return this
        if (moving == true) return this
        if (sourceSeen && nowMs - lastSampleMs > STALE_MS) return this
        return copy(drive = DriveState.Parked)
    }

    /** Time passing: a source that went quiet after speaking can no longer vouch for parked. */
    fun tick(nowMs: Long): CarState =
        if (drive == DriveState.Parked && sourceSeen && nowMs - lastSampleMs > STALE_MS) copy(drive = DriveState.Driving) else this

    /** The head unit reconnected, restarted or changed mode: never looser than before, so driving until parked is proven again. */
    fun reset(): CarState = copy(drive = DriveState.Driving, moving = null, sourceSeen = false, lastSampleMs = 0)

    /** Choosing or dropping a driver starts again as driving. */
    fun chooseDriver(d: Driver?): CarState = reset().copy(driver = d)

    fun withRestrictions(r: CarRestrictions) = copy(restrictions = r.clean())

    fun notified(n: Int) = copy(unreadNotifications = n.coerceAtLeast(0))

    /** With no driver the most restricted view shows, even if the car is parked. */
    val effective: DriveState get() = if (driver == null) DriveState.Driving else drive

    fun gate(f: CarFunction): Gate {
        if (f.alwaysOpen) return Gate(true)
        if (f == CarFunction.Calls) return Gate(true)
        if (effective == DriveState.Parked) return Gate(true)
        if (f.parkedOnly) return Gate(false, "Closed while driving. Park first.")
        return if (f in restrictions.clean().openWhileDriving) Gate(true)
        else Gate(false, if (driver == null) "Choose who is driving first." else "Closed while driving.")
    }

    /** What the screen says about notifications: that something arrived, never what it says. */
    fun notificationLine(): String? = when {
        unreadNotifications <= 0 -> null
        unreadNotifications == 1 -> "1 new notification. Open FamLogic on your phone when parked."
        else -> "$unreadNotifications new notifications. Open FamLogic on your phone when parked."
    }

    companion object {
        const val MOVING_KMH = 3.0
        const val STALE_MS = 30_000L
    }
}
