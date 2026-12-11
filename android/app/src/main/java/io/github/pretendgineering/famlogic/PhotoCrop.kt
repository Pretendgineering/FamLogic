package io.github.pretendgineering.famlogic

import android.graphics.Bitmap
import android.net.Uri
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectTransformGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.RotateLeft
import androidx.compose.material.icons.automirrored.filled.RotateRight
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.CircularProgressIndicator
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Slider
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableFloatStateOf
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.rotate
import androidx.compose.ui.graphics.drawscope.translate
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.CustomAccessibilityAction
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.customActions
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.IntOffset
import androidx.compose.ui.unit.IntSize
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.launch
import kotlinx.coroutines.withContext
import java.io.ByteArrayOutputStream

/** Where the picture sits in the circle: a quarter-turn count, a zoom and the picture centre's offset. */
internal data class CropState(val turn: Int = 0, val zoom: Float = 1f, val dx: Float = 0f, val dy: Float = 0f) {
    /** Kept so the picture always covers the circle (of diameter [side]) for a [w]×[h] picture. */
    fun clamped(w: Int, h: Int, side: Float): CropState {
        val (tw, th) = if (turn % 2 == 0) w to h else h to w
        val scale = side / minOf(tw, th) * zoom
        val mx = maxOf(0f, (tw * scale - side) / 2)
        val my = maxOf(0f, (th * scale - side) / 2)
        return copy(dx = dx.coerceIn(-mx, mx), dy = dy.coerceIn(-my, my))
    }

    /** Turned a quarter (+1 right, -1 left) about the circle's middle, keeping the same part in view. */
    fun turned(by: Int): CropState = copy(turn = ((turn + by) % 4 + 4) % 4, dx = if (by > 0) -dy else dy, dy = if (by > 0) dx else -dx)
}

/** Draws [bitmap] as [state] says into a square canvas of [side] pixels (the preview uses the same maths). */
internal fun renderCrop(bitmap: Bitmap, state: CropState, side: Int): Bitmap {
    val out = Bitmap.createBitmap(side, side, Bitmap.Config.ARGB_8888)
    val c = android.graphics.Canvas(out)
    c.drawColor(android.graphics.Color.WHITE)
    val (tw, th) = if (state.turn % 2 == 0) bitmap.width to bitmap.height else bitmap.height to bitmap.width
    val scale = side.toFloat() / minOf(tw, th) * state.zoom
    val m = android.graphics.Matrix().apply {
        postTranslate(-bitmap.width / 2f, -bitmap.height / 2f)
        postRotate(state.turn * 90f)
        postScale(scale, scale)
        postTranslate(side / 2f + state.dx, side / 2f + state.dy)
    }
    c.drawBitmap(bitmap, m, android.graphics.Paint(android.graphics.Paint.FILTER_BITMAP_FLAG))
    return out
}

/**
 * Crop a picked picture for a round icon: drag and pinch to move and zoom, turn a quarter at a
 * time, previewed in the icon's own circle. [onDone] gets a square JPEG; Cancel saves nothing.
 */
