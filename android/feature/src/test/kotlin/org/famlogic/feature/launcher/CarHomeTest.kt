package org.famlogic.feature.launcher

import androidx.compose.runtime.Composable
import com.github.takahirom.roborazzi.captureRoboImage
import java.io.File
import org.famlogic.core.carmode.CarFunction
import org.famlogic.core.carmode.CarRestrictions
import org.famlogic.core.carmode.CarState
import org.famlogic.core.carmode.Driver
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.UiPrefs
import org.junit.Assert.assertEquals
import org.junit.Test
import org.junit.runner.RunWith
import org.robolectric.RobolectricTestRunner
import org.robolectric.annotation.Config
import org.robolectric.annotation.GraphicsMode

/** The car screen as it looks with no driver, driving, and parked, for the Cedar test group's Robin and Jules. */
@RunWith(RobolectricTestRunner::class)
@GraphicsMode(GraphicsMode.Mode.NATIVE)
@Config(sdk = [35], qualifiers = "w960dp-h540dp-land")
class CarHomeTest {
    private val out = File(System.getenv("FAMLOGIC_SHOTS") ?: "build/screenshots/launcher")
    private val drivers = listOf("m1" to "Robin", "m2" to "Jules")
    private val robin = Driver("m1", "Robin")

    private fun shoot(name: String, content: @Composable () -> Unit) {
        out.mkdirs()
        captureRoboImage(File(out, "$name.png").path) { FamTheme(UiPrefs()) { content() } }
    }

    private fun screen(car: CarState) = @Composable { CarHomeContent(car, drivers, {}, {}, {}, {}) }

    @Test fun noDriverIsTheMostRestrictedView() {
        shoot("car-no-driver", screen(CarState()))
    }

    @Test fun drivingWithANotification() {
        shoot("car-driving", screen(CarState().chooseDriver(robin).notified(2)))
    }

    @Test fun parkedOpensFamLogic() {
        val parked = CarState().chooseDriver(robin).confirmParked(1_000)
        shoot("car-parked", screen(parked))
    }

    @Test fun theTilesAreOnlyWhatIsBuilt() {
        assertEquals(listOf(CarFunction.Navigation, CarFunction.Calls), carTiles.map { it.function })
        assertEquals(CarRestrictions.DEFAULT_OPEN, CarRestrictions().openWhileDriving)
    }
}
