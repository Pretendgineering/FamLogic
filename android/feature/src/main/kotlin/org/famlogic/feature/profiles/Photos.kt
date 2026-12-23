package org.famlogic.feature.profiles

import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.graphics.Matrix
import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.Canvas
import androidx.compose.foundation.Image
import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.gestures.detectDragGestures
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.geometry.Offset
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.graphics.drawscope.drawIntoCanvas
import androidx.compose.ui.graphics.drawscope.clipPath
import androidx.compose.ui.graphics.nativeCanvas
import androidx.compose.ui.graphics.Path
import androidx.compose.ui.input.pointer.pointerInput
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import java.io.ByteArrayOutputStream
import org.famlogic.core.api.models.Profile
import org.famlogic.core.profiles.PhotoCrop
import org.famlogic.core.profiles.ProfileKinds
import org.famlogic.core.profiles.ProfilesModel
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * A person's or pet's picture: their photo in a circle, or the emoji or first letter when there is none.
 * Photos and emoji share one frame, as on the web.
 */
@Composable
fun ProfileAvatar(p: Profile, photos: Map<String, ByteArray>, size: Int = 40) =
    Avatar(p.photo, p.color, p.emoji.ifEmpty { ProfileKinds.shownName(p).take(1).uppercase() }, photos, size)

/**
 * One frame for a picture: the photo with a ring in the person's own colour (the line colour when there is none),
 * or the emoji or first letter on a soft tile.
 */
@Composable
fun Avatar(photo: String, color: String, fallback: String, photos: Map<String, ByteArray>, size: Int = 40) {
    val bytes = photos[photo]
    val bitmap = remember(photo, bytes) { bytes?.let { runCatching { BitmapFactory.decodeByteArray(it, 0, it.size) }.getOrNull() } }
    val base = Modifier.size(size.dp).clip(CircleShape).semantics { contentDescription = "" }
    if (bitmap != null) {
        val ring = runCatching { Color(android.graphics.Color.parseColor(color)) }.getOrDefault(Fam.colors.line)
        Image(bitmap.asImageBitmap(), contentDescription = null, contentScale = ContentScale.Crop, modifier = base.border(3.dp, ring, CircleShape))
    } else {
        Box(base.background(Fam.colors.accentSoft), contentAlignment = Alignment.Center) {
            FamText(fallback, style = FamTextStyle.Title)
        }
    }
}

/** Decode a chosen picture, no larger than needed to crop a 512 pixel square from it. */
fun decodeForCrop(bytes: ByteArray, max: Int = 2048): Bitmap? {
    val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
    BitmapFactory.decodeByteArray(bytes, 0, bytes.size, bounds)
    if (bounds.outWidth <= 0 || bounds.outHeight <= 0) return null
    var sample = 1
    while (bounds.outWidth / (sample * 2) >= max || bounds.outHeight / (sample * 2) >= max) sample *= 2
    return runCatching { BitmapFactory.decodeByteArray(bytes, 0, bytes.size, BitmapFactory.Options().apply { inSampleSize = sample }) }.getOrNull()
}

private const val VIEW = 288f

/** The kept picture: what the circle shows, as a [PhotoCrop.OUT] pixel square JPEG. */
fun cropToJpeg(bitmap: Bitmap, crop: PhotoCrop): ByteArray {
    val out = Bitmap.createBitmap(PhotoCrop.OUT, PhotoCrop.OUT, Bitmap.Config.ARGB_8888)
    val canvas = android.graphics.Canvas(out)
    canvas.drawColor(android.graphics.Color.WHITE)
    val f = PhotoCrop.OUT / VIEW
    val k = crop.scale(VIEW) * f
    val m = Matrix()
    m.postTranslate(-bitmap.width / 2f, -bitmap.height / 2f)
    m.postScale(k, k)
    m.postRotate(crop.turn * 90f)
    m.postTranslate(PhotoCrop.OUT / 2f + crop.panX * f, PhotoCrop.OUT / 2f + crop.panY * f)
    canvas.drawBitmap(bitmap, m, android.graphics.Paint(android.graphics.Paint.FILTER_BITMAP_FLAG))
    val bos = ByteArrayOutputStream()
    out.compress(Bitmap.CompressFormat.JPEG, 88, bos)
    return bos.toByteArray()
}

