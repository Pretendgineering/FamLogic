package org.famlogic.feature.home

import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.delay
import kotlinx.coroutines.withContext
import org.famlogic.core.home.TileItem
import org.famlogic.core.photos.PicturesModel

/** The pictures for the Picture frame tile; unset where a screen has none to give. */
val LocalPictures = compositionLocalOf<PicturesModel?> { null }

/** A picture decoded no larger than about [max] pixels on its longest side, so a big photo does not fill memory. */
internal fun decode(bytes: ByteArray, max: Int = 1600): ImageBitmap? {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
    var sample = 1
    while (maxOf(bounds.outWidth, bounds.outHeight) / (sample * 2) >= max) sample *= 2
    val opts = BitmapFactory.Options().apply { inSampleSize = sample }
    return BitmapFactory.decodeByteArray(bytes, 0, bytes.size, opts)?.asImageBitmap()
}

/**
 * One picture at a time from the albums this person may see, each shown for the chosen number of seconds, filling
 * the tile or showing the whole picture. A still change, with no motion between pictures.
 */
@Composable
fun PictureFrameTile(item: TileItem, empty: String) {
    val model = LocalPictures.current
    if (model == null) { EmptyTile(empty); return }
    val state by model.state.collectAsState()
    val seconds = ((item.settings["seconds"] as? String)?.toIntOrNull() ?: 15).coerceIn(5, 300)
    val fit = if (item.settings["fit"] == "contain") ContentScale.Fit else ContentScale.Crop
    val list = remember(state.refs, item.settings["order"]) { model.ordered(item.settings["order"] as? String ?: "sequential") }
    if (list.isEmpty()) { EmptyTile(if (state.loaded) empty else "Loading"); return }
    var at by remember { mutableIntStateOf(0) }
    LaunchedEffect(list, seconds) {
        while (list.size > 1) { delay(seconds * 1000L); at = (at + 1) % list.size }
    }
    val ref = list[at % list.size]
    val image by produceState<ImageBitmap?>(null, ref) {
        value = model.bytes(ref)?.let { b -> withContext(Dispatchers.Default) { decode(b) } }
    }
    val shown = image
    if (shown == null) EmptyTile("Loading")
    else Image(shown, "Picture ${at % list.size + 1} of ${list.size}", Modifier.fillMaxSize().semantics { contentDescription = "Picture ${at % list.size + 1} of ${list.size}" }, contentScale = fit)
}
