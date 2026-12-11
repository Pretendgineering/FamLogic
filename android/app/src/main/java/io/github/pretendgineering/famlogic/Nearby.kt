package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.clickable
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.ui.draw.clip
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.heightIn
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.ArrowDropDown
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.DropdownMenu
import androidx.compose.material3.DropdownMenuItem
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateListOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch

/** One kind of place Suggest Fences can look for ("pharmacy", "Pharmacies", "Shopping"). */
data class PlaceKind(val id: String, val name: String, val group: String)

private val SUGGEST_RADII = listOf(500, 1000, 2000, 3000, 5000, 10000, 20000)

/**
 * Suggest Fences. Home and Work are added by hand (their address searched or their spot picked,
 * never guessed). Other fences are suggested one kind of place at a time (pharmacies, parks…),
 * within a chosen distance of Home: the server asks OpenStreetMap, sending only Home's spot.
 * Each suggestion's name and size can be changed before its own Add; nothing is made until then.
 */
@Composable
fun NearbyDialog(prefs: Prefs, places: List<Place>, onAddOwn: (String) -> Unit, onDone: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val homes = places.filter { it.name.trim().equals("Home", true) }
    var homeId by remember { mutableStateOf(homes.singleOrNull()?.id) }
    val home = homes.find { it.id == homeId }
    var kinds by remember { mutableStateOf<List<PlaceKind>?>(null) }
    var kind by remember { mutableStateOf<PlaceKind?>(null) }
    var radius by remember { mutableStateOf(3000) }
    var found by remember { mutableStateOf<List<NearbyPlace>?>(null) }
    val names = remember { mutableStateListOf<String>() }
    val sizes = remember { mutableStateListOf<String>() }
    val added = remember { mutableStateListOf<Int>() }
    var error by remember { mutableStateOf("") }
    var busy by remember { mutableStateOf(false) }
    var changed by remember { mutableStateOf(false) }
    // The suggestion being looked at, shown on the little map with Home.
    var picked by remember { mutableStateOf(-1) }
    var cameraSeq by remember { mutableStateOf(0) }
    LaunchedEffect(Unit) {
        runCatching { Api(prefs.serverUrl, prefs.token).placeKinds() }.onSuccess { kinds = it }.onFailure { kinds = emptyList(); error = it.message ?: "Couldn't load the kinds of place." }
    }
    fun search() {
        val h = home ?: return
        val k = kind ?: return
        busy = true; error = ""; found = null
        scope.launch {
            runCatching { Api(prefs.serverUrl, prefs.token).nearbyPlaces(h.lat, h.lon, radius, k.id) }
                .onSuccess { list ->
                    val have = places.map { it.name.trim().lowercase() }.toSet()
                    val fresh = list.filter { it.name.trim().lowercase() !in have }
                    picked = if (fresh.isEmpty()) -1 else 0
                    cameraSeq++
                    names.clear(); names.addAll(fresh.map { it.name })
                    sizes.clear(); sizes.addAll(fresh.map { "60" })
                    added.clear()
                    found = fresh
                }
                .onFailure {
                    error = if (it is java.net.SocketTimeoutException) "The map services are slow right now. Try again in a minute, or add fences on the map."
                        else it.message ?: "Couldn't look around. Try again in a minute."
                }
            busy = false
        }
    }
    AlertDialog(
        onDismissRequest = { if (!busy) onDone() },
        title = { Text("Suggest Fences") },
        text = {
            Column(Modifier.heightIn(max = 520.dp).verticalScroll(rememberScrollState()), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                val own = listOf("Home", "Work").filter { n -> places.none { it.name.trim().equals(n, true) } }
                if (own.isNotEmpty()) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                        own.forEach { n -> FilledTonalButton(onClick = { onAddOwn(n) }) { Text("+ $n") } }
                    }
                    Text("Search the address or pick the spot on the map.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                if (homes.isEmpty()) {
                    Text("Add your Home fence first: suggestions are looked for around it.")
                    return@Column
                }
                // More than one fence called Home: which one to look around (never guessed).
                val spot = { h: Place -> "${h.name} (%.4f, %.4f)".format(java.util.Locale.US, h.lat, h.lon) }
                if (homes.size > 1) Choice("Around", home?.let(spot) ?: "Choose which Home", homes.map { it.id to spot(it) }) { homeId = it; found = null }
                Choice("Look for", kind?.name ?: if (kinds == null) "Loading…" else "Choose a kind of place",
                    kinds.orEmpty().map { it.id to it.name }, groups = kinds.orEmpty().associate { it.id to it.group }) { id -> kind = kinds?.find { it.id == id }; found = null }
                Choice("How far", "Within " + Units.distance(radius.toDouble()), SUGGEST_RADII.map { it.toString() to "Within " + Units.distance(it.toDouble()) }) { radius = it.toInt(); found = null }
                Button(onClick = ::search, enabled = home != null && kind != null && !busy, modifier = Modifier.fillMaxWidth()) { Text(if (busy) "Looking…" else "Search") }
                if (error.isNotEmpty()) {
                    Text(error, color = MaterialTheme.colorScheme.error)
                    OutlinedButton(onClick = ::search, enabled = !busy) { Text("Try again") }
                }
                found?.let { list ->
                    val h = home
                    if (h != null && list.isNotEmpty()) {
                        // Home and the chosen suggestion, fitted together; picking another moves the map to it.
                        val p = list.getOrNull(picked)
                        val dark = LocalDarkTheme.current
                        val tiles = MapStyles.resolve(prefs.mapStyle, dark, prefs.tileUrl, prefs.tileUrlDark, prefs.tileAttribution, prefs.dimMap)
                        val shown = listOfNotNull(h, p?.let { sp -> Place("suggest", h.circleId, names.getOrElse(picked) { sp.name }, sp.lat, sp.lon, (sizes.getOrNull(picked)?.toIntOrNull() ?: 60).toDouble()) })
                        Box(Modifier.fillMaxWidth().height(180.dp).clip(RoundedCornerShape(12.dp))) {
                            OsmMap(
                                members = emptyList(), tiles = tiles, statusOf = { "" },
                                camera = if (p != null) CameraCommand.FitPoints(listOf(TrailPoint(h.lat, h.lon, 0), TrailPoint(p.lat, p.lon, 0)), cameraSeq)
                                    else CameraCommand.Center(h.lat, h.lon, cameraSeq),
                                places = shown, corner = 12.dp,
                            )
                        }
                        Text(if (p == null) h.name else "Showing ${names.getOrElse(picked) { p.name }} with ${h.name}. Tap another's distance to show it.",
                            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (list.isEmpty()) Text("None found within ${Units.distance(radius.toDouble())} of ${home?.name ?: "Home"}. Try further, or another kind.")
                    list.forEachIndexed { i, p ->
                        HorizontalDivider()
                        OutlinedTextField(names[i], { names[i] = it.take(60) }, label = { Text("Fence name") }, singleLine = true, modifier = Modifier.fillMaxWidth(), enabled = i !in added)
                        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            Text("${Units.distance(p.metres.toDouble())} away · ${p.category}",
                                Modifier.weight(1f).clip(RoundedCornerShape(6.dp)).clickable(onClickLabel = "Show it on the map") { picked = i; cameraSeq++ }.padding(vertical = 6.dp),
                                style = MaterialTheme.typography.bodySmall, color = if (i == picked) MaterialTheme.colorScheme.primary else MaterialTheme.colorScheme.onSurfaceVariant)
                            OutlinedTextField(sizes[i], { sizes[i] = it.filter(Char::isDigit).take(4) }, label = { Text("Size (m)") }, singleLine = true,
                                keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.width(96.dp), enabled = i !in added)
                            Button(enabled = i !in added && names[i].isNotBlank(), onClick = {
                                val h = home ?: return@Button
                                val size = (sizes[i].toIntOrNull() ?: 60).coerceIn(30, 5000).toDouble()
                                scope.launch {
                                    runCatching { Api(prefs.serverUrl, prefs.token).createPlace(h.circleId, names[i].trim(), p.lat, p.lon, size, null, false, p.kind, p.category) }
                                        .onSuccess { added.add(i); changed = true; Toast.makeText(context, "Added the fence ${names[i].trim()}", Toast.LENGTH_SHORT).show() }
                                        .onFailure { Toast.makeText(context, it.message ?: "Couldn't add it", Toast.LENGTH_LONG).show() }
                                }
                            }) { Text(if (i in added) "Added" else "Add") }
                        }
                    }
                    if (list.isNotEmpty()) Text("From OpenStreetMap. Only Home's spot is sent to look.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
        },
        confirmButton = { TextButton(enabled = !busy, onClick = onDone) { Text(if (changed) "Done" else "Close") } },
    )
}

/** A labelled choice that opens a short menu (grouped under headings when [groups] says so). */
@Composable
internal fun Choice(label: String, current: String, options: List<Pair<String, String>>, groups: Map<String, String> = emptyMap(), onPick: (String) -> Unit) {
    var open by remember { mutableStateOf(false) }
    Column {
        Text(label, style = MaterialTheme.typography.labelLarge)
        Box {
            OutlinedButton(onClick = { open = true }, enabled = options.isNotEmpty(), modifier = Modifier.fillMaxWidth()) {
                Text(current, Modifier.weight(1f), maxLines = 1, overflow = TextOverflow.Ellipsis)
                Icon(Icons.Filled.ArrowDropDown, contentDescription = null)
            }
            DropdownMenu(open, { open = false }, Modifier.heightIn(max = 420.dp)) {
                var last = ""
                options.forEach { (id, name) ->
                    val g = groups[id].orEmpty()
                    if (g.isNotEmpty() && g != last) {
                        last = g
                        Text(g, Modifier.padding(horizontal = 16.dp, vertical = 6.dp), style = MaterialTheme.typography.labelMedium, color = MaterialTheme.colorScheme.primary)
                    }
                    DropdownMenuItem(text = { Text(name) }, onClick = { open = false; onPick(id) })
                }
            }
        }
    }
}
