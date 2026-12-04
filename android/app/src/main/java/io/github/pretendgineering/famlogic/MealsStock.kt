package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material.icons.filled.KeyboardArrowDown
import androidx.compose.material.icons.filled.KeyboardArrowUp
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.FilledTonalIconButton
import androidx.compose.material3.FilterChip
import androidx.compose.material3.Icon
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.Color
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/*
 * Meals' "On hand": the family's food and household stock, a short list per
 * category on a phone. Tap a thing for its health facts (from Open Food Facts, by
 * barcode) and what it has cost over time; − and + change how many.
 */

data class StockPrice(val date: String, val cost: Double, val store: String)
data class StockItem(
    val id: String, val name: String, val brand: String, val category: String, val qty: Double, val unit: String,
    val added: String, val barcode: String, val health: JSONObject?, val prices: List<StockPrice>,
)
data class Stock(val items: List<StockItem>, val categories: List<String>, val canEdit: Boolean)

private fun stockItem(o: JSONObject): StockItem {
    val p = o.optJSONArray("prices") ?: JSONArray()
    return StockItem(
        o.optString("id"), o.optString("name"), o.optString("brand"), o.optString("category", "Other"), o.optDouble("qty", 0.0), o.optString("unit"),
        o.optString("added"), o.optString("barcode"), o.optJSONObject("health"),
        (0 until p.length()).map { p.getJSONObject(it).let { x -> StockPrice(x.optString("date"), x.optDouble("cost", 0.0), x.optString("store")) } },
    )
}

suspend fun Api.stock(): Stock {
    val o = call("GET", "/api/pantry")
    val a = o.optJSONArray("items") ?: JSONArray()
    val c = o.optJSONArray("categories") ?: JSONArray()
    return Stock((0 until a.length()).map { stockItem(a.getJSONObject(it)) }, (0 until c.length()).map { c.getString(it) }, o.optBoolean("canEdit"))
}

private fun qtyText(q: Double) = if (q == Math.floor(q)) q.toLong().toString() else "%.1f".format(q)