@Composable
fun PhotoCropDialog(uri: Uri, onDone: (ByteArray) -> Unit, onCancel: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var bitmap by remember(uri) { mutableStateOf<Bitmap?>(null) }
    var failed by remember(uri) { mutableStateOf(false) }
    LaunchedEffect(uri) {
        runCatching { Faces.decodeUpright(context, uri, 1600) }.onSuccess { bitmap = it }.onFailure { failed = true }
    }
    var state by remember(uri) { mutableStateOf(CropState()) }
    var sidePx by remember { mutableIntStateOf(1) }
    var saving by remember { mutableStateOf(false) }
    val zoomState = remember(uri) { mutableFloatStateOf(1f) }
    fun update(next: CropState) {
        val b = bitmap ?: return
        state = next.clamped(b.width, b.height, sidePx.toFloat())
        zoomState.floatValue = state.zoom
    }
    AlertDialog(
        onDismissRequest = onCancel,
        title = { Text("Crop the picture") },
        text = {
            Column(horizontalAlignment = Alignment.CenterHorizontally, modifier = Modifier.fillMaxWidth()) {
                val b = bitmap
                Box(
                    Modifier.size(240.dp).clip(CircleShape)
                        .border(3.dp, MaterialTheme.colorScheme.surface, CircleShape)
                        .border(5.dp, MaterialTheme.colorScheme.outline, CircleShape),
                    contentAlignment = Alignment.Center,
                ) {
                    when {
                        failed -> Text("That picture can't be opened.", Modifier.padding(16.dp))
                        b == null -> CircularProgressIndicator()
                        else -> {
                            val img = remember(b) { b.asImageBitmap() }
                            val step = 24f
                            Canvas(
                                Modifier.size(240.dp)
                                    .pointerInput(b) {
                                        detectTransformGestures { _, pan, zoom, _ ->
                                            update(state.copy(zoom = (state.zoom * zoom).coerceIn(1f, 4f), dx = state.dx + pan.x, dy = state.dy + pan.y))
                                        }
                                    }
                                    .semantics {
                                        contentDescription = "Picture preview. Drag to move it, pinch to zoom."
                                        customActions = listOf(
                                            CustomAccessibilityAction("Move left") { update(state.copy(dx = state.dx - step)); true },
                                            CustomAccessibilityAction("Move right") { update(state.copy(dx = state.dx + step)); true },
                                            CustomAccessibilityAction("Move up") { update(state.copy(dy = state.dy - step)); true },
                                            CustomAccessibilityAction("Move down") { update(state.copy(dy = state.dy + step)); true },
                                        )
                                    },
                            ) {
                                if (sidePx != size.width.toInt()) {
                                    sidePx = size.width.toInt()
                                    state = state.clamped(b.width, b.height, size.width)
                                }
                                val (tw, th) = if (state.turn % 2 == 0) b.width to b.height else b.height to b.width
                                val scale = size.width / minOf(tw, th) * state.zoom
                                val w = b.width * scale
                                val h = b.height * scale
                                translate(size.width / 2 + state.dx, size.height / 2 + state.dy) {
                                    rotate(state.turn * 90f, pivot = Offset.Zero) {
                                        drawImage(img, srcOffset = IntOffset.Zero, srcSize = IntSize(b.width, b.height),
                                            dstOffset = IntOffset((-w / 2).toInt(), (-h / 2).toInt()), dstSize = IntSize(w.toInt(), h.toInt()))
                                    }
                                }
                            }
                        }
                    }
                }
                Row(Modifier.fillMaxWidth().padding(top = 12.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(4.dp)) {
                    IconButton(onClick = { update(state.turned(-1)) }, enabled = b != null) { Icon(Icons.AutoMirrored.Filled.RotateLeft, contentDescription = "Turn left") }
                    Slider(
                        value = zoomState.floatValue,
                        onValueChange = { update(state.copy(zoom = it)) },
                        valueRange = 1f..4f,
                        enabled = b != null,
                        modifier = Modifier.weight(1f).semantics { contentDescription = "Zoom" },
                    )
                    IconButton(onClick = { update(state.turned(1)) }, enabled = b != null) { Icon(Icons.AutoMirrored.Filled.RotateRight, contentDescription = "Turn right") }
                }
            }
        },
        confirmButton = {
            TextButton(enabled = bitmap != null && !saving, onClick = {
                val b = bitmap ?: return@TextButton
                saving = true
                scope.launch {
                    // The preview's offsets are in preview pixels: scale them to the 640-pixel picture.
                    val k = 640f / sidePx
                    val bytes = withContext(Dispatchers.Default) {
                        val out = renderCrop(b, state.copy(dx = state.dx * k, dy = state.dy * k), 640)
                        ByteArrayOutputStream().also { out.compress(Bitmap.CompressFormat.JPEG, 90, it) }.toByteArray()
                    }
                    onDone(bytes)
                }
            }) { Text("Use this") }
        },
        dismissButton = { TextButton(onClick = onCancel) { Text("Cancel") } },
    )
}
