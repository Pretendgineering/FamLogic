package io.github.pretendgineering.famlogic

import android.content.Intent
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.width
import androidx.compose.material3.AlertDialog
import androidx.compose.material3.Button
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableIntStateOf
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberCoroutineScope
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.unit.dp
import kotlinx.coroutines.launch
import org.json.JSONArray
import org.json.JSONObject

/**
 * Family, in the app: the people pages of the web console, for a family admin in Admin Mode.
 * Everyone grouped by role (one line about each role), inviting someone, a person's name and
 * access, a new sign-in link, and removing them. The server checks every step: it refuses
 * anyone who isn't a family admin in Admin Mode, and only the main admin changes who is an admin.
 */

internal val FAMILY_GROUPS = linkedMapOf(
    "admin" to ("Admins" to "Grown-ups who run the family's FamLogic: people, modules and settings. Admin Mode lets them manage children's things."),
    "parent" to ("Adults" to "Everything for themselves; others' personal things only when shared with them."),
    "grandparent" to ("Grandparents" to "The app for themselves, with bigger buttons if they like. No admin pages."),
    "older_child" to ("Older children" to "Sign in with a password. A parent sets what they can use."),
    "younger_child" to ("Younger children" to "Sign in with a join code from a parent. A parent sets what they can use."),
    "dependent" to ("Not using the app" to "Babies and others without an account: tagged and in profiles, but they don't sign in."),
)

internal val ACCESS_LABELS = mapOf(
    "admin" to "Admin", "parent" to "Parent", "grandparent" to "Grandparent",
    "older_child" to "Older child", "younger_child" to "Younger child", "dependent" to "Doesn't use the app",
)

/** The access someone can be given from the app (a display pairs itself; no one becomes one here). */
private val SETTABLE = listOf("admin", "parent", "grandparent", "older_child", "younger_child")

private data class AdminPerson(val id: String, val name: String, val emoji: String, val color: String, val access: String, val username: String)
private data class AdminInvite(val code: String, val name: String, val access: String, val link: String, val reset: Boolean)

/** Sorts people into the role groups, in [FAMILY_GROUPS] order; displays left out. */
internal fun <T> groupByAccess(people: List<T>, access: (T) -> String): List<Pair<String, List<T>>> =
    FAMILY_GROUPS.keys.mapNotNull { g -> people.filter { access(it) == g }.takeIf { it.isNotEmpty() }?.let { g to it } }

