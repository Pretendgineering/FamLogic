package org.famlogic.core.sync

import com.squareup.moshi.JsonClass
import com.squareup.moshi.Moshi
import com.squareup.moshi.kotlin.reflect.KotlinJsonAdapterFactory
import kotlinx.coroutines.CoroutineScope
import kotlinx.coroutines.Job
import kotlinx.coroutines.delay
import kotlinx.coroutines.isActive
import kotlinx.coroutines.launch

/** "Group X is now at sequence N". It carries no record contents (spec 12.7). */
data class Hint(val group: String, val seq: Long)

enum class LiveState { Connecting, Live, Offline }

/** Splits a text stream into events. Comment lines (keep-alives) are ignored. Same rules as the web's SseParser. */
class SseParser {
    data class Event(val event: String, val data: String)

    private var buf = ""

    fun push(text: String): List<Event> {
        buf += text.replace("\r\n", "\n")
        val out = mutableListOf<Event>()
        while (true) {
            val i = buf.indexOf("\n\n")
            if (i < 0) break
            val block = buf.substring(0, i)
            buf = buf.substring(i + 2)
            var event = "message"
            val data = mutableListOf<String>()
            for (line in block.split("\n")) {
                if (line.startsWith(":") || line.isEmpty()) continue
                val c = line.indexOf(':')
                val field = if (c < 0) line else line.substring(0, c)
                val value = if (c < 0) "" else line.substring(c + 1).removePrefix(" ")
                if (field == "event") event = value else if (field == "data") data += value
            }
            if (data.isNotEmpty()) out += Event(event, data.joinToString("\n"))
        }
        return out
    }
}

@JsonClass(generateAdapter = false)
internal data class HintJson(val group: String? = null, val seq: Double? = null)

@JsonClass(generateAdapter = false)
internal data class NoticeJson(val pending: Double? = null)

/** The number of alerts waiting for this device, from a `notice` event. */
fun parseNotice(data: String): Int? = try {
    Moshi.Builder().add(KotlinJsonAdapterFactory()).build().adapter(NoticeJson::class.java).fromJson(data)?.pending?.toInt()
} catch (_: Exception) {
    null
}

fun parseHint(data: String): Hint? = try {
    val v = Moshi.Builder().add(KotlinJsonAdapterFactory()).build().adapter(HintJson::class.java).fromJson(data)
    if (v?.group != null && v.seq != null) Hint(v.group, v.seq.toLong()) else null
} catch (_: Exception) {
    null
}

/** One open event stream. [status] 401 means signed out or revoked; [readChunks] feeds text until the stream ends. */
interface LiveConnection {
    val status: Int
    suspend fun readChunks(onChunk: (String) -> Unit)
    fun close()
}

/** Opens the stream at /v1/events with the sign-in. Throws on a network failure. */
fun interface LiveTransport {
    suspend fun open(token: String): LiveConnection
}

/**
 * One server-sent-events connection that says "group X is now at sequence N". It reconnects with a growing wait
 * (1 s up to 30 s) and stops for good on a refused sign-in. Same behaviour as the web's Live.
 */
class LiveStream(
    private val token: () -> String?,
    private val transport: LiveTransport,
    private val scope: CoroutineScope,
    private val onHint: (Hint) -> Unit,
    private val onState: (LiveState) -> Unit,
    private val wait: suspend (Long) -> Unit = { delay(it) },
    /** Called with the number of alerts waiting for this device whenever the server says it changed. */
    private val onNotice: (Int) -> Unit = {},
) {
    private var job: Job? = null
    private var conn: LiveConnection? = null

    fun start() {
        if (job?.isActive == true) return
        job = scope.launch { loop() }
    }

    fun stop() {
        job?.cancel(); job = null
        runCatching { conn?.close() }; conn = null
    }

    private suspend fun loop() {
        var backoff = 1000L
        while (scope.isActive) {
            onState(LiveState.Connecting)
            try {
                val t = token() ?: return
                val c = transport.open(t)
                conn = c
                if (c.status == 401) { onState(LiveState.Offline); c.close(); return }  // signed out or revoked: do not keep asking
                if (c.status !in 200..299) throw java.io.IOException("stream refused")
                onState(LiveState.Live)
                backoff = 1000L
                val parser = SseParser()
                c.readChunks { chunk ->
                    for (ev in parser.push(chunk)) when (ev.event) {
                        "hint" -> parseHint(ev.data)?.let(onHint)
                        "notice" -> parseNotice(ev.data)?.let(onNotice)
                    }
                }
            } catch (e: kotlinx.coroutines.CancellationException) {
                throw e
            } catch (_: Exception) {
                // fall through to reconnect
            }
            if (!scope.isActive) return
            onState(LiveState.Offline)
            wait(backoff)
            backoff = minOf(backoff * 2, 30_000L)
        }
    }
}
