package org.famlogic.core.photos

import java.io.IOException
import kotlin.random.Random
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import kotlinx.coroutines.Dispatchers
import okhttp3.Call
import okhttp3.Request
import org.famlogic.core.api.apis.MediaApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.session.ShellProblem

/** One picture a person may see: which album it is in and the stored file to fetch. */
data class PictureRef(val albumId: String, val photoId: String, val fileId: String)

interface PicturesBackend {
    /** Pictures from the albums this person may see in the group, newest first, at most [limit]. */
    suspend fun pictures(groupId: String, limit: Int): List<PictureRef>
    suspend fun bytes(groupId: String, fileId: String): ByteArray
}

object NoPicturesBackend : PicturesBackend {
    override suspend fun pictures(groupId: String, limit: Int): List<PictureRef> = emptyList()
    override suspend fun bytes(groupId: String, fileId: String): ByteArray = error("no server")
}

class ApiPicturesBackend(private val baseUrl: String, private val client: Call.Factory = ApiClient.defaultClient) : PicturesBackend {
    private val api = MediaApi(baseUrl, client)

    override suspend fun pictures(groupId: String, limit: Int) = guarded {
        val out = ArrayList<PictureRef>()
        for (a in api.listAlbums(groupId).albums) {
            if (out.size >= limit) break
            for (p in api.listAlbumPhotos(groupId, a.id).photos) {
                if (out.size >= limit) break
                out += PictureRef(a.id, p.id, p.fileId)
            }
        }
        out
    }

    override suspend fun bytes(groupId: String, fileId: String): ByteArray = guarded {
        withContext(Dispatchers.IO) {
            val token = ApiClient.accessToken
            val req = Request.Builder().url(baseUrl.trimEnd('/') + "/v1/groups/$groupId/blobs/$fileId")
                .apply { if (token != null) header("Authorization", "Bearer $token") }.build()
            client.newCall(req).execute().use { r ->
                if (r.code == 401) throw ShellProblem("You were signed out. Sign in again.", signedOut = true)
                if (!r.isSuccessful) throw ShellProblem("That picture is not available.")
                r.body?.bytes() ?: throw ShellProblem("That picture is not available.")
            }
        }
    }

    private suspend fun <T> guarded(block: suspend () -> T): T = try {
        block()
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem("The pictures are not available.")
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }
}

data class PicturesState(val loaded: Boolean = false, val refs: List<PictureRef> = emptyList(), val groupId: String = "")

/** The pictures behind the Picture frame tile on a signed-in Home, in the order the tile is set to. */
class PicturesModel(
    private val backend: () -> PicturesBackend?,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    private val seed: () -> Long = { System.currentTimeMillis() },
) {
    private val _state = MutableStateFlow(PicturesState())
    val state: StateFlow<PicturesState> = _state

    fun load(groupId: String) {
        scope.launch {
            val b = backend() ?: return@launch
            try {
                val refs = b.pictures(groupId, LIMIT)
                _state.value = PicturesState(true, refs, groupId)
            } catch (e: ShellProblem) {
                if (e.signedOut) onSignedOut()
                _state.update { if (it.groupId == groupId) it.copy(loaded = true) else PicturesState(true, emptyList(), groupId) }
            }
        }
    }

    /** The bytes of one picture, or null when it cannot be read now. */
    suspend fun bytes(ref: PictureRef): ByteArray? {
        val b = backend() ?: return null
        return try { b.bytes(_state.value.groupId, ref.fileId) } catch (e: ShellProblem) { if (e.signedOut) onSignedOut(); null } catch (_: Exception) { null }
    }

    /** The pictures in the tile's order: newest first, or shuffled the same way until the list changes. */
    fun ordered(order: String): List<PictureRef> {
        val refs = _state.value.refs
        return if (order == "shuffle") refs.shuffled(Random(seed() / SHUFFLE_WINDOW_MS)) else refs
    }

    fun clear() { _state.value = PicturesState() }

    companion object {
        const val LIMIT = 100
        /** A shuffle holds for an hour, so the tile does not reorder every time Home is drawn. */
        const val SHUFFLE_WINDOW_MS = 3_600_000L
    }
}
