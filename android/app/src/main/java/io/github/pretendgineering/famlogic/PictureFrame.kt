package io.github.pretendgineering.famlogic

import android.content.Context
import android.content.Intent
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.PickVisualMediaRequest
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.animation.Crossfade
import androidx.compose.animation.core.tween
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.PhotoLibrary
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import java.net.HttpURLConnection
import java.net.URL

/*
 * The picture frame tile: a gentle slideshow on the home screen. Each device picks its
 * own photos (a teenager's frame isn't a parent's): one or more photos from this
 * phone, an Immich shared-album link (no key, works for whoever owns the album), or
 * the family album on the server (the TV's screen saver photos).
 */

/**
 * What the frame is showing, kept while its tile is off screen (scrolled away, another section,
 * arranging, turning the phone), so coming back shows the same photo for the rest of its turn
 * instead of starting over with a new one. Shared by every frame tile in the app.
 */
private object FrameMemory {
    var source = ""
    var feed: FrameFeed? = null
    var item: FrameItem? = null
    var bitmap: Bitmap? = null
    var shownAt = 0L

    /** Start again for [src] (a new choice, or Try again). */
    fun reset(src: String) {
        source = src; feed = null; item = null; bitmap = null; shownAt = 0L
    }
}

/** Where each photo comes from: a phone photo, a web address, or a server path. */
private sealed class FrameItem {
    data class Local(val uri: Uri) : FrameItem()
    data class Web(val url: String) : FrameItem()
    data class Server(val path: String) : FrameItem()
}

/** The photos to show, one at a time: [next] is null when there are none. */
private interface FrameFeed {
    suspend fun next(): FrameItem?
}

/** Photos known up front (this phone's, the family album's), in a shuffled round. */
private class ListFeed(private val items: List<FrameItem>) : FrameFeed {
    private var order = items.shuffled()
    private var at = 0
    override suspend fun next(): FrameItem? {
        if (items.isEmpty()) return null
        if (at >= order.size) { order = items.shuffled(); at = 0 }
        return order[at++]
    }
}

/** An Immich shared link, read a month at a time (see ImmichAlbum.kt). */
private class ImmichFeed(link: String) : FrameFeed {
    private val album = ImmichAlbum(link, get = { path, read -> immichGet(path, read) })
    private val host = runCatching { java.net.URI(link.trim()).let { it.scheme + "://" + it.rawAuthority } }.getOrDefault("")
    override suspend fun next(): FrameItem? = album.next()?.let { FrameItem.Web(it) }
    private suspend fun immichGet(path: String, read: (java.io.Reader) -> Any?): Any? = withContext(Dispatchers.IO) {
        val conn = URL(host + path).openConnection() as HttpURLConnection
        try {
            conn.connectTimeout = 15_000; conn.readTimeout = 30_000
            conn.setRequestProperty("Accept", "application/json")
            val code = conn.responseCode
            if (code !in 200..299) throw ImmichHttpError(code)
            conn.inputStream.bufferedReader().use { read(it) }
        } finally {
            conn.disconnect()
        }
    }
}

/** Where this device's frame gets its photos. Throws [ImmichError] with words fit to show. */
private suspend fun frameFeed(prefs: Prefs): FrameFeed {
    val src = prefs.frameSource
    return when {
        src.startsWith("photos:") -> ListFeed(src.removePrefix("photos:").split("|").filter { it.isNotBlank() }.map { FrameItem.Local(Uri.parse(it)) })
        src.startsWith("immich:") -> ImmichFeed(src.removePrefix("immich:"))
        src == "family" -> {
            val board = try {
                Api(prefs.serverUrl, prefs.token).call("GET", "/api/display/board")
            } catch (e: java.io.IOException) {
                throw ImmichError("Couldn't reach your FamLogic server for the family album.")
            }
            val photos = board.optJSONArray("photos")
            ListFeed((0 until (photos?.length() ?: 0)).map { FrameItem.Server("/api/display/photos/" + photos!!.getJSONObject(it).optString("id")) })
        }
        else -> ListFeed(emptyList())
    }
}

private suspend fun loadFrame(context: Context, prefs: Prefs, item: FrameItem, maxPx: Int): Bitmap? = withContext(Dispatchers.IO) {
    runCatching {
        val bytes = when (item) {
            is FrameItem.Local -> context.contentResolver.openInputStream(item.uri)?.use { it.readBytes() }
            is FrameItem.Web -> (URL(item.url).openConnection() as HttpURLConnection).run { connectTimeout = 15_000; readTimeout = 30_000; inputStream.use { it.readBytes() } }
            is FrameItem.Server -> Api(prefs.serverUrl, prefs.token).bytes(item.path)
        } ?: return@runCatching null
        // Decoded small enough for a tile.
        val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
        var sample = 1
        while (maxOf(bounds.outWidth, bounds.outHeight) / (sample * 2) >= maxPx) sample *= 2
        BitmapFactory.decodeByteArray(bytes, 0, bytes.size, BitmapFactory.Options().apply { inSampleSize = sample })
    }.getOrNull()
}

