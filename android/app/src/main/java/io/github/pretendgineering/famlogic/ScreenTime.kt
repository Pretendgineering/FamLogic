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
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.FilledTonalButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Text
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
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject
import java.time.LocalDate

/**
 * Screen Time (a tool, for parents): how long each kids' tablet's apps were used, day by day for
 * the last 30 days, and its questions for more time, answered here with 15, 30 or 60 minutes or
 * no. The limits and bedtime themselves are set with the tablet, in Family display on the web.
 */
object ScreenTimeTool {
    var open by mutableStateOf(false)
    fun mayUse(prefs: Prefs) = prefs.role == "parent" || prefs.access == "admin"
}

@Composable
fun ScreenTimeDialog(prefs: Prefs) {
    Dialog(onDismissRequest = { ScreenTimeTool.open = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        ScreenTimeScreen(prefs) { ScreenTimeTool.open = false }
    }
}

/** 95 → "1 h 35 min"; 40 → "40 min". */
fun screenMinutes(n: Int): String = when {
    n >= 60 && n % 60 == 0 -> "${n / 60} h"
    n >= 60 -> "${n / 60} h ${n % 60} min"
    else -> "$n min"
}

private fun JSONArray?.objects(): List<JSONObject> = if (this == null) emptyList() else (0 until length()).map { getJSONObject(it) }

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun ScreenTimeScreen(prefs: Prefs, onBack: (() -> Unit)? = null) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    val api = { Api(prefs.serverUrl, prefs.token) }
    var data by remember { mutableStateOf<JSONObject?>(null) }
    var problem by remember { mutableStateOf("") }
    var people by remember { mutableStateOf<Map<String, String>>(emptyMap()) }
    suspend fun load() {
        runCatching { api().call("GET", "/api/launcher/screen-report") }
            .onSuccess { data = it; problem = "" }
            .onFailure { problem = it.message ?: "Couldn't load screen time" }
    }
    LaunchedEffect(Unit) {
        runCatching { api().members(0) }.onSuccess { r -> people = r.members.associate { it.id to it.name } }
        while (true) { load(); delay(30_000) }
    }
    fun answer(tablet: String, ask: String, minutes: Int) = scope.launch {
        runCatching { api().call("POST", "/api/launcher/$tablet/asks/$ask", JSONObject().put("minutes", minutes)) }
            .onSuccess { Toast.makeText(context, if (minutes > 0) "Gave $minutes more minutes" else "Said no", Toast.LENGTH_SHORT).show() }
            .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
        load()
    }
    val body: @Composable (PaddingValues) -> Unit = { pad ->
        val d = data
        LazyColumn(Modifier.fillMaxSize().padding(pad), contentPadding = PaddingValues(16.dp), verticalArrangement = Arrangement.spacedBy(12.dp)) {
            when {
                !ScreenTimeTool.mayUse(prefs) -> item { Text("Only parents see screen time.") }
                d == null -> item { Text(problem.ifEmpty { "Loading…" }, color = MaterialTheme.colorScheme.onSurfaceVariant) }
                d.optJSONArray("tablets").objects().isEmpty() -> item {
                    Text("No kids' tablets yet. Set a display to Kids' tablet in Family display on the web, and its time shows here.",
                        color = MaterialTheme.colorScheme.onSurfaceVariant)
                }
                else -> items(d.optJSONArray("tablets").objects(), key = { it.optString("id") }) { t ->
                    TabletCard(t, people) { ask, minutes -> answer(t.optString("id"), ask, minutes) }
                }
            }
        }
    }
    if (onBack == null) body(PaddingValues(0.dp))
    else Scaffold(topBar = {
        TopAppBar(title = { Text(Access.name("screentime")) }, navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } })
    }) { body(it) }
}

@Composable
private fun TabletCard(t: JSONObject, people: Map<String, String>, onAnswer: (String, Int) -> Unit) {
    val kids = (0 until (t.optJSONArray("forChildren")?.length() ?: 0)).mapNotNull { people[t.getJSONArray("forChildren").optString(it)] }
    val sc = t.optJSONObject("screen") ?: JSONObject()
    ElevatedCard(shape = RoundedCornerShape(16.dp), modifier = Modifier.fillMaxWidth()) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            Text(t.optString("name") + if (kids.isNotEmpty()) " · " + kids.joinToString(" and ") else "", fontWeight = FontWeight.SemiBold)
            val limits = mutableListOf(sc.optInt("dailyMinutes").let { if (it > 0) screenMinutes(it) + " a day" else "No daily limit" })
            sc.optJSONObject("school")?.let { limits += "school nights ${it.optString("from")}–${it.optString("to")}" }
            sc.optJSONObject("weekend")?.let { limits += "weekends ${it.optString("from")}–${it.optString("to")}" }
            Text(limits.joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            sc.optJSONArray("asks").objects().filter { it.optString("answer").isEmpty() }.forEach { a ->
                Text("Asks for more time" + a.optString("label").let { if (it.isNotEmpty()) " on $it" else "" } + ".")
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                    listOf(15, 30, 60).forEach { n -> FilledTonalButton(onClick = { onAnswer(a.optString("id"), n) }) { Text("$n min") } }
                    OutlinedButton(onClick = { onAnswer(a.optString("id"), 0) }) { Text("No") }
                }
            }
            val days = t.optJSONArray("days").objects()
            if (days.isEmpty()) Text("No time counted yet.", style = MaterialTheme.typography.bodySmall)
            days.forEach { day -> DayRow(day) }
        }
    }
}

@Composable
private fun DayRow(day: JSONObject) {
    var open by remember { mutableStateOf(false) }
    val label = if (day.optString("day") == LocalDate.now().toString()) "Today" else day.optString("day")
    Column {
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
            Text(label, Modifier.weight(1f), fontWeight = FontWeight.Medium)
            Text(screenMinutes(day.optInt("total")) + day.optInt("extra").let { if (it > 0) " (+$it min given)" else "" })
            IconButton(onClick = { open = !open }) { Icon(if (open) Icons.Filled.ExpandLess else Icons.Filled.ExpandMore, if (open) "Hide apps for $label" else "Show apps for $label") }
        }
        if (open) day.optJSONArray("apps").objects().forEach { a ->
            Row(Modifier.fillMaxWidth().padding(start = 12.dp, bottom = 2.dp)) {
                Text(a.optString("label"), Modifier.weight(1f), style = MaterialTheme.typography.bodySmall)
                Text(screenMinutes(a.optInt("minutes")), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
        }
    }
}
