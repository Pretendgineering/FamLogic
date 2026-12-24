package org.famlogic.core.appupdate

import java.io.File
import kotlinx.coroutines.runBlocking
import okhttp3.mockwebserver.MockResponse
import okhttp3.mockwebserver.MockWebServer
import okio.Buffer
import org.famlogic.core.api.infrastructure.ApiClient
import org.junit.After
import org.junit.Assert.assertEquals
import org.junit.Assert.assertNotNull
import org.junit.Assert.assertTrue
import org.junit.Before
import org.junit.Test

class ApiUpdateBackendTest {
    private val server = MockWebServer()

    @Before fun start() { server.start(); ApiClient.accessToken = "tok-cedar" }
    @After fun stop() { ApiClient.accessToken = null; server.shutdown() }

    private fun backend() = ApiUpdateBackend(server.url("/").toString())

    @Test fun askingSendsThePackageTheVersionAndTheSession() = runBlocking {
        server.enqueue(MockResponse().setBody("""{"state":"newer","release":"1.0.0-alpha.30","notes":"Notes.","build":{"package":"org.famlogic.app.dev","product":"app","edition":"foss","versionName":"1.0.0-alpha.30","versionCode":30,"size":17,"sha256":"aa","signerSha256":"bb"},"downloadPath":"/v1/app-update/file/org.famlogic.app.dev"}"""))
        val a = backend().check("org.famlogic.app.dev", 12)
        val req = server.takeRequest()
        assertEquals("/v1/app-update?package=org.famlogic.app.dev&versionCode=12", req.path)
        assertEquals("Bearer tok-cedar", req.getHeader("Authorization"))
        assertEquals("newer", a.state)
        assertEquals(30L, a.build!!.versionCode)
        assertEquals("org.famlogic.app.dev", a.build!!.packageName)
        assertEquals("/v1/app-update/file/org.famlogic.app.dev", a.downloadPath)
    }

    @Test fun aSignedOutSessionIsSaidPlainly() = runBlocking {
        server.enqueue(MockResponse().setResponseCode(401).setBody("""{"error":"not signed in"}"""))
        try {
            backend().check("org.famlogic.app.dev", 1)
            throw AssertionError("expected a refusal")
        } catch (e: UpdateFailure) {
            assertTrue(e.signedOut)
        }
    }

    @Test fun anOddAnswerIsNotTrusted() = runBlocking {
        server.enqueue(MockResponse().setBody("not json"))
        try {
            backend().check("org.famlogic.app.dev", 1)
            throw AssertionError("expected a refusal")
        } catch (e: UpdateFailure) {
            assertEquals(UpdateWords.COULD_NOT_CHECK, e.message)
        }
    }

    @Test fun downloadSavesTheFileWithProgressAndTheSession() = runBlocking {
        server.enqueue(MockResponse().setBody(Buffer().write("0123456789".toByteArray())))
        val f = File.createTempFile("dl", ".apk")
        var last = 0L
        backend().download("/v1/app-update/file/org.famlogic.app.dev", f) { last = it }
        val req = server.takeRequest()
        assertEquals("/v1/app-update/file/org.famlogic.app.dev", req.path)
        assertEquals("Bearer tok-cedar", req.getHeader("Authorization"))
        assertEquals("0123456789", f.readText())
        assertEquals(10L, last)
    }

    @Test fun downloadNeverFollowsAFullAddress() = runBlocking {
        for (p in listOf("https://evil.example/x.apk", "//evil.example/x", "x.apk")) {
            try {
                backend().download(p, File.createTempFile("dl", ".apk")) {}
                throw AssertionError("expected a refusal for $p")
            } catch (e: UpdateFailure) {
                assertEquals(UpdateWords.BAD_LINK, e.message)
            }
        }
        assertEquals(0, server.requestCount)
    }

    @Test fun aBusyServerIsToldPlainly() = runBlocking {
        server.enqueue(MockResponse().setResponseCode(429).setBody("""{"error":"busy"}"""))
        try {
            backend().download("/v1/app-update/file/org.famlogic.app.dev", File.createTempFile("dl", ".apk")) {}
            throw AssertionError("expected a refusal")
        } catch (e: UpdateFailure) {
            assertNotNull(e.message)
            assertTrue(e.message!!.contains("busy"))
        }
    }
}
