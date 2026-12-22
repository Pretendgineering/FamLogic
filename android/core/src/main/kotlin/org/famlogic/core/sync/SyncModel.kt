package org.famlogic.core.sync

import java.io.IOException
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.flow.MutableStateFlow
import kotlinx.coroutines.flow.StateFlow
import kotlinx.coroutines.flow.update
import kotlinx.coroutines.launch
import okhttp3.Call
import okhttp3.OkHttpClient
import okhttp3.Request
import org.famlogic.core.api.apis.DeliveryApi
import org.famlogic.core.api.infrastructure.ApiClient
import org.famlogic.core.api.infrastructure.ClientException
import org.famlogic.core.session.ShellProblem

/** What the live stream and the change feed need from the server. */
interface SyncBackend {
    suspend fun changes(groupId: String, after: Long): ChangePage
    val transport: LiveTransport? get() = null
    fun token(): String? = null
}

object NoSyncBackend : SyncBackend {
    override suspend fun changes(groupId: String, after: Long) = ChangePage(emptyList(), after)
}

class ApiSyncBackend(private val baseUrl: String, client: Call.Factory = ApiClient.defaultClient) : SyncBackend {
    private val api = DeliveryApi(baseUrl, client)
    private val calls = client

    override suspend fun changes(groupId: String, after: Long) = try {
        val page = api.groupChanges(groupId, after)
        ChangePage(page.changes.map { FeedChange(it.seq, it.kind, it.recordId, it.at.toString()) }, page.next)
    } catch (e: ClientException) {
        throw if (e.statusCode == 401) ShellProblem("You were signed out. Sign in again.", signedOut = true) else ShellProblem("Could not read the changes.")
    } catch (e: IOException) {
        throw ShellProblem("Cannot reach the server. Check the connection and try again.", offline = true)
    }

    override fun token(): String? = ApiClient.accessToken

    override val transport = LiveTransport { token ->
        val req = Request.Builder().url(baseUrl.trimEnd('/') + "/v1/events").header("Authorization", "Bearer $token").header("Accept", "text/event-stream").build()
        // A stream has no read timeout of its own: the server sends keep-alives, and the loop reconnects if they stop.
        val streaming = (calls as? OkHttpClient)?.newBuilder()?.readTimeout(java.time.Duration.ZERO)?.build() ?: calls
        val resp = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) { streaming.newCall(req).execute() }
        object : LiveConnection {
            override val status = resp.code
            override suspend fun readChunks(onChunk: (String) -> Unit) = kotlinx.coroutines.withContext(kotlinx.coroutines.Dispatchers.IO) {
                val src = resp.body?.source() ?: return@withContext
                val buf = okio.Buffer()
                while (!src.exhausted()) {
                    val n = src.read(buf, 8192)
                    if (n <= 0) break
                    onChunk(buf.readUtf8())
                }
            }
            override fun close() { resp.close() }
        }
    }
}

data class SyncState(
    val live: LiveState = LiveState.Connecting,
    val changesSeen: Int = 0,
    val pending: Int = 0,
    val rejected: Int = 0,
    /** The device itself has no connection (reported by the app). */
    val deviceOnline: Boolean = true,
) {
    /** Offline means the device has no network or the live stream cannot be reached. */
    val offline: Boolean get() = !deviceOnline || live == LiveState.Offline
    val liveWords: String get() = when (live) { LiveState.Live -> "on"; LiveState.Connecting -> "connecting"; LiveState.Offline -> "reconnecting" }
    fun changesWords(): String = if (changesSeen == 0) "" else "$changesSeen ${if (changesSeen == 1) "change" else "changes"} seen"
}

/**
 * Keeps the app's view in step with the server: follows the live stream, catches the open group up through its
 * change feed, counts what moved (screens reload when [SyncState.changesSeen] changes), and sends queued
 * changes from the outbox when the connection returns.
 */
class SyncModel(
    private val backend: () -> SyncBackend?,
    private val outbox: Outbox,
    private val cursors: CursorStore,
    private val scope: CoroutineScope,
    private val onSignedOut: () -> Unit = {},
    /** Sends one queued change; null means nothing is sent yet (no screen queues changes). */
    private val sender: (suspend (Command) -> SendResult)? = null,
    private val wait: suspend (Long) -> Unit = { kotlinx.coroutines.delay(it) },
) {
    private val _state = MutableStateFlow(SyncState())
    val state: StateFlow<SyncState> = _state
    private var stream: LiveStream? = null
    private var active: String? = null

    private val feed = ChangeFeed(
        read = { g, after -> backend()?.changes(g, after) ?: ChangePage(emptyList(), after) },
        cursors = cursors,
        onChanges = { _, c -> _state.update { it.copy(changesSeen = it.changesSeen + c.size) } },
    )

    fun setActive(groupId: String?) { active = groupId }
    fun setDeviceOnline(online: Boolean) = _state.update { it.copy(deviceOnline = online) }

    fun refreshPending() {
        val rows = outbox.list()
        _state.update { it.copy(pending = rows.count { r -> r.command.state == "pending" }, rejected = rows.count { r -> r.command.state == "rejected" }) }
    }

    fun start() {
        val b = backend() ?: return
        val t = b.transport ?: return
        stream?.stop()
        refreshPending()
        stream = LiveStream(
            token = { b.token() },
            transport = t,
            scope = scope,
            onHint = { h -> if (h.group == active) scope.launch { catchUp(h.group) } },
            onState = { s ->
                val was = _state.value.live
                _state.update { it.copy(live = s) }
                if (s == LiveState.Live && was != LiveState.Live) scope.launch { flush() }
            },
            wait = wait,
        ).also { it.start() }
    }

    fun stop() { stream?.stop(); stream = null }

    private suspend fun catchUp(group: String) {
        try { feed.catchUp(group) } catch (p: ShellProblem) { if (p.signedOut) onSignedOut() }
    }

    /** Catch the open group up now, for example when it is first shown. */
    fun catchUpActive() { active?.let { g -> scope.launch { catchUp(g) } } }

    private suspend fun flush() {
        val send = sender ?: return
        outbox.flush(send)
        refreshPending()
    }

    /** Keeps a change on this device until the connection returns, and says so in the pending count. */
    fun queue(kind: String, groupId: String, payload: Map<String, Any?>, recordId: String?, expectedRevision: Int?): String {
        val id = outbox.enqueue(kind, groupId, payload, recordId, expectedRevision)
        refreshPending()
        return id
    }

    fun waiting(groupId: String) = outbox.list().filter { it.command.state == "pending" && it.command.groupId == groupId }.map { it.command }

    fun dismiss(key: String) { outbox.dismiss(key); refreshPending() }
    fun rejectedChanges() = outbox.list().filter { it.command.state == "rejected" }

    fun clear() { stop(); active = null; _state.value = SyncState(deviceOnline = _state.value.deviceOnline) }
}
