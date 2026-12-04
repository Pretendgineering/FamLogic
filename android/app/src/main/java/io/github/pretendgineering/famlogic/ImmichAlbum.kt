package io.github.pretendgineering.famlogic

import java.io.IOException
import java.io.Reader
import java.net.URI
import java.net.URLEncoder
import kotlin.random.Random

/*
 * An Immich shared link for the picture frame, read a little at a time.
 *
 * Newer Immich servers don't list an album's photos in the shared link's answer at all (the
 * frame used to wait for them for ever, "Loading…"); its photos come from the album's
 * timeline, a month at a time. Older servers list every photo there, which for a big album
 * is a very large answer. So: answers are read as they stream in, keeping only photo ids (and
 * at most [maxIds] of them), and the frame asks for one month's ids at a time and one photo
 * at a time. The link's key never goes into an error message.
 */

/** Something went wrong with the link; [message] is fit to show (no link or key in it). */
class ImmichError(message: String) : IOException(message)

/** An HTTP answer that wasn't a success. */
class ImmichHttpError(val code: Int) : IOException("HTTP $code")

/** A link's photos so far. [assets]: listed in the answer (one-by-one shares, older servers). */
internal data class ImmichLink(val type: String, val albumId: String, val assets: List<String>)

internal class ImmichAlbum(
    link: String,
    /** Reads one answer from the server: a path with its query, and what to do with the body. */
    private val get: suspend (path: String, read: (Reader) -> Any?) -> Any?,
    private val rnd: Random = Random.Default,
    private val maxIds: Int = 500,
) {
    private val host: String
    private val auth: String // key=… or slug=…, for every request

    init {
        val uri = runCatching { URI(link.trim()) }.getOrNull()
        if (uri?.scheme == null || uri.host == null || (uri.scheme != "http" && uri.scheme != "https")) {
            throw ImmichError("That doesn't look like an Immich share link.")
        }
        host = uri.scheme + "://" + uri.rawAuthority
        val parts = uri.path.orEmpty().trimEnd('/').split('/')
        val last = parts.lastOrNull().orEmpty()
        val key = uri.rawQuery?.split('&')?.firstOrNull { it.startsWith("key=") }?.removePrefix("key=")
        auth = when {
            !key.isNullOrEmpty() -> "key=$key"
            parts.size >= 2 && parts[parts.size - 2] == "s" && last.isNotEmpty() -> "slug=" + enc(last)
            parts.size >= 2 && parts[parts.size - 2] == "share" && last.isNotEmpty() -> "key=" + enc(last)
            else -> throw ImmichError("That doesn't look like an Immich share link (…/share/… or …/s/…).")
        }
    }

    private var resolved = false
    private var listed: List<String>? = null // the link's own list, shuffled
    private var listedAt = 0
    private var buckets: List<Pair<String, Int>> = emptyList() // month → how many
    private var albumId = ""
    private var lastBucket = -1
    private val pool = ArrayDeque<String>() // ids to show next, from one month

    /** The address of the next photo's preview, or null if the link has no photos. */
    suspend fun next(): String? {
        if (!resolved) resolve()
        listed?.let { ids ->
            if (ids.isEmpty()) return null
            if (listedAt >= ids.size) { listed = ids.shuffled(rnd); listedAt = 0 }
            return previewUrl(listed!![listedAt++])
        }
        if (pool.isEmpty()) fillPool()
        return pool.removeFirstOrNull()?.let(::previewUrl)
    }

    fun previewUrl(id: String) = "$host/api/assets/${enc(id)}/thumbnail?size=preview&$auth"

    private suspend fun resolve() {
        val link = request("/api/shared-links/me?$auth") { parseSharedLink(it, maxIds, rnd) } as ImmichLink
        if (link.assets.isNotEmpty() || link.albumId.isEmpty()) {
            listed = link.assets.shuffled(rnd)
        } else {
            albumId = link.albumId
            val q = "albumId=${enc(albumId)}&$auth"
            // Older servers want a bucket size; newer ones don't know it.
            @Suppress("UNCHECKED_CAST")
            buckets = (try {
                request("/api/timeline/buckets?$q") { parseBuckets(it) }
            } catch (e: ImmichHttpError) {
                if (e.code != 400) throw e
                request("/api/timeline/buckets?size=MONTH&$q") { parseBuckets(it) }
            } as List<Pair<String, Int>>).filter { it.second > 0 }
        }
        resolved = true
    }

    /** Fills the pool from one month, chosen by how many photos it has (not the last one again). */
    private suspend fun fillPool() {
        if (buckets.isEmpty()) return
        val tried = HashSet<Int>()
        while (pool.isEmpty() && tried.size < buckets.size) {
            val i = pickBucket(tried)
            tried += i
            lastBucket = i
            val q = "albumId=${enc(albumId)}&timeBucket=${enc(buckets[i].first)}&$auth"
            @Suppress("UNCHECKED_CAST")
            val ids = (try {
                request("/api/timeline/bucket?$q") { parseBucket(it, maxIds, rnd) }
            } catch (e: ImmichHttpError) {
                if (e.code != 400) throw e
                request("/api/timeline/bucket?size=MONTH&$q") { parseBucket(it, maxIds, rnd) }
            }) as List<String>
            pool.addAll(ids.shuffled(rnd))
        }
    }

    private fun pickBucket(tried: Set<Int>): Int {
        val open = buckets.indices.filter { it !in tried && (it != lastBucket || buckets.size == 1 || tried.size == buckets.size - 1) }
        val choices = open.ifEmpty { buckets.indices.filter { it !in tried } }
        var r = rnd.nextLong(choices.sumOf { buckets[it].second.toLong() }.coerceAtLeast(1))
        for (i in choices) { r -= buckets[i].second; if (r < 0) return i }
        return choices.last()
    }

    private suspend fun request(path: String, read: (Reader) -> Any?): Any? = try {
        get(path, read)
    } catch (e: ImmichHttpError) {
        when (e.code) {
            400 -> throw e // the caller may try the older way
            401, 403 -> throw ImmichError("Immich didn't accept the link. It may need a password, which the frame can't use, or it was taken back.")
            404, 410 -> throw ImmichError("That share link isn't there any more (it may have expired).")
            else -> throw ImmichError("Immich had a problem (error ${e.code}). Try again later.")
        }
    } catch (e: ImmichError) {
        throw e
    } catch (e: JsonScan.Malformed) {
        throw ImmichError("Immich answered with something the frame doesn't understand.")
    } catch (e: IOException) {
        throw ImmichError("Couldn't reach Immich. Check the phone is online and can reach the server.")
    }

    companion object {
        fun enc(s: String): String = URLEncoder.encode(s, "UTF-8").replace("+", "%20")

        /** The link's type, its album, and the photos it lists itself (at most [cap], a fair sample). */
        fun parseSharedLink(r: Reader, cap: Int, rnd: Random): ImmichLink {
            val j = JsonScan(r)
            var type = ""
            var albumId = ""
            val ids = Sample(cap, rnd)
            j.beginObject()
            while (j.hasNext()) {
                when (j.nextName()) {
                    "type" -> type = j.nextScalar()
                    "assets" -> readAssets(j, ids)
                    "album" -> if (j.peek() == '{') {
                        j.beginObject()
                        while (j.hasNext()) when (j.nextName()) {
                            "id" -> albumId = j.nextScalar()
                            "assets" -> readAssets(j, ids) // older servers
                            else -> j.skipValue()
                        }
                        j.endObject()
                    } else j.skipValue()
                    else -> j.skipValue()
                }
            }
            j.endObject()
            return ImmichLink(type, albumId, ids.items())
        }

        /** The album's months: [{timeBucket, count}]. */
        fun parseBuckets(r: Reader): List<Pair<String, Int>> {
            val j = JsonScan(r)
            val out = ArrayList<Pair<String, Int>>()
            j.beginArray()
            while (j.hasNext()) {
                var bucket = ""
                var count = 0
                j.beginObject()
                while (j.hasNext()) when (j.nextName()) {
                    "timeBucket" -> bucket = j.nextScalar()
                    "count" -> count = j.nextScalar().toDoubleOrNull()?.toInt() ?: 0
                    else -> j.skipValue()
                }
                j.endObject()
                if (bucket.isNotEmpty()) out += bucket to count
            }
            j.endArray()
            return out
        }

        /**
         * One month's photo ids (not videos), at most [cap]: newer servers answer in columns
         * ({id: […], isImage: […]}), older ones with a list of assets.
         */
        fun parseBucket(r: Reader, cap: Int, rnd: Random): List<String> {
            val j = JsonScan(r)
            val ids = Sample(cap, rnd)
            if (j.peek() == '[') {
                readAssets(j, ids)
                return ids.items()
            }
            // Columns: keep ids in order, and which are photos; then pair them up.
            val all = ArrayList<String>()
            val image = ArrayList<Boolean>()
            j.beginObject()
            while (j.hasNext()) when (j.nextName()) {
                "id" -> { j.beginArray(); while (j.hasNext()) all += j.nextScalar(); j.endArray() }
                "isImage" -> { j.beginArray(); while (j.hasNext()) image += j.nextScalar() != "false"; j.endArray() }
                else -> j.skipValue()
            }
            j.endObject()
            all.forEachIndexed { i, id -> if (image.getOrElse(i) { true }) ids.offer(id) }
            return ids.items()
        }

        private fun readAssets(j: JsonScan, ids: Sample) {
            if (j.peek() != '[') { j.skipValue(); return }
            j.beginArray()
            while (j.hasNext()) {
                if (j.peek() != '{') { j.skipValue(); continue }
                var id = ""
                var type = "IMAGE"
                j.beginObject()
                while (j.hasNext()) when (j.nextName()) {
                    "id" -> id = j.nextScalar()
                    "type" -> type = j.nextScalar()
                    else -> j.skipValue()
                }
                j.endObject()
                if (id.isNotEmpty() && type == "IMAGE") ids.offer(id)
            }
            j.endArray()
        }
    }

    /** At most [cap] items, each seen one as likely to be kept as any other. */
    internal class Sample(private val cap: Int, private val rnd: Random) {
        private val kept = ArrayList<String>()
        private var seen = 0L
        fun offer(s: String) {
            seen++
            if (kept.size < cap) kept += s
            else { val i = rnd.nextLong(seen); if (i < cap) kept[i.toInt()] = s }
        }
        fun items(): List<String> = kept
    }
}

