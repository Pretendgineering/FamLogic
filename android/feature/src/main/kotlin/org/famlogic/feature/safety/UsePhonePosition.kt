package org.famlogic.feature.safety

import androidx.compose.runtime.Composable
import androidx.compose.runtime.SideEffect
import kotlin.math.roundToLong
import org.famlogic.core.api.models.SafetyFix
import org.famlogic.core.safety.PositionBody
import org.famlogic.core.safety.PositionReader
import org.famlogic.feature.map.PhoneLocation

/** Gives the Safety screens this phone's own location, read only when an SOS or a sharing journey asks for it. */
@Composable
fun UsePhonePosition(positions: PositionBody, location: PhoneLocation) {
    SideEffect {
        positions.reader = PositionReader {
            location.fix()?.let { SafetyFix(lat = it.lat, lng = it.lng, accuracyM = it.accuracyM?.roundToLong()?.toDouble(), at = java.time.Instant.now().toString()) }
        }
    }
}