/** What the frame is doing when it isn't showing a photo. */
private sealed class FrameState {
    data object Loading : FrameState()
    data object Empty : FrameState()
    data class Failed(val why: String) : FrameState()
}

@Composable
fun PictureFrameTile(prefs: Prefs, height: Dp) {
    val context = LocalContext.current
    var source by remember { mutableStateOf(prefs.frameSource) }
    var current by remember { mutableStateOf<FrameItem?>(null) }
    var shown by remember { mutableStateOf<Bitmap?>(null) }
    var state by remember { mutableStateOf<FrameState>(FrameState.Loading) }
    var tries by remember { mutableIntStateOf(0) }
    var seconds by remember { mutableIntStateOf(prefs.frameSeconds) }
    var choosing by remember { mutableStateOf(false) }
    var viewing by remember { mutableStateOf(false) }
    val retry = { FrameMemory.reset(source); tries++ }
    // One photo at a time, the next when its turn is over (Picture frame → Change photo every),
    // cross-fading. Redrawing the tile doesn't change the photo: see FrameMemory. A photo that won't
    // load is skipped; if several in a row won't, the frame says so (with Try again) rather than waiting.
    LaunchedEffect(source, tries, seconds) {
        if (FrameMemory.source != source) FrameMemory.reset(source)
        shown = FrameMemory.bitmap; current = FrameMemory.item
        if (shown == null) state = FrameState.Loading
        if (source.isEmpty()) return@LaunchedEffect
        val turn = seconds * 1000L
        val feed = FrameMemory.feed ?: try {
            frameFeed(prefs).also { FrameMemory.feed = it }
        } catch (e: ImmichError) { state = FrameState.Failed(e.message.orEmpty()); return@LaunchedEffect }
        // A photo already up stays for the rest of its turn.
        if (shown != null) delay(FrameTiming.remainingMs(FrameMemory.shownAt, System.currentTimeMillis(), seconds))
        var misses = 0
        while (true) {
            val item = try { feed.next() } catch (e: ImmichError) {
                if (shown == null) state = FrameState.Failed(e.message.orEmpty())
                // Showing photos already: keep the last one up and try again later.
                delay(turn)
                if (shown == null) return@LaunchedEffect else continue
            }
            if (item == null) { if (shown == null) state = FrameState.Empty; return@LaunchedEffect }
            if (item == FrameMemory.item && shown != null) { FrameMemory.shownAt = System.currentTimeMillis(); delay(turn); continue } // one photo: keep it
            val bmp = loadFrame(context, prefs, item, 1200)
            if (bmp == null) {
                if (++misses >= 5 && shown == null) { state = FrameState.Failed("Couldn't load the photos. Check the phone is online, or choose them again."); return@LaunchedEffect }
                if (misses >= 5) { misses = 0; delay(turn) }
                continue
            }
            misses = 0
            FrameMemory.item = item; FrameMemory.bitmap = bmp; FrameMemory.shownAt = System.currentTimeMillis()
            shown = bmp
            current = item
            delay(turn)
        }
    }
    Box(
        Modifier.fillMaxWidth().height(height).clip(RoundedCornerShape(22.dp)).background(MaterialTheme.colorScheme.surfaceVariant)
            .clickable(onClickLabel = if (shown != null) "See the photo full size" else "Choose photos") {
                when {
                    shown != null -> viewing = true
                    state is FrameState.Failed && source.isNotEmpty() -> retry()
                    state is FrameState.Loading && source.isNotEmpty() -> {}
                    else -> choosing = true
                }
            },
        contentAlignment = Alignment.Center,
    ) {
        val b = shown
        if (b != null) Crossfade(b, animationSpec = tween(1200), label = "frame") { bmp ->
            Image(bmp.asImageBitmap(), contentDescription = "Photo", contentScale = ContentScale.Crop, modifier = Modifier.fillMaxSize())
        } else Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.padding(horizontal = 14.dp)) {
            Icon(Icons.Filled.PhotoLibrary, contentDescription = null, tint = Accent2, modifier = Modifier.size(32.dp))
            val s = state
            Text(
                when {
                    source.isEmpty() -> "Tap to choose photos"
                    s is FrameState.Failed -> s.why
                    s is FrameState.Empty -> "No photos to show here yet."
                    else -> "Loading…"
                },
                style = MaterialTheme.typography.bodyMedium, color = MaterialTheme.colorScheme.onSurfaceVariant,
                textAlign = androidx.compose.ui.text.style.TextAlign.Center,
            )
            if (source.isNotEmpty() && (s is FrameState.Failed || s is FrameState.Empty)) {
                Text(if (s is FrameState.Failed) "Tap to try again" else "Tap to choose photos", style = MaterialTheme.typography.labelMedium, color = Accent2)
            }
        }
        // A small button to change the photos (also while it's loading or stuck).
        if (b != null || source.isNotEmpty()) Box(Modifier.align(Alignment.TopEnd).padding(6.dp).size(30.dp).clip(RoundedCornerShape(15.dp))
            .background(MaterialTheme.colorScheme.surface.copy(alpha = .7f)).clickable { choosing = true }, contentAlignment = Alignment.Center) {
            Icon(Icons.Filled.PhotoLibrary, contentDescription = "Choose photos", modifier = Modifier.size(18.dp))
        }
    }
    if (choosing) FrameChooser(prefs, seconds, onSeconds = { prefs.frameSeconds = it; seconds = prefs.frameSeconds }, onDone = {
        choosing = false
        val now = prefs.frameSource
        if (now != source) source = now else if (state is FrameState.Failed || state is FrameState.Empty) retry()
    })
    val c = current
    if (viewing && c != null) FrameViewer(prefs, c, shown) { viewing = false }
}

