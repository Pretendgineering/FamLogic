package org.famlogic.core.appupdate

import com.squareup.moshi.Json
import com.squareup.moshi.Moshi
import com.squareup.moshi.kotlin.reflect.KotlinJsonAdapterFactory
import java.io.File
import java.io.IOException
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext
import okhttp3.Call
import okhttp3.HttpUrl
import okhttp3.HttpUrl.Companion.toHttpUrl
import okhttp3.Request
import org.famlogic.core.api.infrastructure.ApiClient

/** The server's answer, as it comes over the wire. */
private data class WireBuild(
    @Json(name = "package") val pkg: String,
    val versionName: String,
    val versionCode: Long,
    val size: Long,
    val sha256: String,
    val signerSha256: String,
)

private data class WireAnswer(
    val state: String,
    val reason: String? = null,
    val release: String? = null,
    val notes: String? = null,
    val build: WireBuild? = null,
    val downloadPath: String? = null,
)

/**
 * Talks to the server the person is signed in to, with that session's token, and to nothing else. [baseUrl] is the signed-in server.
 * A download path must start with a slash: it is joined onto [baseUrl], never followed as a full address.
 */
class ApiUpdateBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : UpdateBackend {
    private val adapter = Moshi.Builder().addLast(KotlinJsonAdapterFactory()).build().adapter(WireAnswer::class.java)

    private fun request(url: HttpUrl) = Request.Builder().url(url).get().apply { ApiClient.accessToken?.let { header("Authorization", "Bearer $it") } }.build()

    private fun refusal(code: Int): UpdateFailure = when (code) {
        401 -> UpdateFailure("You were signed out. Sign in again.", signedOut = true)
        429 -> UpdateFailure("The server is busy with other downloads. Try again in a moment.")
        else -> UpdateFailure("")
    }

    override suspend fun check(packageName: String, installedVersionCode: Long): ServerAnswer = withContext(Dispatchers.IO) {
        val url = baseUrl.trimEnd('/').toHttpUrl().newBuilder().addPathSegments("v1/app-update")
            .addQueryParameter("package", packageName).addQueryParameter("versionCode", installedVersionCode.toString()).build()
        client.newCall(request(url)).execute().use { r ->
            if (!r.isSuccessful) throw refusal(r.code).let { if (it.message.isNullOrEmpty()) UpdateFailure(UpdateWords.COULD_NOT_CHECK) else it }
            val body = r.body?.string().orEmpty()
            val w = try { adapter.fromJson(body) } catch (e: IOException) { null } catch (e: RuntimeException) { null } ?: throw UpdateFailure(UpdateWords.COULD_NOT_CHECK)
            ServerAnswer(
                state = w.state, reason = w.reason, release = w.release, notes = w.notes, downloadPath = w.downloadPath,
                build = w.build?.let { OfferedBuild(it.pkg, it.versionName, it.versionCode, it.size, it.sha256, it.signerSha256) },
            )
        }
    }

    override suspend fun download(downloadPath: String, into: File, progress: (Long) -> Unit) = withContext(Dispatchers.IO) {
        if (!downloadPath.startsWith("/") || downloadPath.startsWith("//")) throw UpdateFailure(UpdateWords.BAD_LINK)
        val url = (baseUrl.trimEnd('/') + downloadPath).toHttpUrl()
        client.newCall(request(url)).execute().use { r ->
            if (!r.isSuccessful) throw refusal(r.code).let { if (it.message.isNullOrEmpty()) UpdateFailure(UpdateWords.COULD_NOT_DOWNLOAD) else it }
            var total = 0L
            r.body!!.byteStream().use { input ->
                into.outputStream().use { out ->
                    val buf = ByteArray(1 shl 16)
                    while (true) {
                        val n = input.read(buf)
                        if (n < 0) break
                        out.write(buf, 0, n)
                        total += n
                        progress(total)
                    }
                }
            }
        }
    }
}
