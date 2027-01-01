package io.github.pretendgineering.famlogic

import android.os.SystemClock
import android.view.accessibility.AccessibilityManager
import android.widget.Toast
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.navigationBarsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Surface
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch

/**
 * What you just did, with an Undo button, for a few seconds. The server says what can be undone
 * in its answer to the change itself (undo.go), so the screens don't have to know about this.
 */
object Undo {
    data class Offer(val token: String, val said: String, val at: Long = SystemClock.elapsedRealtime())

    /** The latest thing that can be undone. */
    var offer by mutableStateOf<Offer?>(null)
    /** Goes up each time something's undone, for a screen that keeps its own copy. */
    var undone by mutableIntStateOf(0)
        private set

    const val SHOWS_MS = 8_000

    fun heard(token: String?, said: String?) {
        if (!token.isNullOrEmpty()) offer = Offer(token, runCatching { java.net.URLDecoder.decode(said.orEmpty(), "UTF-8") }.getOrDefault(""))
    }

    /** Takes it back and shows how things are now. Null if that worked, or why it didn't. */
    suspend fun take(prefs: Prefs, o: Offer): String? {
        if (offer == o) offer = null
        val module = try {
            Api(prefs.serverUrl, prefs.token).call("POST", "/api/undo/${o.token}", timeoutMs = 20_000).optString("module")
        } catch (e: java.io.IOException) {
            return "Couldn't undo: ${e.message}"
        }
        when (module) {
            "chores" -> ChoreBoard.refresh(prefs)
            "todos" -> OddsEnds.refresh(prefs)
            "calendar" -> Agenda.refresh(prefs)
        }
        undone++
        return null
    }
}

/** The bar itself, over whichever screen is showing: clear of the sections bar and the corner button. */
@Composable
internal fun BoxScope.UndoBar(prefs: Prefs) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope() // before the return: undoing carries on once the bar has gone
    val o = Undo.offer ?: return
    LaunchedEffect(o) {
        // Longer for someone who's asked their phone for more time to act, or uses a screen reader.
        val am = context.getSystemService(AccessibilityManager::class.java)
        val shows = if (android.os.Build.VERSION.SDK_INT >= 29 && am != null)
            am.getRecommendedTimeoutMillis(Undo.SHOWS_MS, AccessibilityManager.FLAG_CONTENT_TEXT or AccessibilityManager.FLAG_CONTENT_CONTROLS)
        else Undo.SHOWS_MS
        delay(o.at + shows - SystemClock.elapsedRealtime())
        if (Undo.offer == o) Undo.offer = null
    }
    val sideRail = Access.isChild && !Access.isDisplay
    val bottomBar = !sideRail && !Access.isDisplay && LocalConfiguration.current.screenWidthDp < 600
    Box(
        Modifier.align(Alignment.BottomStart).navigationBarsPadding()
            .padding(start = if (sideRail) 92.dp else 16.dp, end = 88.dp, bottom = if (bottomBar) 96.dp else 16.dp),
    ) {
        Surface(
            Modifier.upright(Upright.turn).widthIn(max = 420.dp).semantics { liveRegion = LiveRegionMode.Polite },
            shape = RoundedCornerShape(16.dp), color = MaterialTheme.colorScheme.inverseSurface, contentColor = MaterialTheme.colorScheme.inverseOnSurface, shadowElevation = 6.dp,
        ) {
            Row(Modifier.padding(start = 16.dp, end = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Text(o.said, Modifier.weight(1f, fill = false).padding(vertical = 12.dp), maxLines = 3, overflow = TextOverflow.Ellipsis, style = MaterialTheme.typography.bodyMedium)
                TextButton(onClick = {
                    scope.launch { Undo.take(prefs, o)?.let { Toast.makeText(context, it, Toast.LENGTH_LONG).show() } }
                }) { Text("Undo", color = MaterialTheme.colorScheme.inversePrimary) }
            }
        }
    }
}