/** The Nutri-Score letter in its usual color. */
@Composable
private fun NutriBadge(score: String) {
    if (score.isEmpty()) return
    val bg = when (score.lowercase()) {
        "a" -> Color(0xFF038141); "b" -> Color(0xFF85BB2F); "c" -> Color(0xFFFECB02); "d" -> Color(0xFFEE8100); else -> Color(0xFFE63E11)
    }
    Box(Modifier.size(24.dp).background(bg, RoundedCornerShape(6.dp)), contentAlignment = Alignment.Center) {
        Text(score.uppercase(), color = if (score.lowercase() == "c") Color.Black else Color.White, fontWeight = FontWeight.Bold, style = MaterialTheme.typography.labelMedium)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MealBookStockList(prefs: Prefs) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var data by remember { mutableStateOf<Stock?>(null) }
    var closed by remember { mutableStateOf(setOf<String>()) }
    var open by remember { mutableStateOf<StockItem?>(null) }
    var adding by remember { mutableStateOf(false) }
    val api = { Api(prefs.serverUrl, prefs.token) }
    suspend fun load() { runCatching { data = api().stock() }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() } }
    fun change(path: String, method: String, body: JSONObject?) = scope.launch {
        runCatching { api().call(method, path, body) }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
        load()
    }
    LaunchedEffect(Unit) { load() }
    val d = data ?: run { Text("Loading…", Modifier.padding(16.dp)); return }
    Box(Modifier.fillMaxSize()) {
        val groups = d.items.groupBy { it.category }
        val order = d.categories.filter { it in groups } + groups.keys.filter { it !in d.categories }
        LazyColumn(contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            if (d.items.isEmpty()) item { Text("Nothing listed yet. Add what's in the fridge and cupboards, or scan a barcode number.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            order.forEach { cat ->
                val list = groups[cat].orEmpty()
                val shut = cat in closed
                item(key = "h-$cat") {
                    Row(Modifier.fillMaxWidth().clickable { closed = if (shut) closed - cat else closed + cat }.padding(vertical = 6.dp), verticalAlignment = Alignment.CenterVertically) {
                        Text(cat, Modifier.weight(1f), style = MaterialTheme.typography.titleMedium, color = MaterialTheme.colorScheme.primary)
                        Text("${list.size}", color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Icon(if (shut) Icons.Filled.KeyboardArrowDown else Icons.Filled.KeyboardArrowUp, if (shut) "Show" else "Hide")
                    }
                }
                if (!shut) items(list, key = { it.id }) { it ->
                    ElevatedCard(shape = RoundedCornerShape(18.dp), modifier = Modifier.fillMaxWidth().clickable { open = it }) {
                        Row(Modifier.padding(12.dp), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(10.dp)) {
                            NutriBadge(it.health?.optString("nutriScore").orEmpty())
                            Column(Modifier.weight(1f)) {
                                Text(it.name, style = MaterialTheme.typography.bodyLarge, color = if (it.qty <= 0) MaterialTheme.colorScheme.outline else MaterialTheme.colorScheme.onSurface)
                                val sub = listOf(it.brand, if (it.qty <= 0) "Run out" else "").filter { s -> s.isNotEmpty() }.joinToString(" · ")
                                if (sub.isNotEmpty()) Text(sub, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                            }
                            if (d.canEdit) FilledTonalIconButton(onClick = { change("/api/pantry/${it.id}", "PUT", JSONObject().put("qty", maxOf(0.0, it.qty - 1))) }, Modifier.size(36.dp)) { Text("−") }
                            Text(qtyText(it.qty) + if (it.unit.isNotEmpty()) " ${it.unit}" else "", style = MaterialTheme.typography.titleMedium)
                            if (d.canEdit) FilledTonalIconButton(onClick = { change("/api/pantry/${it.id}", "PUT", JSONObject().put("qty", it.qty + 1)) }, Modifier.size(36.dp)) { Text("+") }
                        }
                    }
                }
            }
        }
        if (d.canEdit) ExtendedFloatingActionButton(onClick = { adding = true }, modifier = Modifier.align(Alignment.BottomEnd).padding(start = 16.dp, end = 16.dp, bottom = 8.dp)) {
            Icon(Icons.Filled.Add, contentDescription = null); Text("Add", Modifier.padding(start = 8.dp))
        }
    }
    open?.let { it ->
        var cost by remember(it.id) { mutableStateOf("") }
        var shop by remember(it.id) { mutableStateOf(it.prices.lastOrNull()?.store.orEmpty()) }
        AlertDialog(
            onDismissRequest = { open = null },
            title = { Text(it.name) },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(6.dp)) {
                    val h = it.health
                    if (it.brand.isNotEmpty()) Text(it.brand, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    Text("In since ${it.added} · ${it.category}", style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    if (h != null) {
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                            NutriBadge(h.optString("nutriScore"))
                            if (h.optInt("nova") > 0) Text("Processing ${h.optInt("nova")} of 4", style = MaterialTheme.typography.bodySmall)
                        }
                        val facts = listOf("kcal" to "kcal", "sugar" to "g sugar", "salt" to "g salt", "fat" to "g fat", "protein" to "g protein")
                            .filter { (k, _) -> h.optDouble(k, 0.0) > 0 }.joinToString(" · ") { (k, u) -> "%.1f %s".format(h.optDouble(k), u).replace(".0 ", " ") }
                        if (facts.isNotEmpty()) Text("Per 100 g: $facts", style = MaterialTheme.typography.bodySmall)
                    }
                    if (it.prices.isNotEmpty()) {
                        Text("What it cost", style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(top = 6.dp))
                        val max = it.prices.maxOf { p -> p.cost }.coerceAtLeast(0.01)
                        it.prices.takeLast(6).reversed().forEach { p ->
                            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                                Text(p.date.drop(5), Modifier.padding(end = 2.dp), style = MaterialTheme.typography.bodySmall)
                                Box(Modifier.weight(1f)) { Box(Modifier.fillMaxWidth((p.cost / max).toFloat().coerceIn(0.05f, 1f)).height(8.dp).background(Accent2, RoundedCornerShape(4.dp))) }
                                Text("%.2f".format(p.cost) + if (p.store.isNotEmpty()) " · ${p.store}" else "", style = MaterialTheme.typography.bodySmall)
                            }
                        }
                    }
                    if (d.canEdit) {
                        Text("Bought again", style = MaterialTheme.typography.titleSmall, modifier = Modifier.padding(top = 6.dp))
                        Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                            OutlinedTextField(cost, { cost = it.filter { c -> c.isDigit() || c == '.' }.take(8) }, label = { Text("Cost") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.weight(1f))
                            OutlinedTextField(shop, { shop = it.take(40) }, label = { Text("Shop") }, singleLine = true, modifier = Modifier.weight(1f))
                        }
                    }
                }
            },
            confirmButton = {
                if (d.canEdit) TextButton(onClick = {
                    open = null
                    val b = JSONObject().put("qty", it.qty + 1)
                    cost.toDoubleOrNull()?.let { c -> b.put("cost", c).put("store", shop.trim()) }
                    change("/api/pantry/${it.id}", "PUT", b)
                }) { Text("Bought again") } else TextButton(onClick = { open = null }) { Text("Close") }
            },
            dismissButton = {
                if (d.canEdit) TextButton(onClick = { open = null; change("/api/pantry/${it.id}", "DELETE", null) }) { Text("Remove") }
            },
        )
    }
    if (adding) {
        var name by remember { mutableStateOf("") }
        var brand by remember { mutableStateOf("") }
        var cat by remember { mutableStateOf("Cupboard") }
        var code by remember { mutableStateOf("") }
        var cost by remember { mutableStateOf("") }
        var health by remember { mutableStateOf<JSONObject?>(null) }
        var looking by remember { mutableStateOf(false) }
        AlertDialog(
            onDismissRequest = { adding = false },
            title = { Text("Add to the pantry") },
            text = {
                Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                    Row(horizontalArrangement = Arrangement.spacedBy(8.dp), verticalAlignment = Alignment.CenterVertically) {
                        OutlinedTextField(code, { code = it.filter { c -> c.isDigit() }.take(14) }, label = { Text("Barcode number") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number), modifier = Modifier.weight(1f))
                        TextButton(enabled = code.length >= 6 && !looking, onClick = {
                            looking = true
                            scope.launch {
                                runCatching { api().call("GET", "/api/pantry/lookup?barcode=$code") }
                                    .onSuccess { o ->
                                        if (o.optString("name").isNotEmpty()) name = o.optString("name")
                                        brand = o.optString("brand"); health = o.optJSONObject("health")
                                        o.optString("category").takeIf { it.isNotEmpty() }?.let { cat = it }
                                    }
                                    .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                                looking = false
                            }
                        }) { Text(if (looking) "Looking…" else "Look up") }
                    }
                    OutlinedTextField(name, { name = it.take(80) }, label = { Text("What is it") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                    if (brand.isNotEmpty()) Text(brand, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    FlowRow(horizontalArrangement = Arrangement.spacedBy(6.dp)) {
                        d.categories.forEach { c -> FilterChip(selected = cat == c, onClick = { cat = c }, label = { Text(c) }) }
                    }
                    OutlinedTextField(cost, { cost = it.filter { c -> c.isDigit() || c == '.' }.take(8) }, label = { Text("Cost (optional)") }, singleLine = true, keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal), modifier = Modifier.fillMaxWidth())
                }
            },
            confirmButton = {
                TextButton(enabled = name.isNotBlank(), onClick = {
                    adding = false
                    val b = JSONObject().put("name", name.trim()).put("category", cat)
                    if (brand.isNotEmpty()) b.put("brand", brand)
                    if (code.isNotEmpty()) b.put("barcode", code)
                    health?.let { b.put("health", it) }
                    cost.toDoubleOrNull()?.let { b.put("cost", it) }
                    change("/api/pantry", "POST", b)
                }) { Text("Add") }
            },
            dismissButton = { TextButton(onClick = { adding = false }) { Text("Cancel") } },
        )
    }
}
