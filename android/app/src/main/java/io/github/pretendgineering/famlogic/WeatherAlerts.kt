package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material3.Button
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.time.OffsetDateTime
import java.time.format.DateTimeFormatter
import java.time.format.FormatStyle

/**
 * Weather Alerts: official warnings from the US National Weather Service for where you are, your
 * places and family who share their location with you. Each person switches it on for
 * themselves; the server checks who you may watch. A help beside the phone's own emergency
 * alerts, never instead of them.
 */
object WeatherAlerts { var open by mutableStateOf(false) }

private val LEVELS = listOf("warnings" to "Warnings only", "watches" to "Warnings and watches", "advisories" to "Warnings, watches and advisories", "all" to "Everything, statements too")
private val SPOT_NOTE = mapOf("stale" to "Last location is old", "unknown" to "No location yet", "outside" to "Not covered (US only)", "unavailable" to "Not available now")

@Composable
fun WeatherAlertsDialog(prefs: Prefs) {
    Dialog(onDismissRequest = { WeatherAlerts.open = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        WeatherAlertsScreen(prefs) { WeatherAlerts.open = false }
    }
}

private fun JSONArray?.strings(): List<String> = if (this == null) emptyList() else (0 until length()).map { optString(it) }

private fun whenText(s: String): String = runCatching {
    OffsetDateTime.parse(s).atZoneSameInstant(java.time.ZoneId.systemDefault()).format(DateTimeFormatter.ofLocalizedDateTime(FormatStyle.SHORT))
}.getOrDefault("")

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun WeatherAlertsScreen(prefs: Prefs, onBack: (() -> Unit)? = null) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = { Api(prefs.serverUrl, prefs.token) }
    var data by remember { mutableStateOf<JSONObject?>(null) }
    var failed by remember { mutableStateOf("") }
    var people by remember { mutableStateOf<List<Member>>(emptyList()) }
    var editing by remember { mutableStateOf(false) }
    suspend fun load() {
        runCatching { api().call("GET", "/api/weather/alerts") }
            .onSuccess { data = it; failed = "" }.onFailure { failed = it.message ?: "Couldn't load" }
    }
    fun save(patch: JSONObject.() -> Unit) = scope.launch {
        val w = JSONObject((data?.optJSONObject("watch") ?: JSONObject()).toString()).apply(patch)
        runCatching { api().call("PUT", "/api/weather/alerts", w) }
            .onSuccess { data = it; editing = false }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
    }
    LaunchedEffect(Unit) {
        load()
        runCatching { people = api().members(Long.MAX_VALUE / 2).members }
    }
    val body: @Composable (PaddingValues) -> Unit = { pad ->
        val d = data
        val w = d?.optJSONObject("watch")
        val note = "From the ${d?.optString("provider") ?: "US National Weather Service"}, for places in the ${d?.optString("coverage") ?: "United States"}. A help alongside your phone's own emergency alerts, not instead of them."
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 32.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            when {
                d == null && failed.isNotEmpty() -> item { Text(failed) }
                d == null || w == null -> item { Text("Loading…") }
                !w.optBoolean("on") -> {
                    item { Text("Watch where you are, your places, and family who share their location with you.") }
                    item {
                        Button(onClick = { save { put("on", true); put("here", true); put("notify", true); if (optString("level").isEmpty()) put("level", "warnings") } }) { Text("Turn on for me") }
                    }
                    item { Text(note, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                }
                else -> {
                    val alerts = d.optJSONArray("alerts")?.let { a -> (0 until a.length()).map { a.getJSONObject(it) } }.orEmpty()
                    if (alerts.isEmpty()) item { Text(if (d.optString("error").isNotEmpty() && d.optLong("updated") == 0L) "Couldn't check yet." else "No alerts for the places you watch.") }
                    items(alerts, key = { it.optString("id") }) { a -> AlertCard(a) }
                    item {
                        val up = d.optLong("updated")
                        val checked = if (up > 0) "Checked " + java.text.DateFormat.getTimeInstance(java.text.DateFormat.SHORT).format(java.util.Date(up)) else "Not checked yet"
                        val err = d.optString("error")
                        Text(if (err.isNotEmpty()) "$checked. Couldn't check just now: $err." else "$checked.", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    item {
                        val spots = d.optJSONArray("spots")?.let { a -> (0 until a.length()).map { a.getJSONObject(it) } }.orEmpty()
                        Text(spots.joinToString(" · ") { s -> s.optString("label") + (SPOT_NOTE[s.optString("status")]?.let { " ($it)" } ?: "") },
                            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    item {
                        TextButton(onClick = { editing = !editing }) {
                            Text("What I watch"); Icon(if (editing) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore, contentDescription = null)
                        }
                    }
                    if (editing) item { WatchEditor(d, w, people, onSave = { patch -> save(patch) }, onOff = { save { put("on", false) } }) }
                    item { Text(note, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                }
            }
        }
    }
    if (onBack == null) body(PaddingValues(0.dp))
    else Scaffold(topBar = {
        TopAppBar(title = { Text(Access.name("weatheralerts")) }, navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } })
    }) { body(it) }
}

@Composable
private fun AlertCard(a: JSONObject) {
    var open by remember { mutableStateOf(false) }
    val sev = a.optString("severity")
    ElevatedCard(shape = RoundedCornerShape(16.dp), modifier = Modifier.fillMaxWidth(), onClick = { open = !open }) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(4.dp)) {
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text(a.optString("event"), Modifier.weight(1f), fontWeight = FontWeight.SemiBold,
                    color = if (sev == "Extreme" || sev == "Severe") MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurface)
                Icon(if (open) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore, contentDescription = if (open) "Less" else "More")
            }
            Text(a.optJSONArray("for").strings().joinToString(", "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            if (open) {
                a.optString("headline").takeIf { it.isNotEmpty() }?.let { Text(it) }
                Text(listOf(a.optString("area"), a.optString("sender"), a.optString("sent").takeIf { it.isNotEmpty() }?.let { "Issued " + whenText(it) },
                    a.optString("expires").takeIf { it.isNotEmpty() }?.let { "Until " + whenText(it) }).filter { !it.isNullOrEmpty() }.joinToString(" · "),
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                a.optString("instruction").takeIf { it.isNotEmpty() }?.let { Text("What to do", fontWeight = FontWeight.SemiBold); Text(it) }
                a.optString("description").takeIf { it.isNotEmpty() }?.let { Text(it, style = MaterialTheme.typography.bodySmall) }
            }
        }
    }
}

@Composable
private fun WatchEditor(d: JSONObject, w: JSONObject, family: List<Member>, onSave: (JSONObject.() -> Unit) -> Unit, onOff: () -> Unit) {
    var here by remember { mutableStateOf(w.optBoolean("here")) }
    var places by remember { mutableStateOf(w.optJSONArray("places").strings().toSet()) }
    var who by remember { mutableStateOf(w.optJSONArray("people").strings().toSet()) }
    var level by remember { mutableStateOf(w.optString("level").ifEmpty { "warnings" }) }
    var notify by remember { mutableStateOf(w.optBoolean("notify")) }
    var quietFrom by remember { mutableStateOf(w.optString("quietFrom")) }
    var quietTo by remember { mutableStateOf(w.optString("quietTo")) }
    val placeList = d.optJSONArray("places")?.let { a -> (0 until a.length()).map { a.getJSONObject(it) } }.orEmpty()
    val canWatch = d.optJSONArray("people")?.let { a -> (0 until a.length()).map { a.getJSONObject(it).optString("id") } }.orEmpty().toSet()
    val people = family.filter { it.id in canWatch }
    val time = Regex("^([01]\\d|2[0-3]):[0-5]\\d$")
    Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
        Row(verticalAlignment = Alignment.CenterVertically) { Text("Where I am", Modifier.weight(1f)); Switch(here, { here = it }) }
        if (placeList.isNotEmpty()) {
            // Places, tapped to pick (the same as tagging people), shown as the people picker shows people.
            PeoplePicker(emptyList(), places, { places = it }, label = "Places", none = "None", extraEmoji = "📍",
                extras = placeList.map { PickExtra(it.optString("id"), it.optString("name")) })
        }
        if (people.isNotEmpty()) PeoplePicker(people, who, { who = it }, label = "People", none = "Nobody")
        else Text("Nobody shares their location with you yet.", style = MaterialTheme.typography.bodySmall)
        Choice("Which alerts", LEVELS.first { it.first == level }.second, LEVELS) { level = it }
        Row(verticalAlignment = Alignment.CenterVertically) { Text("Notify me", Modifier.weight(1f)); Switch(notify, { notify = it }) }
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
            OutlinedTextField(quietFrom, { quietFrom = it.take(5) }, label = { Text("Quiet from") }, placeholder = { Text("22:00") }, singleLine = true, modifier = Modifier.weight(1f))
            OutlinedTextField(quietTo, { quietTo = it.take(5) }, label = { Text("until") }, placeholder = { Text("07:00") }, singleLine = true, modifier = Modifier.weight(1f))
        }
        Text("In quiet hours only extreme alerts notify; they're all still listed here. Your phone's own settings still apply.",
            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        val quietOk = (quietFrom.isEmpty() || time.matches(quietFrom)) && (quietTo.isEmpty() || time.matches(quietTo))
        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
            Button(enabled = quietOk, onClick = {
                onSave {
                    put("here", here); put("places", JSONArray(places.toList())); put("people", JSONArray(who.filter { it in canWatch }))
                    put("level", level); put("notify", notify); put("quietFrom", quietFrom); put("quietTo", quietTo)
                }
            }) { Text("Save") }
            TextButton(onClick = onOff) { Text("Turn off for me") }
        }
    }
}
