package org.famlogic.feature

import org.junit.Assert.assertTrue
import org.junit.Test

class FeaturesTest {
    @Test
    fun noAreasYet() {
        assertTrue(Features.areas.isEmpty())
    }
}