/** The photo the frame is showing, full size over everything; a tap anywhere closes it. */
@Composable
private fun FrameViewer(prefs: Prefs, item: FrameItem, preview: Bitmap?, onDone: () -> Unit) {
    val context = LocalContext.current
    var full by remember(item) { mutableStateOf(preview) }
    // The tile's copy shows at once; a sharper one replaces it when it's loaded.
    LaunchedEffect(item) { loadFrame(context, prefs, item, 2560)?.let { full = it } }
    androidx.compose.ui.window.Dialog(onDismissRequest = onDone, properties = androidx.compose.ui.window.DialogProperties(usePlatformDefaultWidth = false)) {
        Box(Modifier.fillMaxSize().background(androidx.compose.ui.graphics.Color.Black).clickable(onClickLabel = "Close", onClick = onDone), contentAlignment = Alignment.Center) {
            full?.let { Image(it.asImageBitmap(), contentDescription = "Photo", contentScale = ContentScale.Fit, modifier = Modifier.fillMaxSize()) }
                ?: Text("Loading…", color = androidx.compose.ui.graphics.Color.White)
        }
    }
}

@Composable
private fun FrameChooser(prefs: Prefs, seconds: Int, onSeconds: (Int) -> Unit, onDone: () -> Unit) {
    val context = LocalContext.current
    var immich by remember { mutableStateOf(prefs.frameSource.removePrefix("immich:").takeIf { prefs.frameSource.startsWith("immich:") }.orEmpty()) }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.PickMultipleVisualMedia(60)) { uris ->
        if (uris.isNotEmpty()) {
            // Keep access to the photos after the phone restarts, where it allows.
            uris.forEach { runCatching { context.contentResolver.takePersistableUriPermission(it, Intent.FLAG_GRANT_READ_URI_PERMISSION) } }
            prefs.frameSource = "photos:" + uris.joinToString("|")
            onDone()
        }
    }
    AlertDialog(
        onDismissRequest = onDone,
        title = { Text("Picture frame") },
        text = {
            Column(Modifier.verticalScroll(androidx.compose.foundation.rememberScrollState()), verticalArrangement = Arrangement.spacedBy(10.dp)) {
                Text("Just for this device.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                OutlinedButton(onClick = { pick.launch(PickVisualMediaRequest(ActivityResultContracts.PickVisualMedia.ImageOnly)) }, modifier = Modifier.fillMaxWidth()) {
                    Text("Photos from this phone (one or many)")
                }
                OutlinedButton(onClick = { prefs.frameSource = "family"; onDone() }, modifier = Modifier.fillMaxWidth()) { Text("The family album (the TV's photos)") }
                OutlinedTextField(immich, { immich = it.trim() }, label = { Text("Immich shared-album link") }, placeholder = { Text("https://photos…/share/…") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                Text("In Immich, open an album, Share, and copy the link.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                FrameIntervalChoice(seconds, onSeconds)
            }
        },
        confirmButton = { TextButton(enabled = immich.startsWith("http"), onClick = { prefs.frameSource = "immich:$immich"; onDone() }) { Text("Use the link") } },
        dismissButton = { TextButton(onClick = onDone) { Text("Cancel") } },
    )
}

/** Change photo every: the usual choices, or any number of minutes. Saved on this device and used at once. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun FrameIntervalChoice(seconds: Int, onSeconds: (Int) -> Unit) {
    var other by remember { mutableStateOf(if (seconds in FrameTiming.presets) "" else (seconds / 60.0).let { if (it % 1.0 == 0.0) it.toInt().toString() else it.toString() }) }
    Text("Change photo every", style = MaterialTheme.typography.titleSmall)
    androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
        FrameTiming.presets.forEach { p ->
            androidx.compose.material3.FilterChip(selected = seconds == p, onClick = { other = ""; onSeconds(p) }, label = { Text(FrameTiming.label(p)) })
        }
    }
    val parsed = FrameTiming.parseMinutes(other)
    OutlinedTextField(
        other,
        { other = it; FrameTiming.parseMinutes(it)?.let(onSeconds) },
        label = { Text("Or every … minutes") },
        singleLine = true,
        isError = other.isNotBlank() && parsed == null,
        supportingText = { Text(if (other.isNotBlank() && parsed == null) "A number of minutes, up to a day" else "Now: every " + FrameTiming.label(seconds)) },
        keyboardOptions = androidx.compose.foundation.text.KeyboardOptions(keyboardType = androidx.compose.ui.text.input.KeyboardType.Decimal),
        modifier = Modifier.fillMaxWidth(),
    )
}
