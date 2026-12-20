package org.famlogic.core

import org.famlogic.core.api.models.Ping
import org.junit.Assert.assertEquals
import org.junit.Test

/** Proves the Kotlin client is generated from contracts/openapi.yaml. */
class GeneratedClientTest {
    @Test
    fun pingModelIsGenerated() {
        val ping = Ping(status = Ping.Status.PingStatusOk, version = "1.0.0-alpha.0")
        assertEquals("1.0.0-alpha.0", ping.version)
    }
}
