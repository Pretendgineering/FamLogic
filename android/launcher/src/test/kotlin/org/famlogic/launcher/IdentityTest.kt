package org.famlogic.launcher

import org.junit.Assert.assertTrue
import org.junit.Test

/** Runs once per edition: the identity rules from AGENTS.md. */
class IdentityTest {
    @Test
    fun applicationIdEndsInDev() {
        assertTrue(BuildConfig.APPLICATION_ID, BuildConfig.APPLICATION_ID.endsWith(".dev"))
    }

    @Test
    fun applicationIdNamesTheEdition() {
        assertTrue(BuildConfig.EDITION == "foss" || BuildConfig.EDITION == "google")
        assertTrue(BuildConfig.APPLICATION_ID, BuildConfig.APPLICATION_ID.contains("." + BuildConfig.EDITION + "."))
    }
}