/**
 * Just enough of a streaming JSON reader to pick ids out of big answers without holding them
 * whole: objects, arrays, strings, numbers, true, false and null. Commas and colons are
 * treated as spacing (the caller knows the shape it expects).
 */
internal class JsonScan(private val r: Reader) {
    class Malformed(what: String) : IOException(what)

    private var ahead = -2

    private fun peekChar(): Int { if (ahead == -2) ahead = r.read(); return ahead }
    private fun readChar(): Int { val c = peekChar(); ahead = -2; return c }
    private fun skipSpace() {
        while (true) {
            when (peekChar()) {
                ' '.code, '\n'.code, '\r'.code, '\t'.code, ','.code, ':'.code -> readChar()
                else -> return
            }
        }
    }

    /** The next thing's first character ('{', '[', '"', '}', ']', or the start of a number or word); '\u0000' at the end. */
    fun peek(): Char { skipSpace(); val c = peekChar(); return if (c < 0) '\u0000' else c.toChar() }

    private fun expect(c: Char) { if (peek() != c) throw Malformed("expected $c"); readChar() }
    fun beginObject() = expect('{')
    fun endObject() = expect('}')
    fun beginArray() = expect('[')
    fun endArray() = expect(']')
    fun hasNext(): Boolean { val c = peek(); return c != '}' && c != ']' && c != '\u0000' }

