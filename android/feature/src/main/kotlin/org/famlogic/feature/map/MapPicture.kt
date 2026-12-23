package org.famlogic.feature.map

import android.graphics.BitmapFactory
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxWithConstraints
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.aspectRatio
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.offset
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import kotlin.math.roundToInt
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.async
import kotlinx.coroutines.awaitAll
import kotlinx.coroutines.coroutineScope
import kotlinx.coroutines.withContext
import okhttp3.OkHttpClient
import okhttp3.Request
import org.famlogic.core.map.MapPoint
import org.famlogic.core.map.MapTiles
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Reads one map picture from its address. Null when it cannot be had; the map is then simply blank there. */
fun interface TileLoader { suspend fun load(url: String): ImageBitmap? }

/** The tile server is a third party, not the FamLogic server: nothing of this sign-in is sent to it. */
object HttpTileLoader : TileLoader {
    private val client = OkHttpClient()
    override suspend fun load(url: String): ImageBitmap? = withContext(Dispatchers.IO) {
        runCatching {
            client.newCall(Request.Builder().url(url).header("User-Agent", "FamLogic").build()).execute().use { r ->
                if (!r.isSuccessful) null else r.body?.bytes()?.let { BitmapFactory.decodeByteArray(it, 0, it.size)?.asImageBitmap() }
            }
        }.getOrNull()
    }
}

val LocalTileLoader = compositionLocalOf<TileLoader> { HttpTileLoader }

/**
 * A map picture, shown only when the server admin has switched map pictures on. The pictures come straight from the tile address,
 * so the tile server learns this device's address and roughly the area shown. The list under it says the same in words.
 */
@Composable
fun MapPicture(points: List<MapPoint>, template: String, attribution: String) {
    val plan = remember(points) { MapTiles.plan(points) } ?: return
    val loader = LocalTileLoader.current
    var images by remember(plan, template) { mutableStateOf<Map<MapTiles.Tile, ImageBitmap>>(emptyMap()) }
    LaunchedEffect(plan, template) {
        images = emptyMap()
        coroutineScope { plan.tiles.map { t -> async { loader.load(MapTiles.url(template, plan.zoom, t.x, t.y))?.let { t to it } } }.awaitAll() }
            .filterNotNull().toMap().let { images = it }
    }
    val c = Fam.colors
    Column(Modifier.semantics { contentDescription = "Map picture" }) {
        BoxWithConstraints(Modifier.fillMaxWidth().widthIn(max = 512.dp).aspectRatio(1f).clip(RoundedCornerShape(Fam.radius("field"))).border(1.dp, c.line, RoundedCornerShape(Fam.radius("field")))) {
            val scale = constraints.maxWidth.toFloat() / plan.size
            Canvas(Modifier.fillMaxWidth().aspectRatio(1f)) {
                for ((t, img) in images) drawIntoCanvas {
                    drawImage(img, dstOffset = IntOffset((t.left * scale).roundToInt(), (t.top * scale).roundToInt()), dstSize = IntSize((MapTiles.TILE * scale).roundToInt() + 1, (MapTiles.TILE * scale).roundToInt() + 1))
                }
            }
            for (pin in plan.pins) {
                Box(Modifier.offset { IntOffset((pin.left * scale).roundToInt() - 7.dp.roundToPx(), (pin.top * scale).roundToInt() - 14.dp.roundToPx()) }) {
                    Column {
                        FamText(pin.label, style = FamTextStyle.Hint, maxLines = 1, modifier = Modifier.background(c.surface, RoundedCornerShape(4.dp)).border(1.dp, c.line, RoundedCornerShape(4.dp)).padding(horizontal = 4.dp))
                        Box(Modifier.size(14.dp).background(c.accent, CircleShape).border(2.dp, c.surface, CircleShape))
                    }
                }
            }
        }
        FamText(attribution, style = FamTextStyle.Hint, color = c.muted)
    }
}
