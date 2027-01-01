package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.material3.FilterChip
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.text.KeyboardOptions
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material.icons.filled.Add
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Checkbox
import androidx.compose.material3.ElevatedCard
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.ExtendedFloatingActionButton
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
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
import androidx.compose.ui.text.input.KeyboardType
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.net.URLEncoder

/**
 * Bills, the first part of Budget: the same bills as the console (one line each in the vault's
 * Budget/Bills.md), with the same rules, which the server enforces: grown-ups only, anyone grown-up
 * adds, changes or ticks one paid for the month, and only whoever added it (or an admin in Admin
 * Mode) deletes it. The rest of Budget (spending, debt, receipts) is still to come.
 */
data class Bill(
    val id: String, val name: String, val amount: String, val day: Int,
    val paid: Boolean, val nextDue: String, val status: String, val canDelete: Boolean,
)

data class BillsData(
    val bills: List<Bill>, val monthly: String, val note: String,
    val whose: String = "family", val canWrite: Boolean = true, val canFamily: Boolean = true, val canOwn: Boolean = false,
)

/**
 * Bills are on the Budget tile while Budget is being built: the family's for grown-ups, and
 * everyone's own (a teen keeps theirs; an older child looks at theirs). The server checks too.
 */
fun billsForMe(prefs: Prefs, features: Collection<String>): Boolean =
    "soon:ledger" in features && !Access.isDisplay && prefs.access != "dependent" && (Access.isChild || Access.can("ledger")) && Access.level("ledger") != "off"

object Bills {
    var open by mutableStateOf(false)
    /** Whose bills are showing: "family" or "me" (a child has only their own). */
    var whose by mutableStateOf("family")
    fun q(): String = if (whose == "me") "?whose=me" else ""
    var data by mutableStateOf<BillsData?>(null)
    var error by mutableStateOf<String?>(null)

    fun parse(o: JSONObject): BillsData {
        val arr = o.optJSONArray("bills")
        val bills = (0 until (arr?.length() ?: 0)).map { i ->
            val b = arr!!.getJSONObject(i)
            Bill(
                b.optString("id"), b.optString("name"), b.optString("amount"), b.optInt("day", 1),
                b.optBoolean("paid"), b.optString("nextDue"), b.optString("status"), b.optBoolean("canDelete"),
            )
        }
        return BillsData(bills, o.optString("monthly", "0.00"), o.optString("note", "Budget/Bills.md"),
            o.optString("whose", "family"), o.optBoolean("canWrite", true), o.optBoolean("canFamily", true), o.optBoolean("canOwn"))
    }

    suspend fun refresh(prefs: Prefs) {
        runCatching { Api(prefs.serverUrl, prefs.token).call("GET", "/api/budget/bills" + q()) }
            .onSuccess { data = parse(it); error = null }
            .onFailure { error = it.message ?: "Couldn't load the bills" }
    }

    /** Sends a change and shows the bills as the server has them after it. */
    suspend fun send(prefs: Prefs, method: String, path: String, body: JSONObject?): String? =
        runCatching { Api(prefs.serverUrl, prefs.token).call(method, path + q(), body) }
            .fold({ data = parse(it); null }, { it.message ?: "Couldn't save" })
}

