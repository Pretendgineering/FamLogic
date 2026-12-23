package org.famlogic.feature.home

import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.compositionLocalOf
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.text.font.FontWeight
import androidx.lifecycle.Lifecycle
import androidx.lifecycle.LifecycleEventObserver
import androidx.lifecycle.compose.LocalLifecycleOwner
import org.famlogic.core.cameras.CameraTileModel
import org.famlogic.core.cameras.CameraWords
import org.famlogic.core.home.TileCatalog
import org.famlogic.core.home.TileItem
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** The Camera tile's model; unset where a screen has none to give. */
val LocalCameraTile = compositionLocalOf<CameraTileModel?> { null }

/** Cameras this person may view, as (id, name), for the tile's settings. */
val LocalCameraPicks = compositionLocalOf<List<Pair<String, String>>> { emptyList() }

/**
 * One camera on Home, asked for on demand. Nothing loads until the person taps: the picture is read when asked, shown with the time it was
 * taken and the words "not live video", and dropped when the tile goes away. If this person may no longer see the camera the tile says so and
 * shows nothing. Refreshing on its own happens only when the tile's settings chose it, never faster than every 30 seconds, and only while
 * the app is in view.
 */
@Composable
internal fun CameraTileView(item: TileItem, model: CameraTileModel?) {
    val info = TileCatalog.find(item.tile)
    val cameraId = (item.settings["camera"] as? String).orEmpty()
    if (model == null || cameraId.isEmpty()) { EmptyTile(info?.empty ?: ""); return }
    val s by model.state.collectAsState()
    val c = Fam.colors
    val every = (item.settings["refresh"] as? String)?.toIntOrNull() ?: 0

    // Only while the app is in view, and only when the settings chose an interval.
    var inView by remember { mutableStateOf(true) }
    val owner = LocalLifecycleOwner.current
    DisposableEffect(owner) {
        val obs = LifecycleEventObserver { _, e -> if (e == Lifecycle.Event.ON_START) inView = true else if (e == Lifecycle.Event.ON_STOP) inView = false }
        owner.lifecycle.addObserver(obs)
        onDispose { owner.lifecycle.removeObserver(obs) }
    }
    LaunchedEffect(item.id, cameraId, every, inView, s.loaded) {
        if (s.loaded && inView) model.startRefresh(item.id, cameraId, every) else model.stopRefresh(item.id)
    }
    DisposableEffect(item.id, cameraId) { onDispose { model.stopRefresh(item.id); model.drop(cameraId) } }

    if (!s.loaded) { EmptyTile("Loading"); return }
    if (!model.mayView(cameraId)) { EmptyTile("You cannot see this camera"); return }
    val pic = s.pictures[cameraId]
    val busy = cameraId in s.busy
    Column(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        FamText(model.nameOf(cameraId), style = FamTextStyle.Hint, color = c.muted, weight = FontWeight.Bold, maxLines = 1)
        if (pic != null) {
            val image = remember(pic) { BitmapFactory.decodeByteArray(pic.bytes, 0, pic.bytes.size)?.asImageBitmap() }
            if (image != null) Image(image, "Picture from ${model.nameOf(cameraId)}", modifier = Modifier.fillMaxWidth().weight(1f), contentScale = ContentScale.Fit)
            FamText(CameraWords.taken(pic.takenAt), style = FamTextStyle.Hint, color = c.muted)
        }
        s.notes[cameraId]?.let { FamText(it, style = FamTextStyle.Hint) }
        FamButton(if (pic != null) "Refresh picture" else "Show picture", { model.show(cameraId) }, kind = ButtonKind.Secondary, busy = busy, enabled = !busy)
    }
}