    fun nextName(): String = nextString()

    /** A string, number, true, false or null, as text (null as ""). */
    fun nextScalar(): String = when (peek()) {
        '"' -> nextString()
        '{', '[', '}', ']', '\u0000' -> throw Malformed("expected a value")
        else -> {
            val sb = StringBuilder()
            while (true) {
                val c = peekChar()
                if (c < 0 || c == ','.code || c == '}'.code || c == ']'.code || c == ' '.code || c == '\n'.code || c == '\r'.code || c == '\t'.code || c == ':'.code) break
                sb.append(readChar().toChar())
                if (sb.length > 64) throw Malformed("a word too long")
            }
            sb.toString().let { if (it == "null") "" else it }
        }
    }

    fun nextString(): String {
        expect('"')
        val sb = StringBuilder()
        while (true) {
            val c = readChar()
            when {
                c < 0 -> throw Malformed("unfinished string")
                c == '"'.code -> return sb.toString()
                c == '\\'.code -> when (val e = readChar()) {
                    'n'.code -> sb.append('\n'); 't'.code -> sb.append('\t'); 'r'.code -> sb.append('\r')
                    'b'.code -> sb.append('\b'); 'f'.code -> sb.append('\u000c')
                    'u'.code -> {
                        var v = 0
                        repeat(4) { v = v * 16 + Character.digit(readChar(), 16).also { d -> if (d < 0) throw Malformed("bad \\u") } }
                        sb.append(v.toChar())
                    }
                    else -> if (e < 0) throw Malformed("unfinished string") else sb.append(e.toChar())
                }
                // Very long strings (a description, say) are read through but not kept whole.
                sb.length < 4096 -> sb.append(c.toChar())
            }
        }
    }

    fun skipValue() {
        when (peek()) {
            '{' -> { beginObject(); while (hasNext()) { nextName(); skipValue() }; endObject() }
            '[' -> { beginArray(); while (hasNext()) skipValue(); endArray() }
            else -> nextScalar()
        }
    }
}