@Composable
internal fun FamilyAdminPage(prefs: Prefs, myId: String, onChanged: () -> Unit) {
    if (!AdminMode.on) {
        SettingsCard {
            Column(Modifier.fillMaxWidth().padding(16.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
                Text("Family", style = MaterialTheme.typography.titleMedium)
                Text("Switch on Admin Mode to invite people and change their access.",
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                Button(onClick = { AdminMode.on = true }) { Text("Switch on Admin Mode") }
            }
        }
        return
    }
    val api = remember(prefs.token) { Api(prefs.serverUrl, prefs.token) }
    val scope = rememberCoroutineScope()
    val context = LocalContext.current
    var reload by remember { mutableIntStateOf(0) }
    var people by remember { mutableStateOf<List<AdminPerson>?>(null) }
    var invites by remember { mutableStateOf<List<AdminInvite>>(emptyList()) }
    var error by remember { mutableStateOf<String?>(null) }
    var editing by remember { mutableStateOf<AdminPerson?>(null) }
    var inviting by remember { mutableStateOf(false) }
    var link by remember { mutableStateOf<Pair<String, String>?>(null) } // who, link

    LaunchedEffect(reload, AdminMode.on) {
        runCatching {
            val o = api.call("GET", "/api/admin/members")
            val arr = o.optJSONArray("members") ?: JSONArray()
            people = (0 until arr.length()).map { arr.getJSONObject(it) }
                .filter { it.optString("access") != "display" }
                .map { AdminPerson(it.optString("id"), it.optString("name"), it.optString("emoji"), it.optString("color"), it.optString("access", "parent"), it.optString("username")) }
            val inv = api.callArray("GET", "/api/admin/invites")
            invites = (0 until inv.length()).map { inv.getJSONObject(it) }.map {
                AdminInvite(it.optString("code"), it.optString("name"), it.optString("access"), it.optString("link"), it.optString("memberId").isNotEmpty())
            }
            error = null
        }.onFailure { error = it.message ?: "Couldn't load the family" }
    }

    fun act(block: suspend () -> Unit) = scope.launch {
        runCatching { block() }.onSuccess { reload++; onChanged() }.onFailure { error = it.message ?: "That didn't work" }
    }

    error?.let { e ->
        SettingsCard { Text(e, Modifier.padding(16.dp), color = MaterialTheme.colorScheme.error) }
    }
    SettingsCard {
        Row(Modifier.fillMaxWidth().padding(16.dp), verticalAlignment = Alignment.CenterVertically) {
            Text("People", Modifier.weight(1f), style = MaterialTheme.typography.titleMedium)
            Button(onClick = { inviting = true }) { Text("Invite someone") }
        }
    }
    val list = people
    if (list == null) {
        if (error == null) Text("Loading…", Modifier.padding(16.dp))
    } else {
        groupByAccess(list) { it.access }.forEach { (g, members) ->
            val (title, blurb) = FAMILY_GROUPS.getValue(g)
            SettingsCard(title) {
                Text(blurb, Modifier.padding(horizontal = 16.dp).padding(bottom = 4.dp),
                    style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                members.forEachIndexed { i, p ->
                    if (i > 0) HorizontalDivider(Modifier.padding(start = 64.dp))
                    Row(
                        Modifier.fillMaxWidth().clickable(role = Role.Button, onClickLabel = "Manage ${p.name}") { editing = p }
                            .padding(horizontal = 16.dp, vertical = 10.dp),
                        verticalAlignment = Alignment.CenterVertically,
                    ) {
                        Avatar(p.name, p.emoji, p.color, 36)
                        Spacer(Modifier.width(12.dp))
                        Column(Modifier.weight(1f)) {
                            Text(p.name + if (p.id == myId) " (you)" else "")
                            if (p.username.isNotEmpty()) Text(p.username, style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        }
                    }
                }
            }
        }
    }
    if (invites.isNotEmpty()) {
        SettingsCard("Waiting to join") {
            invites.forEach { inv ->
                Row(Modifier.fillMaxWidth().padding(horizontal = 16.dp, vertical = 8.dp), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(inv.name.ifEmpty { "Anyone with the link" })
                        Text(if (inv.reset) "New sign-in link" else ACCESS_LABELS[inv.access.ifEmpty { "parent" }].orEmpty(),
                            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    TextButton(onClick = { link = inv.name.ifEmpty { "Invite" } to inv.link }) { Text("Link") }
                    TextButton(onClick = { act { api.call("DELETE", "/api/admin/invites/${inv.code}") } }) { Text("Cancel") }
                }
            }
        }
    }

    if (inviting) InviteDialog(onDismiss = { inviting = false }) { name, access ->
        inviting = false
        act {
            val o = api.call("POST", "/api/admin/invites", JSONObject().put("name", name).put("access", access))
            link = name to o.optString("link")
        }
    }
    editing?.let { p ->
        PersonDialog(
            p, isMe = p.id == myId, onDismiss = { editing = null },
            onRename = { n -> editing = null; act { api.call("POST", "/api/admin/members/${p.id}/update", JSONObject().put("name", n)) } },
            onAccess = { a -> editing = null; act { api.call("PUT", "/api/admin/members/${p.id}/role", JSONObject().put("role", a)) } },
            onNewLink = {
                editing = null
                act { link = p.name to api.call("POST", "/api/admin/members/${p.id}/reset").optString("link") }
            },
            onRemove = { editing = null; act { api.call("DELETE", "/api/admin/members/${p.id}") } },
        )
    }
    link?.let { (who, url) ->
        AlertDialog(
            onDismissRequest = { link = null },
            title = { Text("Link for $who") },
            text = { Text("$url\n\nIt works once, and runs out after a while.") },
            confirmButton = {
                Button(onClick = {
                    context.startActivity(Intent.createChooser(Intent(Intent.ACTION_SEND).setType("text/plain").putExtra(Intent.EXTRA_TEXT, url), "Send the link"))
                }) { Text("Share") }
            },
            dismissButton = { TextButton(onClick = { link = null }) { Text("Done") } },
        )
    }
}

@Composable
private fun InviteDialog(onDismiss: () -> Unit, onInvite: (String, String) -> Unit) {
    var name by remember { mutableStateOf("") }
    var access by remember { mutableStateOf("parent") }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text("Invite someone") },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(name, { name = it.take(40) }, label = { Text("Name") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                OptionPicker("Access", SETTABLE.filter { it != "admin" }, access, { access = it }) { ACCESS_LABELS[it].orEmpty() }
            }
        },
        confirmButton = { Button(onClick = { onInvite(name.trim(), access) }, enabled = name.isNotBlank()) { Text("Make a link") } },
        dismissButton = { TextButton(onClick = onDismiss) { Text("Cancel") } },
    )
}

@Composable
private fun PersonDialog(
    p: AdminPerson, isMe: Boolean, onDismiss: () -> Unit,
    onRename: (String) -> Unit, onAccess: (String) -> Unit, onNewLink: () -> Unit, onRemove: () -> Unit,
) {
    var name by remember { mutableStateOf(p.name) }
    var access by remember { mutableStateOf(p.access) }
    var confirmRemove by remember { mutableStateOf(false) }
    if (confirmRemove) {
        AlertDialog(
            onDismissRequest = { confirmRemove = false },
            title = { Text("Remove ${p.name}?") },
            text = { Text("They leave the family and are signed out on every device.") },
            confirmButton = { Button(onClick = onRemove) { Text("Remove") } },
            dismissButton = { TextButton(onClick = { confirmRemove = false }) { Text("Keep") } },
        )
        return
    }
    AlertDialog(
        onDismissRequest = onDismiss,
        title = { Text(p.name) },
        text = {
            Column(verticalArrangement = Arrangement.spacedBy(10.dp)) {
                OutlinedTextField(name, { name = it.take(40) }, label = { Text("Name") }, singleLine = true, modifier = Modifier.fillMaxWidth())
                if (name.trim() != p.name && name.isNotBlank()) OutlinedButton(onClick = { onRename(name.trim()) }) { Text("Save the name") }
                if (p.access != "dependent" && !isMe) {
                    OptionPicker("Access", SETTABLE, access, { access = it }) { ACCESS_LABELS[it].orEmpty() }
                    if (access != p.access) OutlinedButton(onClick = { onAccess(access) }) { Text("Change to ${ACCESS_LABELS[access]}") }
                }
                if (p.access != "dependent") OutlinedButton(onClick = onNewLink, modifier = Modifier.fillMaxWidth()) {
                    Text(if (p.access == "younger_child") "New join code" else "New sign-in link")
                }
                if (!isMe) OutlinedButton(onClick = { confirmRemove = true }, modifier = Modifier.fillMaxWidth()) {
                    Text("Remove from the family", color = MaterialTheme.colorScheme.error)
                }
            }
        },
        confirmButton = { TextButton(onClick = onDismiss) { Text("Close") } },
    )
}
