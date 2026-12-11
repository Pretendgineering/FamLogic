package io.github.pretendgineering.famlogic

import android.content.Context
import android.graphics.Bitmap
import android.graphics.BitmapFactory
import android.net.Uri
import android.os.Build
import android.util.LruCache
import androidx.compose.foundation.Image
import androidx.compose.foundation.border
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.clip
import androidx.compose.ui.graphics.ImageBitmap
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.Dispatchers
import kotlinx.coroutines.withContext

/**
 * People's pictures: loaded from the family's server once per version and kept in memory, so a
 * list full of faces doesn't fetch each one again.
 */
object Faces {
    private val cache = LruCache<String, ImageBitmap>(64)

    fun cached(m: Member): ImageBitmap? = cache.get(m.id + ":" + m.photo)

    suspend fun load(context: Context, m: Member): ImageBitmap? {
        val key = m.id + ":" + m.photo
        cache.get(key)?.let { return it }
        val prefs = Prefs(context)
        return try {
            val bytes = Api(prefs.serverUrl, prefs.token).bytes("/api/avatars/${Uri.encode(m.id)}?v=${Uri.encode(m.photo)}")
            withContext(Dispatchers.Default) { BitmapFactory.decodeByteArray(bytes, 0, bytes.size) }?.asImageBitmap()?.also { cache.put(key, it) }
        } catch (_: Exception) {
            null
        }
    }

    /** A picked picture, turned the way the camera said is up, its short side at most [maxSide]. */
    suspend fun decodeUpright(context: Context, uri: Uri, maxSide: Int): Bitmap = withContext(Dispatchers.IO) {
        if (Build.VERSION.SDK_INT >= 28) {
            val src = android.graphics.ImageDecoder.createSource(context.contentResolver, uri)
            android.graphics.ImageDecoder.decodeBitmap(src) { decoder, info, _ ->
                val side = minOf(info.size.width, info.size.height)
                if (side > maxSide) {
                    val scale = maxSide.toFloat() / side
                    decoder.setTargetSize((info.size.width * scale).toInt().coerceAtLeast(1), (info.size.height * scale).toInt().coerceAtLeast(1))
                }
                decoder.allocator = android.graphics.ImageDecoder.ALLOCATOR_SOFTWARE
            }
        } else {
            val bounds = BitmapFactory.Options().apply { inJustDecodeBounds = true }
            context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, bounds) }
            var sample = 1
            while (minOf(bounds.outWidth, bounds.outHeight) / (sample * 2) >= maxSide) sample *= 2
            val raw = context.contentResolver.openInputStream(uri)?.use { BitmapFactory.decodeStream(it, null, BitmapFactory.Options().apply { inSampleSize = sample }) }
                ?: throw java.io.IOException("Couldn't open that picture")
            // Older Android doesn't turn camera photos upright as it decodes: read the EXIF tag.
            val degrees = runCatching {
                context.contentResolver.openInputStream(uri)?.use {
                    when (androidx.exifinterface.media.ExifInterface(it).getAttributeInt(androidx.exifinterface.media.ExifInterface.TAG_ORIENTATION, 1)) {
                        6 -> 90f; 3 -> 180f; 8 -> 270f; else -> 0f
                    }
                } ?: 0f
            }.getOrDefault(0f)
            if (degrees == 0f) raw
            else Bitmap.createBitmap(raw, 0, 0, raw.width, raw.height, android.graphics.Matrix().apply { postRotate(degrees) }, true)
        }
    }
}

/** Someone's circle: their picture if they have one, otherwise their emoji (or initial) on their color. */
@Composable
fun Avatar(m: Member, size: Int = 36) {
    if (m.photo.isEmpty()) return Avatar(m.name, m.emoji, m.color, size)
    val context = LocalContext.current
    // Keyed on the person and picture, so a new photo (or someone else in this spot) starts
    // fresh rather than keeping the old picture (produceState's state outlives its keys).
    val pic = remember(m.id, m.photo) { mutableStateOf(Faces.cached(m)) }
    LaunchedEffect(m.id, m.photo) { if (pic.value == null) pic.value = Faces.load(context, m) }
    val p = pic.value
    if (p == null) Avatar(m.name, m.emoji, m.color, size)
    // A ring in their color frames the photo, as the colored circle frames an emoji.
    else Image(
        p, contentDescription = null, contentScale = ContentScale.Crop,
        modifier = Modifier.size(size.dp).clip(CircleShape)
            .border((size / 18f).coerceIn(1.5f, 3f).dp, androidx.compose.ui.graphics.Color(parseColor(m.color)), CircleShape),
    )
}

/** The same, for someone who may not be known (a sender who has left, say). */
@Composable
fun Avatar(m: Member?, size: Int) {
    if (m == null) Avatar("?", "", "#888888", size) else Avatar(m, size)
}