/** Crop a chosen picture to a square: drag to move it, zoom with plus and minus, turn it; what shows in the circle is kept. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PhotoCropper(bitmap: Bitmap, onUse: (ByteArray) -> Unit, onCancel: () -> Unit, busy: Boolean = false) {
    var crop by remember(bitmap) { mutableStateOf(PhotoCrop(bitmap.width, bitmap.height)) }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Drag the picture to move it. What shows in the circle is kept.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        Canvas(
            Modifier.size(VIEW.dp).semantics { contentDescription = "Photo crop" }.pointerInput(bitmap) {
                detectDragGestures { change, drag ->
                    change.consume()
                    crop = crop.moved(drag.x * VIEW / size.width, drag.y * VIEW / size.height, VIEW)
                }
            },
        ) {
            val u = size.width / VIEW
            val k = crop.scale(VIEW) * u
            drawIntoCanvas { c ->
                val m = Matrix()
                m.postTranslate(-bitmap.width / 2f, -bitmap.height / 2f)
                m.postScale(k, k)
                m.postRotate(crop.turn * 90f)
                m.postTranslate(size.width / 2f + crop.panX * u, size.height / 2f + crop.panY * u)
                c.nativeCanvas.drawColor(android.graphics.Color.WHITE)
                c.nativeCanvas.drawBitmap(bitmap, m, android.graphics.Paint(android.graphics.Paint.FILTER_BITMAP_FLAG))
            }
            // Dim what falls outside the circle that will be shown.
            val outside = Path().apply {
                addRect(androidx.compose.ui.geometry.Rect(0f, 0f, size.width, size.height))
                addOval(androidx.compose.ui.geometry.Rect(Offset(2f * u, 2f * u), androidx.compose.ui.geometry.Size(size.width - 4f * u, size.height - 4f * u)))
                fillType = androidx.compose.ui.graphics.PathFillType.EvenOdd
            }
            drawPath(outside, Color.Black.copy(alpha = 0.45f))
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Zoom out", { crop = crop.zoomed(crop.zoom - 0.25f, VIEW) }, kind = ButtonKind.Secondary, enabled = crop.zoom > 1f)
            FamButton("Zoom in", { crop = crop.zoomed(crop.zoom + 0.25f, VIEW) }, kind = ButtonKind.Secondary, enabled = crop.zoom < PhotoCrop.MAX_ZOOM)
            FamButton("Turn", { crop = crop.turned(VIEW) }, kind = ButtonKind.Secondary)
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Use this photo", { onUse(cropToJpeg(bitmap, crop)) }, busy = busy)
            FamButton("Cancel", onCancel, kind = ButtonKind.Secondary)
        }
    }
}

/** The photo controls on a card being changed: add or change a photo, take it off, and the cropper while one is chosen. */
@Composable
fun PhotoControls(p: Profile, photos: Map<String, ByteArray>, busy: Boolean, model: ProfilesModel) =
    PhotoPicker({ ProfileAvatar(p, photos, size = 72) }, p.photo.isNotEmpty(), busy) { model.keepPhoto(p, it) }

/** The same controls for anything with a picture: [avatar] draws it, [keep] gets the square JPEG or null to take it off. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun PhotoPicker(avatar: @Composable () -> Unit, hasPhoto: Boolean, busy: Boolean, keep: (ByteArray?) -> Unit) {
    val context = LocalContext.current
    var chosen by remember { mutableStateOf<Bitmap?>(null) }
    var problem by remember { mutableStateOf("") }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.GetContent()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        val bytes = runCatching { context.contentResolver.openInputStream(uri)?.use { it.readBytes() } }.getOrNull()
        val bmp = bytes?.let { decodeForCrop(it) }
        if (bmp == null) problem = "That picture could not be opened. Choose a JPEG, PNG or WebP image." else { problem = ""; chosen = bmp }
    }
    val bmp = chosen
    if (bmp != null) {
        PhotoCropper(bmp, onUse = { jpeg -> keep(jpeg); chosen = null }, onCancel = { chosen = null }, busy = busy)
        return
    }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        avatar()
        if (problem.isNotEmpty()) FamBanner(BannerKind.Error, problem)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton(if (!hasPhoto) "Add a photo" else "Change photo", { pick.launch("image/*") }, kind = ButtonKind.Secondary)
            if (hasPhoto) FamButton("Remove photo", { keep(null) }, kind = ButtonKind.Secondary, busy = busy)
        }
    }
}
