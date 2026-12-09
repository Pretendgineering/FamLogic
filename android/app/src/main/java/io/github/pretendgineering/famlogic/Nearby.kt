package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

/**
 * "Find shops, fuel stations and schools near home": asks the server (which asks
 * OpenStreetMap, sending only the spot's coordinates) for named places around Home,
 * and makes a fence of each one that's ticked. Shops and fuel stations come ticked.
 */
@Composable
fun NearbyDialog(prefs: Prefs, places: List<Place>, onDone: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val home = places.firstOrNull { it.name.equals("Home", true) } ?: places.firstOrNull()
    var found by remember { mutableStateOf<List<NearbyPlace>?>(null) }
    var error by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    val ticked = remember { mutableStateListOf<String>() }
    var attempt by remember { mutableIntStateOf(0) } // "Try again" asks once more (public map services are often busy)
    LaunchedEffect(attempt) {
        if (home == null) return@LaunchedEffect
        runCatching { Api(prefs.serverUrl, prefs.token).nearbyPlaces(home.lat, home.lon) }
            .onSuccess { list ->
                val have = places.map { it.name.lowercase() }.toSet()
                val fresh = list.filter { it.name.lowercase() !in have }
                found = fresh
                ticked.addAll(fresh.filter { it.category != "Schools" }.map { it.name })
            }
            .onFailure {
                error = if (it is java.net.SocketTimeoutException) "The map services are slow right now. Try again in a minute, or add fences on the map."
                    else it.message ?: "Couldn't look around. Try again in a minute."
            }
    }
    AlertDialog(
        onDismissRequest = { if (!busy) onDone() },
        title = { Text("Near ${home?.name ?: "home"}") },
        text = {
            Column(Modifier.heightIn(max = 380.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(4.dp)) {
                when {
                    error.isNotEmpty() -> Text(error)
                    found == null -> Text("Looking around… this can take up to half a minute.")
                    found!!.isEmpty() -> Text("Nothing new to suggest within about 3 km.")
                    else -> {
                        Text("Found by asking OpenStreetMap about this area. Tick the ones that matter.", style = MaterialTheme.typography.bodySmall)
                        found!!.forEach { p ->
                            Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                                Column(Modifier.weight(1f)) {
                                    Text(p.name, style = MaterialTheme.typography.bodyLarge)
                                    Text("${p.category} · ${Units.distance(p.metres.toDouble())}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                                }
                                Switch(checked = p.name in ticked, colors = accentSwitch(), onCheckedChange = { on -> if (on) ticked.add(p.name) else ticked.remove(p.name) })
                            }
                        }
                    }
                }
            }
        },
        confirmButton = {
            if (error.isNotEmpty()) TextButton(onClick = { error = ""; attempt++ }) { Text("Try again") }
            if (found?.isNotEmpty() == true) TextButton(enabled = ticked.isNotEmpty() && !busy, onClick = {
                busy = true
                scope.launch {
                    var n = 0
                    val api = Api(prefs.serverUrl, prefs.token)
                    found!!.filter { it.name in ticked }.forEach { p ->
                        runCatching { api.createPlace(home!!.circleId, p.name, p.lat, p.lon, FenceDraft.DEFAULT_RADIUS + 10, null, false, p.kind, p.category) }.onSuccess { n++ }
                    }
                    Toast.makeText(context, "Added $n ${if (n == 1) "fence" else "fences"}", Toast.LENGTH_SHORT).show()
                    onDone()
                }
            }) { Text("Add the ticked ones") }
        },
        dismissButton = { TextButton(enabled = !busy, onClick = onDone) { Text(if (found?.isNotEmpty() == true) "Cancel" else "Close") } },
    )
}
