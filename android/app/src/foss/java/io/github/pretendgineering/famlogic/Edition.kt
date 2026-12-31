package io.github.pretendgineering.famlogic

import android.content.Context

/** The standard edition of either app: no Google Play services. */
object Edition {
    const val GOOGLE = false
    fun playServicesAvailable(context: Context) = false
    fun fusedLocation(context: Context): FusedLocation? = null
    fun motionSensing(context: Context): MotionSensing? = null
}
