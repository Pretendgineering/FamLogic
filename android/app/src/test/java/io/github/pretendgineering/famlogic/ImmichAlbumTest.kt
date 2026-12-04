package io.github.pretendgineering.famlogic

import kotlinx.coroutines.runBlocking
import org.junit.Assert.assertEquals
import org.junit.Assert.assertFalse
import org.junit.Assert.assertNull
import org.junit.Assert.assertTrue
import org.junit.Assert.fail
import org.junit.Test
import java.io.Reader
import java.io.StringReader
import kotlin.random.Random

/** The picture frame's Immich reader, against a stand-in server (no real photos or keys). */
class ImmichAlbumTest {
    private val key = "SECRETKEY123"
    private val link = "https://photos.example/share/$key"

    /** A stand-in Immich: answers by path, counts requests. */
    private class Fake(val answers: (String) -> Any) {
        val asked = mutableListOf<String>()
        val get: suspend (String, (Reader) -> Any?) -> Any? = { path, read ->
            asked += path
            when (val a = answers(path)) {
                is Int -> throw ImmichHttpError(a)
                is Throwable -> throw a
                else -> read(StringReader(a.toString()))
            }
        }
    }

    private fun assetsJson(n: Int, from: Int = 0, video: (Int) -> Boolean = { false }) =
        (from until from + n).joinToString(",", "[", "]") {
            """{"id":"a$it","type":"${if (video(it)) "VIDEO" else "IMAGE"}","exifInfo":{"make":"Cam","description":"x\"y"},"tags":[1,2,{"z":null}]}"""
        }

    @Test fun newerServerAlbumComesFromTheTimelineOneMonthAtATime() = runBlocking {
        // The shared link lists no photos (newer Immich): its album's months do.
        val months = (1..24).joinToString(",", "[", "]") { """{"timeBucket":"2024-${it}-01","count":1000}""" }
        val fake = Fake { p ->
            when {
                p.startsWith("/api/shared-links/me") -> """{"type":"ALBUM","album":{"id":"alb","albumName":"Big","assetCount":24000},"assets":[]}"""
                p.startsWith("/api/timeline/buckets") -> months
                p.startsWith("/api/timeline/bucket?") -> {
                    val ids = (0 until 1000).joinToString(",", "[", "]") { "\"m$it\"" }
                    val img = (0 until 1000).joinToString(",", "[", "]") { if (it % 10 == 0) "false" else "true" }
                    """{"id":$ids,"isImage":$img,"city":[],"ratio":[1.5]}"""
                }
                else -> 404
            }
        }
        val album = ImmichAlbum(link, fake.get, Random(1), maxIds = 200)
        val first = album.next()!!
        assertTrue(first.startsWith("https://photos.example/api/assets/m"))
        assertTrue(first.endsWith("/thumbnail?size=preview&key=$key"))
        // The first photo needed three small requests, not the whole album.
        assertEquals(3, fake.asked.size)
        assertTrue(fake.asked[2].contains("albumId=alb") && fake.asked[2].contains("timeBucket="))
        // A month gives at most 200 photos (videos left out) before another month is fetched.
        repeat(199) { val u = album.next()!!; val n = u.substringAfter("/assets/m").substringBefore("/").toInt(); assertFalse("video $n", n % 10 == 0) }
        assertEquals(3, fake.asked.size)
        album.next()
        assertEquals(4, fake.asked.size)
    }

    @Test fun olderServerWithEveryPhotoInTheLinkKeepsAFairBoundedSample() = runBlocking {
        val fake = Fake { p ->
            if (p.startsWith("/api/shared-links/me")) """{"type":"ALBUM","album":{"id":"alb","assets":${assetsJson(5000, video = { it % 2 == 1 })}}}""" else 404
        }
        val album = ImmichAlbum(link, fake.get, Random(2), maxIds = 300)
        val seen = HashSet<String>()
        repeat(300) { seen += album.next()!! }
        assertEquals(300, seen.size) // a round of 300 different photos
        assertTrue(seen.all { it.substringAfter("/assets/a").substringBefore("/").toInt() % 2 == 0 })
        // Drawn from the whole album, not just its first photos.
        assertTrue(seen.any { it.substringAfter("/assets/a").substringBefore("/").toInt() > 2500 })
        assertEquals(1, fake.asked.size)
    }

