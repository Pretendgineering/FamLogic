package org.famlogic.core.sync

import com.squareup.moshi.Moshi
import com.squareup.moshi.Types
import com.squareup.moshi.kotlin.reflect.KotlinJsonAdapterFactory
import java.io.File
import java.time.Instant
import java.util.Base64
import java.util.UUID
import javax.crypto.Cipher
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * A change made without a connection (spec 04D, 12.7). Each keeps its [requestId] across retries so the server
 * applies it once. [state] is "pending" or "rejected"; [reason] says why the server refused it.
 */
data class Command(
    val requestId: String,
    val kind: String,
    val groupId: String,
    val recordId: String? = null,
    /** The revision the change was made against, so the server can merge or flag a conflict. */
    val expectedRevision: Int? = null,
    val payload: Map<String, Any?> = emptyMap(),
    val createdAt: String,
    val attempts: Int = 0,
    val state: String = "pending",
    val reason: String? = null,
)

/** Things that need a connection and so cannot wait in the outbox (04D, 12.7). */
private val NEEDS_CONNECTION = setOf(
    "elevation.start", "grant.change", "preset.change", "sharing.change", "record.delete-others",
    "record.purge", "bulk.action", "money.transfer", "reward.spend", "account.change",
)

class NeedsConnection(val kind: String) : Exception("This needs a connection. Try again when you are online.")

fun deferrable(kind: String) = kind !in NEEDS_CONNECTION

/** A key-value store the outbox keeps its commands in. */
interface OutboxStorage {
    fun all(): List<Pair<String, String>>
    fun put(key: String, value: String)
    fun remove(key: String)
}

class MemoryOutboxStorage : OutboxStorage {
    private val m = java.util.TreeMap<String, String>()
    override fun all() = m.map { it.key to it.value }
    override fun put(key: String, value: String) { m[key] = value }
    override fun remove(key: String) { m.remove(key) }
}

/** One file per change in [dir], named by a safe form of the key. */
class FileOutboxStorage(private val dir: File) : OutboxStorage {
    init { dir.mkdirs() }
    private fun name(key: String) = Base64.getUrlEncoder().withoutPadding().encodeToString(key.toByteArray())
    private fun key(file: File) = String(Base64.getUrlDecoder().decode(file.name))
    override fun all() = (dir.listFiles() ?: emptyArray()).filter { it.isFile }.mapNotNull { f -> runCatching { key(f) to f.readText() }.getOrNull() }
    override fun put(key: String, value: String) { File(dir, name(key)).writeText(value) }
    override fun remove(key: String) { File(dir, name(key)).delete() }
}

/** Encrypts every stored command with AES-GCM, so pending changes are unreadable at rest. A row that cannot be opened is dropped, not trusted. */
class SealedOutboxStorage(private val inner: OutboxStorage, private val key: SecretKey) : OutboxStorage {
    private val rng = java.security.SecureRandom()

    override fun all(): List<Pair<String, String>> {
        val out = mutableListOf<Pair<String, String>>()
        for ((k, v) in inner.all()) {
            try {
                val raw = Base64.getDecoder().decode(v)
                val c = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.DECRYPT_MODE, key, GCMParameterSpec(128, raw.copyOfRange(0, 12))) }
                out += k to String(c.doFinal(raw.copyOfRange(12, raw.size)))
            } catch (_: Exception) {
                inner.remove(k)
            }
        }
        return out
    }

    override fun put(key: String, value: String) {
        val iv = ByteArray(12).also { rng.nextBytes(it) }
        val c = Cipher.getInstance("AES/GCM/NoPadding").apply { init(Cipher.ENCRYPT_MODE, this@SealedOutboxStorage.key, GCMParameterSpec(128, iv)) }
        inner.put(key, Base64.getEncoder().encodeToString(iv + c.doFinal(value.toByteArray())))
    }

    override fun remove(key: String) = inner.remove(key)
}

/** What the server said about one command. */
sealed class SendResult {
    object Ok : SendResult()
    object Retry : SendResult()
    data class Refused(val reason: String) : SendResult()
}

data class FlushResult(val sent: Int, val rejected: Int, val stoppedOffline: Boolean)

class Outbox(
    private val store: OutboxStorage,
    private val newId: () -> String = { UUID.randomUUID().toString() },
    private val now: () -> Instant = { Instant.now() },
) {
    private val adapter = Moshi.Builder().add(KotlinJsonAdapterFactory()).build()
        .adapter(Command::class.java)

    /** Queue a change. Returns its requestId. Throws [NeedsConnection] for kinds that cannot wait. */
    fun enqueue(kind: String, groupId: String, payload: Map<String, Any?> = emptyMap(), recordId: String? = null, expectedRevision: Int? = null): String {
        if (!deferrable(kind)) throw NeedsConnection(kind)
        val created = now().toString()
        val cmd = Command(newId(), kind, groupId, recordId, expectedRevision, payload, created)
        store.put("$created|${cmd.requestId}", adapter.toJson(cmd))
        return cmd.requestId
    }

    data class Row(val key: String, val command: Command)

    fun list(): List<Row> {
        val out = mutableListOf<Row>()
        for ((k, v) in store.all()) {
            val c = runCatching { adapter.fromJson(v) }.getOrNull()
            if (c == null) store.remove(k) else out += Row(k, c)
        }
        return out.sortedBy { it.key }
    }

    fun pendingCount() = list().count { it.command.state == "pending" }

    /**
     * Send waiting changes oldest first, each with the requestId it was queued with, so a retry never applies twice.
     * A connection failure stops the run and keeps everything; a refusal keeps the change marked rejected with the
     * reason, for the person to review.
     */
    suspend fun flush(send: suspend (Command) -> SendResult): FlushResult {
        var sent = 0
        var rejected = 0
        for (row in list()) {
            val c = row.command
            if (c.state != "pending") continue
            val r = try { send(c) } catch (e: kotlinx.coroutines.CancellationException) { throw e } catch (_: Exception) { SendResult.Retry }
            when (r) {
                SendResult.Ok -> { store.remove(row.key); sent++ }
                SendResult.Retry -> { store.put(row.key, adapter.toJson(c.copy(attempts = c.attempts + 1))); return FlushResult(sent, rejected, true) }
                is SendResult.Refused -> { store.put(row.key, adapter.toJson(c.copy(state = "rejected", reason = r.reason, attempts = c.attempts + 1))); rejected++ }
            }
        }
        return FlushResult(sent, rejected, false)
    }

    /** Remove a rejected change once the person has seen it. */
    fun dismiss(key: String) = store.remove(key)
}
