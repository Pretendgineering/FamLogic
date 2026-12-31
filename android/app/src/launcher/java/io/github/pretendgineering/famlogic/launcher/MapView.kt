package io.github.pretendgineering.famlogic.launcher

import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.LocationOn
import androidx.compose.material3.Icon
import androidx.compose.material3.Text
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.produceState
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.draw.alpha
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.delay

@Composable
internal fun MapView(prefs: Prefs, api: Api, look: Look, focusOn: String? = null, onBack: () -> Unit) {
    val res by produceState<MembersResponse?>(null) {
        while (true) { value = runCatching { api.members(0) }.getOrDefault(value); delay(30_000) }
    }
    // Who the map is zoomed to ("" = everyone), and a counter so choosing again re-centers.
    var chosen by remember { mutableStateOf(focusOn.orEmpty()) }
    var seq by remember { mutableIntStateOf(1) }
    val first = remember { FocusRequester() }
    ViewFrame("Map", look, onBack, start = first) {
        val r = res
        if (r == null) { Empty("Loading…", look); return@ViewFrame }
        val people = r.members.filter { it.access != "display" && it.role != "dependent" }
        val who = people.find { it.id == chosen }
        val loc = who?.loc
        Row(Modifier.fillMaxSize(), horizontalArrangement = Arrangement.spacedBy(18.dp)) {
            LazyColumn(Modifier.width(230.dp).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(6.dp)) {
                item {
                    PersonRow("Everyone", "${people.count { it.loc != null }} on the map", null, look, chosen.isEmpty(), if (chosen.isEmpty()) Modifier.focusRequester(first) else Modifier) { chosen = ""; seq++ }
                }
                items(people, key = { it.id }) { p ->
                    PersonRow(p.name, if (p.loc == null) "No location yet" else Seen.where(p), p, look, p.id == chosen,
                        if (p.id == chosen) Modifier.focusRequester(first) else Modifier) { chosen = p.id; seq++ }
                }
            }
            Box(Modifier.weight(1f).fillMaxHeight().clip(RoundedCornerShape(24.dp))) {
                OsmMap(
                    members = people.filter { it.loc != null && !it.paused },
                    tiles = MapStyles.resolve(prefs.mapStyle, LocalDarkTheme.current, r.server.tileUrl, r.server.tileUrlDark, r.server.tileAttribution, prefs.dimMap),
                    camera = if (loc != null) CameraCommand.Center(loc.lat, loc.lon, seq) else CameraCommand.FitAll(seq),
                    statusOf = { Seen.where(it) },
                    places = r.places,
                    modifier = Modifier.fillMaxSize(),
                    // Keep the chosen person in the middle as they move.
                    follow = who?.takeIf { it.loc != null }?.id,
                )
            }
        }
    }
}

/** A person in the map's list (or "Everyone"): choose one to zoom the map to them. */
@Composable
private fun PersonRow(name: String, sub: String, p: Member?, look: Look, chosen: Boolean, modifier: Modifier, onClick: () -> Unit) {
    var focused by remember { mutableStateOf(false) }
    Row(
        modifier.fillMaxWidth().tvFocus(look, if (chosen) look.accent.copy(alpha = .22f) else look.card, 16.dp, grow = 1.03f, fill = true) { focused = it }
            .clickable(onClick = onClick).padding(horizontal = 12.dp, vertical = 8.dp),
        verticalAlignment = Alignment.CenterVertically,
    ) {
        Box(Modifier.size(34.dp).clip(CircleShape).background(if (p != null) Color(parseColor(p.color)) else look.accent), contentAlignment = Alignment.Center) {
            if (p != null) Text(p.emoji.ifEmpty { initialOf(p.name) }, color = Color.White, fontSize = 16.sp)
            else Icon(Icons.Filled.LocationOn, null, tint = look.onAccent, modifier = Modifier.size(20.dp))
        }
        Column(Modifier.padding(start = 10.dp)) {
            Text(name, color = if (focused) look.onAccent else look.ink, fontSize = 16.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
            Text(sub, color = if (focused) look.onAccent.copy(alpha = .8f) else look.soft, fontSize = 12.sp, maxLines = 1, overflow = TextOverflow.Ellipsis)
        }
    }
}