    @Test fun oneSharedPhoto() = runBlocking {
        val fake = Fake { """{"type":"INDIVIDUAL","assets":${assetsJson(1)}}""" }
        val album = ImmichAlbum(link, fake.get, Random(3))
        assertEquals("https://photos.example/api/assets/a0/thumbnail?size=preview&key=$key", album.next())
        assertEquals("https://photos.example/api/assets/a0/thumbnail?size=preview&key=$key", album.next())
    }

    @Test fun emptyAlbumAndVideosOnly() = runBlocking {
        val empty = Fake { p -> if (p.startsWith("/api/shared-links")) """{"type":"ALBUM","album":{"id":"e"}}""" else "[]" }
        assertNull(ImmichAlbum(link, empty.get).next())
        val videos = Fake { p ->
            when {
                p.startsWith("/api/shared-links") -> """{"type":"ALBUM","album":{"id":"v"}}"""
                p.startsWith("/api/timeline/buckets") -> """[{"timeBucket":"2024-01-01","count":2},{"timeBucket":"2024-02-01","count":1}]"""
                else -> """{"id":["x","y"],"isImage":[false,false]}"""
            }
        }
        assertNull(ImmichAlbum(link, videos.get).next())
        assertEquals(3 + 1, videos.asked.size) // each month tried once, then it gives up
    }

    @Test fun olderTimelineWantsASizeAndAnswersWithAssets() = runBlocking {
        val fake = Fake { p ->
            when {
                p.startsWith("/api/shared-links") -> """{"type":"ALBUM","album":{"id":"old","assets":[]}}"""
                !p.contains("size=MONTH") -> 400
                p.startsWith("/api/timeline/buckets") -> """[{"timeBucket":"2023-05-01T00:00:00.000Z","count":3}]"""
                else -> assetsJson(3)
            }
        }
        assertTrue(ImmichAlbum(link, fake.get, Random(4)).next()!!.contains("/assets/a"))
    }

    @Test fun slugLinks() = runBlocking {
        val fake = Fake { """{"type":"INDIVIDUAL","assets":${assetsJson(1)}}""" }
        val u = ImmichAlbum("https://photos.example/s/our-summer", fake.get).next()!!
        assertTrue(fake.asked[0], fake.asked[0].endsWith("slug=our-summer"))
        assertTrue(u.endsWith("&slug=our-summer"))
    }

    @Test fun errorsSayWhatHappenedWithoutTheKey() = runBlocking {
        for ((answer, words) in listOf<Pair<Any, String>>(
            404 to "isn't there any more", 401 to "didn't accept", 500 to "error 500",
            java.net.SocketTimeoutException("timed out reading https://photos.example/?key=$key") to "Couldn't reach Immich",
            "{\"type\":\"ALBUM\",\"album\":{\"id\":" to "doesn't understand",
        )) {
            try {
                ImmichAlbum(link, Fake { answer }.get).next()
                fail("no error for $answer")
            } catch (e: ImmichError) {
                assertTrue("$answer: ${e.message}", e.message!!.contains(words))
                assertFalse(e.message!!.contains(key))
                assertFalse(e.message!!.contains("photos.example"))
            }
        }
        for (bad in listOf("not a link", "ftp://photos.example/share/x", "https://photos.example/albums/x")) {
            try { ImmichAlbum(bad, Fake { "" }.get); fail(bad) } catch (e: ImmichError) { }
        }
    }

    @Test fun scannerReadsEscapesAndSkipsAnything() {
        val j = JsonScan(StringReader("""{"a":"x\"\\\u00e9\n","b":[1,-2.5e3,true,null,{"c":{}}],"d":"end"}"""))
        j.beginObject()
        assertEquals("a", j.nextName()); assertEquals("x\"\\é\n", j.nextScalar())
        assertEquals("b", j.nextName()); j.skipValue()
        assertEquals("d", j.nextName()); assertEquals("end", j.nextScalar())
        j.endObject()
    }
}
