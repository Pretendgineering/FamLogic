package io.github.pretendgineering.famlogic.launcher

import androidx.compose.animation.AnimatedVisibility
import androidx.compose.animation.core.MutableTransitionState
import androidx.compose.animation.core.Spring
import androidx.compose.animation.core.spring
import androidx.compose.animation.core.tween
import androidx.compose.animation.fadeIn
import androidx.compose.animation.fadeOut
import androidx.compose.animation.slideInVertically
import androidx.compose.animation.slideOutVertically
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.BoxScope
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.draw.shadow
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.delay
import org.json.JSONObject

/** What happened today, across the screen: choose an entry to open where it happened (the map, Chores). */
@Composable
internal fun FeedView(feed: JSONObject?, look: Look, onOpen: (JSONObject) -> Unit, onBack: () -> Unit) {
    val items = objs(feed?.optJSONArray("items")).sortedByDescending { it.optLong("time") }
    val first = remember { FocusRequester() }
    ViewFrame("Today", look, onBack, start = if (items.isNotEmpty()) first else null, bleed = true) {
        if (items.isEmpty()) { Empty("A quiet day so far.", look); return@ViewFrame }
        LazyColumn(Modifier.fillMaxSize(), verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(start = 8.dp, end = 8.dp, top = 8.dp, bottom = 28.dp)) {
            itemsIndexed(items) { i, e ->
                FeedRow(e, look, if (i == 0) Modifier.focusRequester(first) else Modifier) { onOpen(e) }
            }
        }
    }
}

private fun feedWhat(e: JSONObject): String = when (e.optString("type")) {
    "arrived" -> "got to ${e.optString("place", "a place")}"
    "left" -> "left ${e.optString("place", "a place")}"
    "checkin" -> "checked in" + e.optString("note").takeIf { it.isNotEmpty() }?.let { ": $it" }.orEmpty()
    "chore_done" -> "did ${e.optString("title")}"
    "reward_spent" -> "got ${e.optString("title")}"
    "trip" -> "finished a trip"
    "drive_start" -> "started driving"
    "sos" -> "sent an SOS"
    "sos_end" -> "is OK"
    "battery_low" -> "is low on battery (${e.optInt("battery")}%)"
    else -> e.optString("type").replace('_', ' ')
}

private fun feedEmoji(type: String) = when (type) {
    "arrived" -> "📍"; "left" -> "👋"; "checkin" -> "✅"; "chore_done" -> "🧹"; "reward_spent" -> "⭐"; "trip" -> "🗺️"
    "drive_start" -> "🚗"; "sos" -> "🆘"; "sos_end" -> "💚"; "battery_low" -> "🔋"; else -> "•"
}

@Composable
private fun FeedRow(e: JSONObject, look: Look, modifier: Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    val ink = if (focused) look.onAccent else look.ink
    Row(
        modifier.fillMaxWidth().tvFocus(look, look.card, 18.dp, grow = 1.015f, fill = true) { focused = it }.clickable(onClick = onClick).padding(horizontal = 20.dp, vertical = 12.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Text(feedEmoji(e.optString("type")), Modifier.width(40.dp), fontSize = 24.sp)
        Column(Modifier.weight(1f)) {
            Text("${e.optString("name")} ${feedWhat(e)}", color = ink, fontSize = 18.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(time(e.optLong("time")), color = if (focused) look.onAccent.copy(alpha = .8f) else look.soft, fontSize = 13.sp)
        }
        Text("›", color = ink, fontSize = 26.sp)
    }
}

/**
 * Family updates popping up: the newest feed entry flies up into a corner with a bounce,
 * stays a few seconds, then drops away.
 */
@Composable
internal fun BoxScope.FeedPopup(queue: MutableList<JSONObject>, look: Look, saver: Boolean) {
    val e = queue.firstOrNull() ?: return
    val shown = remember(e) { MutableTransitionState(false).apply { targetState = true } }
    LaunchedEffect(e) {
        delay(6_000)
        shown.targetState = false
        delay(700)
        queue.remove(e)
    }
    AnimatedVisibility(shown, Modifier.align(Alignment.BottomEnd).padding(end = if (saver) 40.dp else 120.dp, bottom = if (saver) 48.dp else 30.dp),
        enter = slideInVertically(spring(dampingRatio = .5f, stiffness = Spring.StiffnessMediumLow)) { it * 2 } + fadeIn(tween(250)),
        exit = slideOutVertically(tween(450)) { it * 2 } + fadeOut(tween(400))) {
        Row(
            Modifier.widthIn(min = 300.dp, max = 440.dp).shadow(16.dp, RoundedCornerShape(22.dp)).clip(RoundedCornerShape(22.dp)).background(if (saver) Color(0xEE1C1A29) else look.card).padding(horizontal = 18.dp, vertical = 14.dp),
            verticalAlignment = Alignment.CenterVertically,
        ) {
            Text(feedEmoji(e.optString("type")), fontSize = 28.sp)
            Column(Modifier.padding(start = 14.dp)) {
                Text("${e.optString("name")} ${feedWhat(e)}", color = if (saver) Color(0xFFE6E1F5) else look.ink, fontSize = 18.sp, maxLines = 2, overflow = TextOverflow.Ellipsis)
                Text(time(e.optLong("time")), color = if (saver) Color(0xFF9A93B5) else look.soft, fontSize = 13.sp)
            }
        }
    }
}