@Composable
fun BillsDialog(prefs: Prefs) {
    Dialog(onDismissRequest = { Bills.open = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        BillsScreen(prefs) { Bills.open = false }
    }
}

private fun enc(s: String): String = URLEncoder.encode(s, "UTF-8")

private fun statusText(b: Bill): String = when (b.status) {
    "paid" -> "Paid this month · next due ${b.nextDue}"
    "overdue" -> "Overdue since ${b.nextDue}"
    "soon" -> "Due soon: ${b.nextDue}"
    else -> "Due ${b.nextDue}"
}

@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BillsScreen(prefs: Prefs, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    LaunchedEffect(Bills.whose) {
        if (Access.isChild) Bills.whose = "me" // a child has only their own
        Bills.data = null
        Bills.refresh(prefs)
    }
    val d = Bills.data
    var editing by remember { mutableStateOf<Bill?>(null) }
    var adding by remember { mutableStateOf(false) }
    var deleting by remember { mutableStateOf<Bill?>(null) }
    val say = { msg: String? -> if (msg != null) Toast.makeText(context, msg, Toast.LENGTH_LONG).show() }
    Scaffold(
        topBar = {
            TopAppBar(title = { Text(if (Bills.whose == "me") "My bills" else "Bills") }, navigationIcon = { IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, "Back") } })
        },
        floatingActionButton = {
            if (d != null && d.canWrite) ExtendedFloatingActionButton(onClick = { adding = true }, icon = { Icon(Icons.Filled.Add, null) }, text = { Text("Add a bill") }, modifier = Modifier.pageFab())
        },
    ) { pad ->
        if (d == null) {
            Text(Bills.error ?: "Loading…", Modifier.padding(pad).padding(16.dp))
            return@Scaffold
        }
        LazyColumn(Modifier.padding(pad).fillMaxSize(), contentPadding = PaddingValues(16.dp, 8.dp, 16.dp, 96.dp), verticalArrangement = Arrangement.spacedBy(10.dp)) {
            if (d.canFamily && d.canOwn) item {
                Row(horizontalArrangement = Arrangement.spacedBy(8.dp)) {
                    FilterChip(selected = Bills.whose == "family", onClick = { Bills.whose = "family" }, label = { Text("The family's") })
                    FilterChip(selected = Bills.whose == "me", onClick = { Bills.whose = "me" }, label = { Text("My own") })
                }
            }
            item {
                Text("\$${d.monthly} a month", style = MaterialTheme.typography.headlineSmall)
                Text("What goes out each month. " + (if (d.canWrite) "Tick a bill when it's paid; it's ready again next month. " else "A parent keeps these up to date. ") +
                    "Kept in the notes vault (${d.note}); " + (if (Bills.whose == "me") "only you see it. " else "only grown-ups see it. ") + "The rest of Budget is still to come.",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
            }
            if (d.bills.isEmpty()) item { Text("No bills yet.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            items(d.bills, key = { it.id }) { b ->
                ElevatedCard(onClick = { if (d.canWrite) editing = b }, shape = RoundedCornerShape(18.dp), modifier = Modifier.fillMaxWidth()) {
                    Row(Modifier.padding(start = 4.dp, end = 14.dp, top = 8.dp, bottom = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                        Checkbox(checked = b.paid, enabled = d.canWrite, onCheckedChange = { on ->
                            scope.launch { say(Bills.send(prefs, "PATCH", "/api/budget/bills/" + enc(b.id), JSONObject().put("paid", on))) }
                        })
                        Column(Modifier.weight(1f)) {
                            Text(b.name, style = MaterialTheme.typography.titleMedium)
                            Text(statusText(b), style = MaterialTheme.typography.bodySmall,
                                color = if (b.status == "overdue") MaterialTheme.colorScheme.error else MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                        Text("\$${b.amount}", style = MaterialTheme.typography.titleMedium)
                    }
                }
            }
        }
    }
    if (adding || editing != null) {
        val b = editing
        BillEditor(b, onDismiss = { adding = false; editing = null }, onDelete = if (b?.canDelete == true) ({ deleting = b; editing = null }) else null) { name, amount, day ->
            val body = JSONObject().put("name", name).put("amount", amount).put("day", day)
            scope.launch {
                val err = if (b == null) Bills.send(prefs, "POST", "/api/budget/bills", body)
                else Bills.send(prefs, "PATCH", "/api/budget/bills/" + enc(b.id), body)
                say(err)
                if (err == null) { adding = false; editing = null }
            }
        }
    }
    deleting?.let { b ->
        AlertDialog(
            onDismissRequest = { deleting = null },
            title = { Text("Delete ${b.name}?") },
            text = { Text(if (Bills.whose == "me") "It's taken out of your bills." else "It's taken out of the bills note for everyone.") },
            confirmButton = { TextButton(onClick = { deleting = null; scope.launch { say(Bills.send(prefs, "DELETE", "/api/budget/bills/" + enc(b.id), null)) } }) { Text("Delete") } },
            dismissButton = { TextButton(onClick = { deleting = null }) { Text("Cancel") } },
        )
    }
}

/** Adding a bill (bill = null) or changing one: its name, amount and the day of the month it's due. */
@Composable
private fun BillEditor(bill: Bill?, onDismiss: () -> Unit, onDelete: (() -> Unit)?, onSave: (String, String, Int) -> Unit) {
    var name by remember { mutableStateOf(bill?.name ?: "") }
    var amount by remember { mutableStateOf(bill?.amount ?: "") }
    var day by remember { mutableStateOf(bill?.day?.toString() ?: "") }
    val dayN = day.toIntOrNull()
    val ok = name.isNotBlank() && amount.isNotBlank() && dayN != null && dayN in 1..31
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(if (bill == null) "Add a bill" else "Change ${bill.name}") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(8.dp)) {
                OutlinedTextField(name, { name = it.take(80) }, label = { Text("Name") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OutlinedTextField(amount, { amount = it.take(14) }, label = { Text("Amount (\$)") }, singleLine = true, modifier = Modifier.fillMaxWidth(),
                    keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Decimal))
                OutlinedTextField(day, { day = it.filter(Char::isDigit).take(2) }, label = { Text("Day of the month it's due (1 to 31)") }, singleLine = true,
                    modifier = Modifier.fillMaxWidth(), keyboardOptions = KeyboardOptions(keyboardType = KeyboardType.Number),
                    supportingText = { Text("In shorter months, a day past the end means the last day.") })
                if (onDelete != null) TextButton(onClick = onDelete) { Text("Delete this bill", color = MaterialTheme.colorScheme.error) }
            }
        },
        confirmButton = { TextButton(enabled = ok, onClick = { onSave(name.trim(), amount.trim(), dayN ?: 1) }) { Text(if (bill == null) "Add" else "Save") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}
