package io.github.pretendgineering.famlogic

import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.verticalScroll
import androidx.compose.foundation.layout.width
import android.widget.Toast
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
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
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.Delete
import androidx.compose.material.icons.filled.ExpandLess
import androidx.compose.material.icons.filled.ExpandMore
import androidx.compose.material.icons.filled.MoreVert
import androidx.compose.foundation.layout.height
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.LinearProgressIndicator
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

/*
 * Maintenance: one place for everything the family looks after. Homes keep their own
 * page (Home care) and vehicles theirs (Vehicles); this hub shows what's coming up across
 * all of them, the year's spending, and the other things (appliances, computers, servers,
 * tools) with their service history. Tools: the things opened on their own (Family
 * Meetings, Fuel & Mileage, Progress Tracker), switched on and off by an admin.
 * The server decides who may see and change what; these screens show what it allows.
 */

object Maintenance { var open by mutableStateOf(false) }
object Tools { var open by mutableStateOf(false) }
object Progress { var open by mutableStateOf(false) }

private fun money(v: Double) = if (v == 0.0) "" else "%,.2f".format(v)
private fun JSONObject.arr(k: String) = optJSONArray(k) ?: JSONArray()
private fun JSONArray.objs() = (0 until length()).map { getJSONObject(it) }

@Composable
fun MaintenanceDialog(prefs: Prefs) {
    Dialog(onDismissRequest = { Maintenance.open = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        MaintenanceScreen(prefs) { Maintenance.open = false }
    }
}

@OptIn(ExperimentalMaterial3Api::class, ExperimentalLayoutApi::class)
@Composable
fun MaintenanceScreen(prefs: Prefs, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = { Api(prefs.serverUrl, prefs.token) }
    var hub by remember { mutableStateOf<JSONObject?>(null) }
    var things by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var putAway by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    var failed by remember { mutableStateOf("") }
    var openThing by remember { mutableStateOf<String?>(null) }
    var adding by remember { mutableStateOf(false) }
    suspend fun load() {
        runCatching {
            hub = api().call("GET", "/api/maintenance")
            things = api().call("GET", "/api/assets").arr("assets").objs()
            putAway = runCatching { api().call("GET", "/api/assets?putAway=1").arr("assets").objs() }.getOrDefault(emptyList())
            failed = ""
        }.onFailure { failed = it.message ?: "Couldn't load it" }
    }
    LaunchedEffect(Unit) { load() }
    // Coming back from Home care or Vehicles: what's coming up may have changed.
    LaunchedEffect(HomeCare.open, VehicleLog.open) { if (!HomeCare.open && !VehicleLog.open) load() }
    val h = hub
    val canEdit = h?.optBoolean("canEdit") == true
    val thing = things.find { it.optString("id") == openThing }
    if (thing != null) {
        AssetScreen(prefs, thing, canEdit, onBack = { openThing = null }) { scope.launch { load() } }
        return
    }
    Scaffold(topBar = {
        TopAppBar(title = { Text(Access.name("maintenance")) }, navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } })
    }, floatingActionButton = {
        if (canEdit) ExtendedFloatingActionButton(onClick = { adding = true }, modifier = Modifier.pageFab()) {
            Icon(Icons.Filled.Add, contentDescription = null); Text("Add a thing", Modifier.padding(start = 8.dp))
        }
    }) { pad ->
        if (h == null) { Text(failed.ifEmpty { "Loading…" }, Modifier.padding(pad).padding(16.dp)); return@Scaffold }
        val parts = h.optJSONObject("parts") ?: JSONObject()
        val spend = h.optJSONObject("spend12") ?: JSONObject()
        val today = java.text.SimpleDateFormat("yyyy-MM-dd", java.util.Locale.US).format(java.util.Date())
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            item {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    if (parts.optBoolean("home")) FilledTonalButton(onClick = { HomeCare.open = true }) { Text(Access.name("homestead")) }
                    if (parts.optBoolean("vehicles")) FilledTonalButton(onClick = { VehicleLog.open = true }) { Text(Access.name("garage")) }
                }
            }
            val total = listOf("vehicles", "fuel", "assets").sumOf { spend.optDouble(it, 0.0) }
            if (total > 0) item {
                ElevatedCard(shape = RoundedCornerShape(16.dp)) {
                    Column(Modifier.padding(12.dp).fillMaxWidth()) {
                        Text(money(total), style = MaterialTheme.typography.headlineSmall, color = Accent2, fontWeight = FontWeight.Bold)
                        Text(listOfNotNull(
                            money(spend.optDouble("vehicles", 0.0)).takeIf { it.isNotEmpty() }?.let { "vehicle services $it" },
                            money(spend.optDouble("fuel", 0.0)).takeIf { it.isNotEmpty() }?.let { "fuel $it" },
                            money(spend.optDouble("assets", 0.0)).takeIf { it.isNotEmpty() }?.let { "other things $it" },
                        ).joinToString(" · ") + " · the last 12 months", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                }
            }
            val upcoming = h.arr("upcoming").objs()
            item { Text("Coming up", style = MaterialTheme.typography.titleMedium) }
            if (upcoming.isEmpty()) item { Text("Nothing due. Upkeep you set up on a home, vehicle or thing shows here, and in Chores.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            items(upcoming.take(30), key = { "u" + it.optString("id") }) { j ->
                val due = j.optString("due")
                Column {
                    Text(j.optString("title"), style = MaterialTheme.typography.bodyLarge)
                    Text("${j.optString("asset")} · " + (if (due < today) "overdue, was due $due" else "due $due"), style = MaterialTheme.typography.bodySmall,
                        color = if (due < today) MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant)
                }
            }
            val rows = h.arr("assets").objs()
            item { Text("Everything", style = MaterialTheme.typography.titleMedium) }
            if (rows.isEmpty()) item { Text("Nothing yet.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            items(rows, key = { "a" + it.optString("area") + it.optString("id") }) { a ->
                val open: () -> Unit = when (a.optString("area")) {
                    "home" -> { { HomeCare.open = true } }
                    "vehicles" -> { { VehicleLog.open = true } }
                    else -> { { openThing = a.optString("id") } }
                }
                Row(Modifier.fillMaxWidth().clickable(onClick = open).padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(a.optString("name"), style = MaterialTheme.typography.bodyLarge)
                        Text(listOfNotNull(a.optString("kind"), a.optString("next").takeIf { it.isNotEmpty() }?.let { "next $it" }).joinToString(" · "),
                            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    money(a.optDouble("spend12", 0.0)).takeIf { it.isNotEmpty() }?.let { Text(it, color = Accent2) }
                }
            }
            // Removed things are put away with their history: bringing one back brings its upkeep chores back.
            if (putAway.isNotEmpty()) item { Text("Put away", style = MaterialTheme.typography.titleMedium) }
            items(putAway, key = { "p" + it.optString("id") }) { a ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(a.optString("name"), style = MaterialTheme.typography.bodyLarge)
                        Text(a.optString("kind") + " · " + a.arr("service").length() + " in its history", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (canEdit) TextButton(onClick = {
                        scope.launch {
                            runCatching { api().call("POST", "/api/assets/${a.optString("id")}/restore") }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                            load()
                        }
                    }) { Text("Bring back") }
                }
            }
        }
    }
    if (adding) {
        val kinds = h?.arr("kinds")?.let { k -> (0 until k.length()).map { k.getString(it) } } ?: listOf("other")
        AssetEditDialog(null, kinds, onDismiss = { adding = false }) { body ->
            adding = false
            scope.launch {
                runCatching { api().call("POST", "/api/assets", body) }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                load()
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AssetEditDialog(a: JSONObject?, kinds: List<String>, onDismiss: () -> Unit, onSave: (JSONObject) -> Unit) {
    val fields = listOf("name" to "Name", "make" to "Make", "model" to "Model", "serial" to "Serial number", "where" to "Where it is", "bought" to "Bought (YYYY-MM-DD)", "warranty" to "Warranty to (YYYY-MM-DD)")
    var values by remember { mutableStateOf(fields.associate { (k, _) -> k to (a?.optString(k) ?: "") }) }
    var kind by remember { mutableStateOf(a?.optString("kind")?.ifEmpty { null } ?: kinds.first()) }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(if (a == null) "Add a thing" else "Change ${a.optString("name")}") },
        text = {
            LazyColumn(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                item { FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) { kinds.forEach { k -> FilterChip(k == kind, { kind = k }, label = { Text(k) }) } } }
                items(fields) { (k, label) -> OutlinedTextField(values[k].orEmpty(), { v -> values = values + (k to v) }, label = { Text(label) }, singleLine = true) }
            }
        },
        confirmButton = {
            TextButton(enabled = values["name"].orEmpty().isNotBlank(), onClick = {
                // Only what changed is sent, so a field this form doesn't show is never cleared.
                val body = JSONObject().put("kind", kind)
                fields.forEach { (k, _) -> if (a == null || values[k] != a.optString(k)) body.put(k, values[k].orEmpty().trim()) }
                onSave(body)
            }) { Text("Save") }
        },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
private fun AssetScreen(prefs: Prefs, a: JSONObject, canEdit: Boolean, onBack: () -> Unit, reload: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = { Api(prefs.serverUrl, prefs.token) }
    val id = a.optString("id")
    var logging by remember { mutableStateOf(false) }
    var editing by remember { mutableStateOf(false) }
    var confirmDelete by remember { mutableStateOf(false) }
    androidx.activity.compose.BackHandler(onBack = onBack)
    fun act(method: String, path: String, body: JSONObject? = null, after: () -> Unit = {}) = scope.launch {
        runCatching { api().call(method, path, body) }.onSuccess { after() }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
        reload()
    }
    Scaffold(topBar = {
        TopAppBar(title = { Text(a.optString("name")) }, navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } },
            actions = { if (canEdit) { TextButton(onClick = { editing = true }) { Text("Change") }; IconButton(onClick = { confirmDelete = true }) { Icon(Icons.Filled.Delete, "Remove") } } })
    }, floatingActionButton = {
        if (canEdit) ExtendedFloatingActionButton(onClick = { logging = true }, modifier = Modifier.pageFab()) {
            Icon(Icons.Filled.Add, contentDescription = null); Text("Log a service", Modifier.padding(start = 8.dp))
        }
    }) { pad ->
        val service = a.arr("service").objs()
        val reminders = a.arr("reminders").objs().filter { !it.optBoolean("finished") }
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            item {
                Text(listOf("kind", "make", "model", "serial", "where").mapNotNull { k -> a.optString(k).takeIf { it.isNotEmpty() } }.joinToString(" · "),
                    color = MaterialTheme.colorScheme.onSurfaceVariant)
                listOfNotNull(a.optString("bought").takeIf { it.isNotEmpty() }?.let { "Bought $it" }, a.optString("warranty").takeIf { it.isNotEmpty() }?.let { "Warranty to $it" })
                    .takeIf { it.isNotEmpty() }?.let { Text(it.joinToString(" · "), style = MaterialTheme.typography.bodySmall) }
                money(a.optDouble("spend12", 0.0)).takeIf { it.isNotEmpty() }?.let { Text("$it in the last 12 months", color = Accent2) }
            }
            if (reminders.isNotEmpty()) {
                item { Text("Coming up", style = MaterialTheme.typography.titleMedium) }
                items(reminders) { c -> Text(c.optString("title") + " · due " + c.optString("due") + (c.optString("every").takeIf { it.isNotEmpty() }?.let { " · " + everyText(it) } ?: "")) }
            }
            item { Text("History", style = MaterialTheme.typography.titleMedium) }
            if (service.isEmpty()) item { Text("Nothing logged yet.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            // Newest first, keeping each entry's place in the saved (oldest first) list for removing it.
            items(service.withIndex().reversed().toList()) { (i, s) ->
                Row(verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(s.optString("what"), style = MaterialTheme.typography.bodyLarge)
                        Text(s.optString("date") + (money(s.optDouble("cost", 0.0)).takeIf { it.isNotEmpty() }?.let { " · $it" } ?: ""),
                            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    if (canEdit) IconButton(onClick = { act("DELETE", "/api/assets/$id/service/$i") }) { Icon(Icons.Filled.Delete, "Remove this entry") }
                }
            }
        }
    }
    if (logging) {
        var what by remember { mutableStateOf("") }
        var cost by remember { mutableStateOf("") }
        var date by remember { mutableStateOf("") }
        var every by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { logging = false },
            title = { Text("Log a service") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(what, { what = it }, label = { Text("What was done") }, singleLine = true)
                    OutlinedTextField(cost, { cost = it.filter { c -> c.isDigit() || c == '.' } }, label = { Text("Cost") }, singleLine = true)
                    OutlinedTextField(date, { date = it }, label = { Text("Day (YYYY-MM-DD, blank for today)") }, singleLine = true)
                    Text("Repeats (adds a chore for next time)", style = MaterialTheme.typography.bodySmall)
                    Row(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        listOf("" to "No", "3 months" to "3 mo", "6 months" to "6 mo", "12 months" to "Yearly").forEach { (v, l) -> FilterChip(every == v, { every = v }, label = { Text(l) }) }
                    }
                }
            },
            confirmButton = {
                TextButton(enabled = what.isNotBlank(), onClick = {
                    logging = false
                    act("POST", "/api/assets/$id/service", JSONObject().put("what", what.trim()).put("cost", cost.toDoubleOrNull() ?: 0.0).put("date", date.trim()).put("every", every))
                }) { Text("Log it") }
            },
            dismissButton = { TextButton(onClick = { logging = false }) { Text("Cancel") } },
        )
    }
    if (editing) AssetEditDialog(a, listOf("appliance", "computer", "server", "tool", "other"), onDismiss = { editing = false }) { body ->
        editing = false
        act("PUT", "/api/assets/$id", body)
    }
    if (confirmDelete) AlertDialog(
        onDismissRequest = { confirmDelete = false },
        title = { Text("Remove ${a.optString("name")}?") },
        text = { Text("It's put away with its history, and its upkeep chores stop. You can bring it back from Put away.") },
        confirmButton = { TextButton(onClick = { confirmDelete = false; act("DELETE", "/api/assets/$id") { onBack() } }) { Text("Remove") } },
        dismissButton = { TextButton(onClick = { confirmDelete = false }) { Text("Keep it") } },
    )
}

/** Tools: each opened on its own; an admin switches them on and off here for the family. */
@Composable
fun ToolsDialog(prefs: Prefs, features: Set<String>) {
    Dialog(onDismissRequest = { Tools.open = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        ToolsScreen(prefs, features) { Tools.open = false }
    }
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ToolsScreen(prefs: Prefs, features: Set<String>, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = { Api(prefs.serverUrl, prefs.token) }
    val admin = prefs.access == "admin"
    var tools by remember { mutableStateOf<List<JSONObject>?>(null) }
    suspend fun load() {
        runCatching { tools = api().call("GET", "/api/modules").arr("modules").objs().filter { it.optString("group") == "tools" && it.optBoolean("available") } }
            .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
    }
    LaunchedEffect(Unit) { load() }
    // The workspace: on a tablet (or a wide window) the tools down the left and the chosen one beside
    // them; on a phone each tool is a box on the Tools page that opens right there. Nothing opens as
    // a separate page.
    val wide = with(androidx.compose.ui.platform.LocalDensity.current) { androidx.compose.ui.platform.LocalWindowInfo.current.containerSize.width.toDp() } >= 600.dp
    var chosen by androidx.compose.runtime.saveable.rememberSaveable { mutableStateOf<String?>(null) }
    var managing by androidx.compose.runtime.saveable.rememberSaveable { mutableStateOf(false) }
    val list = tools
    val usable = list.orEmpty().filter { it.optBoolean("enabled") && Access.can(it.optString("id")) && prefs.access != "dependent" && it.optString("id") in TOOL_IDS &&
        (it.optString("id") != "screentime" || ScreenTimeTool.mayUse(prefs)) }
    if (chosen != null && list != null && usable.none { it.optString("id") == chosen }) chosen = null
    val shown = chosen ?: if (wide && !managing) usable.firstOrNull()?.optString("id") else null
    @Composable fun Tool(id: String, back: () -> Unit) = when (id) {
        "meetings" -> MeetingRoomScreen(prefs, back)
        "fuel" -> VehicleLogScreen(prefs, back)
        "progress" -> ProgressScreen(prefs, back)
        "weatheralerts" -> WeatherAlertsScreen(prefs, back)
        "screentime" -> ScreenTimeScreen(prefs, back)
        else -> {}
    }
    // Switching a tool on or off is for the whole family (an admin's); a tool's own ⋮ turns it off.
    fun setOn(id: String, want: Boolean) = scope.launch {
        runCatching { api().call("POST", "/api/modules", JSONObject().put("enabled", JSONObject().put(id, want))) }
            .onSuccess { Toast.makeText(context, (list?.find { it.optString("id") == id }?.optString("name") ?: "Tool") + if (want) " is on" else " is off for the family", Toast.LENGTH_SHORT).show() }
            .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
        if (chosen == id && !want) chosen = null
        load()
    }
    @Composable fun ToolMenu(id: String) {
        if (!admin) return
        var open by remember { mutableStateOf(false) }
        Box {
            IconButton(onClick = { open = true }) { Icon(Icons.Filled.MoreVert, "More for this tool") }
            androidx.compose.material3.DropdownMenu(open, { open = false }) {
                androidx.compose.material3.DropdownMenuItem(text = { Text("Disable tool") }, onClick = { open = false; setOn(id, false) })
            }
        }
    }
    // Tools that are off: an admin turns one on here (others just see there's nothing more).
    @Composable fun MoreTools() {
        val off = list.orEmpty().filter { !it.optBoolean("enabled") && it.optString("id") in TOOL_IDS }
        if (!admin || off.isEmpty()) return
        Text("More tools", Modifier.padding(top = 8.dp), style = MaterialTheme.typography.titleSmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
        off.forEach { t ->
            Row(Modifier.fillMaxWidth().padding(vertical = 4.dp), verticalAlignment = Alignment.CenterVertically) {
                Column(Modifier.weight(1f)) {
                    Text(t.optString("name"), style = MaterialTheme.typography.bodyLarge)
                    Text(t.optString("description"), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 2)
                }
                FilledTonalButton(onClick = { setOn(t.optString("id"), true) }) { Text("Turn on") }
            }
        }
    }
    @Composable fun Cards(pad: PaddingValues) {
        if (list == null) { Text("Loading…", Modifier.padding(pad).padding(16.dp)); return }
        Column(Modifier.padding(pad).fillMaxSize().verticalScroll(androidx.compose.foundation.rememberScrollState()).padding(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            usable.forEach { t ->
                val id = t.optString("id")
                val open = chosen == id
                // Each tool in its own box: tap to open it right there; only one is open at a time.
                ElevatedCard(shape = RoundedCornerShape(16.dp), modifier = Modifier.fillMaxWidth()) {
                    Row(Modifier.fillMaxWidth().clickable(onClickLabel = if (open) "Close" else "Open") { chosen = if (open) null else id }.padding(start = 14.dp, top = 6.dp, bottom = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                        Icon(tileIcon(id), contentDescription = null, modifier = Modifier.size(24.dp))
                        Column(Modifier.weight(1f).padding(horizontal = 12.dp)) {
                            Text(t.optString("name"), style = MaterialTheme.typography.titleMedium)
                            if (!open) Text(t.optString("description"), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant, maxLines = 1, overflow = androidx.compose.ui.text.style.TextOverflow.Ellipsis)
                        }
                        Icon(if (open) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore, contentDescription = null)
                        ToolMenu(id)
                    }
                    if (open) Box(Modifier.fillMaxWidth().height(560.dp)) { Tool(id) { chosen = null } }
                }
            }
            if (usable.isEmpty()) Text(if (admin) "No tools are on yet." else "No tools are on. An admin switches them on.", color = MaterialTheme.colorScheme.onSurfaceVariant)
            MoreTools()
        }
    }
    if (!wide) {
        androidx.activity.compose.BackHandler(enabled = chosen != null) { chosen = null }
        Scaffold(topBar = {
            TopAppBar(title = { Text("Tools") }, navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } })
        }) { pad -> Cards(pad) }
        return
    }
    Row(Modifier.fillMaxSize()) {
        Scaffold(Modifier.width(260.dp).fillMaxHeight(), topBar = {
            TopAppBar(title = { Text("Tools") }, navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } })
        }) { pad ->
            Column(Modifier.padding(pad).padding(horizontal = 8.dp).verticalScroll(androidx.compose.foundation.rememberScrollState())) {
                usable.forEach { t ->
                    val id = t.optString("id")
                    androidx.compose.material3.NavigationDrawerItem(
                        label = { Text(t.optString("name")) },
                        icon = { Icon(tileIcon(id), contentDescription = null, modifier = Modifier.size(22.dp)) },
                        badge = { ToolMenu(id) },
                        selected = id == shown,
                        onClick = { managing = false; chosen = id },
                    )
                }
                if (usable.isEmpty() && list != null) Text("No tools are on.", Modifier.padding(12.dp), style = MaterialTheme.typography.bodySmall)
                if (admin && list.orEmpty().any { !it.optBoolean("enabled") && it.optString("id") in TOOL_IDS }) {
                    androidx.compose.material3.HorizontalDivider(Modifier.padding(vertical = 8.dp))
                    androidx.compose.material3.NavigationDrawerItem(label = { Text("More tools") }, selected = shown == null, onClick = { managing = true; chosen = null })
                }
            }
        }
        androidx.compose.material3.VerticalDivider()
        Box(Modifier.weight(1f).fillMaxHeight()) {
            val s = shown
            if (s != null) Tool(s, onBack)
            else Scaffold(topBar = { TopAppBar(title = { Text("More tools") }) }) { pad ->
                Column(Modifier.padding(pad).padding(16.dp)) {
                    if (usable.isEmpty() && !admin) Text("No tools are on. An admin switches them on.")
                    MoreTools()
                }
            }
        }
    }
}

/** Progress Tracker: numbers over time toward a goal. */
@Composable
fun ProgressDialog(prefs: Prefs) {
    Dialog(onDismissRequest = { Progress.open = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        ProgressScreen(prefs) { Progress.open = false }
    }
}

private fun num(v: Double) = if (v == Math.floor(v) && kotlin.math.abs(v) < 1e12) "%,d".format(v.toLong()) else "%,.2f".format(v)

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ProgressScreen(prefs: Prefs, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = { Api(prefs.serverUrl, prefs.token) }
    var list by remember { mutableStateOf<List<JSONObject>?>(null) }
    var canAdd by remember { mutableStateOf(false) }
    var adding by remember { mutableStateOf(false) }
    var entryFor by remember { mutableStateOf<JSONObject?>(null) }
    var showing by remember { mutableStateOf<String?>(null) }
    var away by remember { mutableStateOf<List<JSONObject>>(emptyList()) }
    suspend fun load() {
        runCatching {
            val o = api().call("GET", "/api/progress")
            list = o.arr("trackers").objs()
            canAdd = o.optBoolean("canAdd", true)
            away = runCatching { api().call("GET", "/api/progress?putAway=1").arr("trackers").objs() }.getOrDefault(emptyList())
        }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
    }
    fun act(method: String, path: String, body: JSONObject? = null) = scope.launch {
        runCatching { api().call(method, path, body) }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
        load()
    }
    LaunchedEffect(Unit) { load() }
    Scaffold(topBar = {
        TopAppBar(title = { Text(Access.name("progress")) }, navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } })
    }, floatingActionButton = {
        if (canAdd) ExtendedFloatingActionButton(onClick = { adding = true }, modifier = Modifier.pageFab()) {
            Icon(Icons.Filled.Add, contentDescription = null); Text("New tracker", Modifier.padding(start = 8.dp))
        }
    }) { pad ->
        val l = list
        if (l == null) { Text("Loading…", Modifier.padding(pad).padding(16.dp)); return@Scaffold }
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            if (l.isEmpty()) item { Text("No trackers yet. Track savings, reading minutes, practice: anything that's a number.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            items(l, key = { it.optString("id") }) { t ->
                val id = t.optString("id")
                val unit = t.optString("unit")
                fun withUnit(v: Double) = if (unit == "$") "$" + num(v) else (num(v) + if (unit.isNotEmpty()) " $unit" else "")
                val goal = t.optDouble("goal", 0.0)
                val entries = t.arr("entries").objs()
                ElevatedCard(shape = RoundedCornerShape(16.dp), modifier = Modifier.fillMaxWidth()) {
                    Column(Modifier.padding(12.dp).clickable { showing = if (showing == id) null else id }, verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Row(verticalAlignment = Alignment.CenterVertically) {
                            Column(Modifier.weight(1f)) {
                                Text(t.optString("title"), style = MaterialTheme.typography.titleMedium)
                                Text(listOfNotNull(if (t.optString("who").isNotEmpty()) "yours" else "the family's", if (t.optString("count") == "latest") "latest entry counts" else "entries add up")
                                    .joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                            Text(withUnit(t.optDouble("current", 0.0)) + if (goal > 0) " of " + withUnit(goal) else "", color = Accent2, fontWeight = FontWeight.SemiBold)
                        }
                        if (goal > 0) LinearProgressIndicator(progress = { (t.optDouble("percent", 0.0) / 100).toFloat().coerceIn(0f, 1f) }, modifier = Modifier.fillMaxWidth())
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            if (t.optBoolean("canEdit")) FilledTonalButton(onClick = { entryFor = t }) { Text("Add an entry") }
                            if (t.optBoolean("canDelete")) TextButton(onClick = { act("DELETE", "/api/progress/$id") }) { Text("Remove") }
                        }
                        if (showing == id) {
                            if (entries.isEmpty()) Text("No entries yet.", style = MaterialTheme.typography.bodySmall)
                            entries.withIndex().reversed().take(20).forEach { (i, e) ->
                                Row(verticalAlignment = Alignment.CenterVertically) {
                                    Text(e.optString("date") + " · " + withUnit(e.optDouble("value", 0.0)) + (e.optString("note").takeIf { it.isNotEmpty() }?.let { " · $it" } ?: ""), Modifier.weight(1f))
                                    if (t.optBoolean("canEdit")) IconButton(onClick = { act("DELETE", "/api/progress/$id/entries/$i") }) { Icon(Icons.Filled.Delete, "Remove this entry") }
                                }
                            }
                        }
                    }
                }
            }
            // Removed trackers are put away with their entries, and can be brought back.
            if (away.isNotEmpty()) item { Text("Put away", style = MaterialTheme.typography.titleMedium) }
            items(away, key = { "p" + it.optString("id") }) { t ->
                Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(t.optString("title"), style = MaterialTheme.typography.bodyLarge)
                        Text("${t.arr("entries").length()} entries", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    TextButton(onClick = { act("POST", "/api/progress/${t.optString("id")}/restore") }) { Text("Bring back") }
                }
            }
        }
    }
    entryFor?.let { t ->
        var value by remember { mutableStateOf("") }
        var note by remember { mutableStateOf("") }
        var date by remember { mutableStateOf("") }
        AlertDialog(
            onDismissRequest = { entryFor = null },
            title = { Text(t.optString("title")) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(value, { value = it.filter { c -> c.isDigit() || c == '.' || c == '-' } }, label = { Text("Number" + t.optString("unit").takeIf { it.isNotEmpty() }?.let { " ($it)" }.orEmpty()) }, singleLine = true)
                    OutlinedTextField(note, { note = it }, label = { Text("Note (optional)") }, singleLine = true)
                    OutlinedTextField(date, { date = it }, label = { Text("Day (YYYY-MM-DD, blank for today)") }, singleLine = true)
                }
            },
            confirmButton = {
                TextButton(enabled = value.toDoubleOrNull() != null, onClick = {
                    entryFor = null
                    act("POST", "/api/progress/${t.optString("id")}/entries", JSONObject().put("value", value.toDouble()).put("note", note.trim()).put("date", date.trim()))
                }) { Text("Add") }
            },
            dismissButton = { TextButton(onClick = { entryFor = null }) { Text("Cancel") } },
        )
    }
    if (adding) {
        var title by remember { mutableStateOf("") }
        var unit by remember { mutableStateOf("") }
        var goal by remember { mutableStateOf("") }
        var latest by remember { mutableStateOf(false) }
        var mine by remember { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { adding = false },
            title = { Text("New tracker") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    OutlinedTextField(title, { title = it }, label = { Text("What it tracks") }, singleLine = true)
                    OutlinedTextField(unit, { unit = it }, label = { Text("Unit (\$, minutes, kg…)") }, singleLine = true)
                    OutlinedTextField(goal, { goal = it.filter { c -> c.isDigit() || c == '.' } }, label = { Text("Goal (optional)") }, singleLine = true)
                    Row(verticalAlignment = Alignment.CenterVertically) { Switch(latest, { latest = it }, colors = accentSwitch()); Text("  The latest entry is where it stands") }
                    if (prefs.access != "dependent") Row(verticalAlignment = Alignment.CenterVertically) { Switch(mine, { mine = it }, colors = accentSwitch()); Text("  Just mine (not the family's)") }
                }
            },
            confirmButton = {
                TextButton(enabled = title.isNotBlank(), onClick = {
                    adding = false
                    act("POST", "/api/progress", JSONObject().put("title", title.trim()).put("unit", unit.trim()).put("goal", goal.toDoubleOrNull() ?: 0.0)
                        .put("count", if (latest) "latest" else "total").put("mine", mine))
                }) { Text("Add it") }
            },
            dismissButton = { TextButton(onClick = { adding = false }) { Text("Cancel") } },
        )
    }
}
