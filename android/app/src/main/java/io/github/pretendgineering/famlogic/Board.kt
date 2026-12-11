package io.github.pretendgineering.famlogic

import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.automirrored.filled.ArrowBack
import androidx.compose.material3.Button
import androidx.compose.material3.Card
import androidx.compose.material3.ExperimentalMaterial3Api
import androidx.compose.material3.HorizontalDivider
import androidx.compose.material3.Icon
import androidx.compose.material3.IconButton
import androidx.compose.material3.MaterialTheme
import androidx.compose.material3.OutlinedButton
import androidx.compose.material3.OutlinedTextField
import androidx.compose.material3.Scaffold
import androidx.compose.material3.Switch
import androidx.compose.material3.Text
import androidx.compose.material3.TextButton
import androidx.compose.material3.TopAppBar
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
import androidx.compose.ui.text.style.TextOverflow
import androidx.compose.ui.unit.Dp
import androidx.compose.ui.unit.dp
import androidx.compose.ui.window.Dialog
import androidx.compose.ui.window.DialogProperties
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.json.JSONObject
import java.text.DateFormat
import java.util.Date

/** Bulletin Board: opened from its tile or a notification. */
object Board {
    var open by mutableStateOf(false)
    /** The board to open: a group's id, or "family" for Everyone's. */
    var board by mutableStateOf("family")
}

/** One announcement on the board. */
data class BoardPost(val id: String, val text: String, val by: String, val byName: String, val time: Long, val circle: String, val notify: Boolean) {
    companion object {
        fun from(o: JSONObject) = BoardPost(o.optString("id"), o.optString("text"), o.optString("by"), o.optString("byName"),
            o.optLong("time"), o.optString("circle"), o.optBoolean("notify"))
    }
}

/** What GET /api/board answers. */
data class BoardData(
    val posts: List<BoardPost>, val taken: List<BoardPost>, val canPost: Boolean, val groups: List<Pair<String, String>>, val groupNames: Map<String, String>,
    /** The group boards this person can read (a tile can be set to one); the board shown: (id, name). */
    val boards: List<Pair<String, String>> = emptyList(), val board: Pair<String, String>? = null,
) {

    companion object {
        fun from(o: JSONObject): BoardData {
            fun posts(key: String) = o.optJSONArray(key)?.let { a -> (0 until a.length()).map { BoardPost.from(a.getJSONObject(it)) } } ?: emptyList()
            val groups = o.optJSONArray("groups")?.let { a -> (0 until a.length()).map { a.getJSONObject(it).let { g -> g.optString("id") to g.optString("name") } } } ?: emptyList()
            val names = o.optJSONObject("groupNames")?.let { n -> n.keys().asSequence().associateWith { n.optString(it) } } ?: emptyMap()
            val boards = o.optJSONArray("boards")?.let { a -> (0 until a.length()).map { a.getJSONObject(it).let { g -> g.optString("id") to g.optString("name") } } } ?: emptyList()
            val board = o.optJSONObject("board")?.let { it.optString("id") to it.optString("name") }
            return BoardData(posts("posts"), posts("taken"), o.optBoolean("canPost"), groups, names, boards, board)
        }
    }
}

/** Loads the board; an older server (no board yet) answers with its one sticky note. */
suspend fun loadBoard(prefs: Prefs, board: String): BoardData {
    val api = Api(prefs.serverUrl, prefs.token)
    return runCatching { BoardData.from(api.call("GET", "/api/board?board=" + android.net.Uri.encode(board))) }.getOrElse {
        if (it is java.io.IOException && board != "family" && it.message.orEmpty().contains("isn't one of yours")) throw it
        val n = api.call("GET", "/api/fridge")
        val text = n.optString("text")
        BoardData(if (text.isEmpty()) emptyList() else listOf(BoardPost("", text, "", n.optString("by"), n.optLong("time"), "", false)),
            emptyList(), false, emptyList(), emptyMap())
    }
}

/** The home tile: the newest few posts, in the theme's colours. Tapping opens the board. */
@Composable
fun BoardTile(prefs: Prefs, height: Dp, wide: Int, tall: Int, big: Boolean, board: String) {
    var data by remember(board) { mutableStateOf<BoardData?>(null) }
    var gone by remember(board) { mutableStateOf(false) }
    LaunchedEffect(Board.open, board) {
        while (true) {
            runCatching { loadBoard(prefs, board) }.onSuccess { data = it; gone = false }.onFailure { gone = board != "family" && it.message.orEmpty().contains("isn't one of yours") }
            delay(60_000)
        }
    }
    val d = data
    val shown = d?.posts?.take(if (tall >= 2) 3 else 1) ?: emptyList()
    Column(
        Modifier.fillMaxSize().background(MaterialTheme.colorScheme.secondaryContainer).clickable(onClickLabel = "Open Bulletin Board") { Board.board = board; Board.open = true }.padding(14.dp),
        verticalArrangement = Arrangement.spacedBy(6.dp),
    ) {
        val title = d?.board?.takeIf { it.first != "family" }?.second?.let { "📌 $it" } ?: "📌 Bulletin Board"
        if (tall >= 2 || wide >= 3) Text(title, color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.8f), style = MaterialTheme.typography.labelLarge)
        when {
            gone -> Text("This group's board isn't yours any more. Arrange Home to change the tile.", Modifier.weight(1f),
                color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.7f), style = MaterialTheme.typography.bodyMedium)
            d == null -> Text("…", color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.7f))
            shown.isEmpty() -> Text(if (d.canPost) "Nothing posted. Tap to post." else "Nothing posted right now.",
                Modifier.weight(1f), color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.7f), style = MaterialTheme.typography.bodyLarge)
            else -> shown.forEachIndexed { i, p ->
                if (i > 0) HorizontalDivider(color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.2f))
                Text(p.text, color = MaterialTheme.colorScheme.onSecondaryContainer, maxLines = if (shown.size == 1) 4 else 2, overflow = TextOverflow.Ellipsis,
                    style = if (shown.size == 1 && wide * tall >= 4) MaterialTheme.typography.titleLarge else MaterialTheme.typography.bodyLarge)
                if (tall >= 2 || wide >= 2) Text("— " + p.byName,
                    color = MaterialTheme.colorScheme.onSecondaryContainer.copy(alpha = 0.8f), style = MaterialTheme.typography.labelMedium, maxLines = 1)
            }
        }
    }
}

@Composable
fun BoardDialog(prefs: Prefs) {
    Dialog(onDismissRequest = { Board.open = false }, properties = DialogProperties(usePlatformDefaultWidth = false)) {
        BoardScreen(prefs) { Board.open = false }
    }
}

/** The board: posts for you, newest first; grown-ups post (to the family or a group, with a
 *  notification unless they turn it off) and take their own posts down; taken-down posts can go
 *  back up for 30 days. Children and the TV read it. */
@OptIn(ExperimentalMaterial3Api::class)
@Composable
fun BoardScreen(prefs: Prefs, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var data by remember { mutableStateOf<BoardData?>(null) }
    var error by remember { mutableStateOf("") }
    var reload by remember { mutableIntStateOf(0) }
    var showTaken by remember { mutableStateOf(false) }
    val board = Board.board
    LaunchedEffect(reload, board) {
        runCatching { loadBoard(prefs, board) }.onSuccess { data = it; error = "" }.onFailure { error = it.message ?: "Couldn't load the board" }
    }
    fun act(method: String, path: String, body: JSONObject? = null, done: String) {
        scope.launch {
            runCatching { Api(prefs.serverUrl, prefs.token).call(method, path, body) }
                .onSuccess { Toast.makeText(context, done, Toast.LENGTH_SHORT).show(); reload++ }
                .onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
        }
    }
    val when_ = { ms: Long -> DateFormat.getDateTimeInstance(DateFormat.MEDIUM, DateFormat.SHORT).format(Date(ms)) }
    Scaffold(
        modifier = Modifier.fillMaxSize(),
        topBar = {
            TopAppBar(title = { Text(data?.board?.takeIf { it.first != "family" }?.second ?: "Bulletin Board") }, navigationIcon = {
                IconButton(onClick = onBack) { Icon(Icons.AutoMirrored.Filled.ArrowBack, contentDescription = "Back") }
            })
        },
    ) { pad ->
        val d = data
        LazyColumn(Modifier.fillMaxSize().padding(pad).imePadding(), contentPadding = androidx.compose.foundation.layout.PaddingValues(16.dp),
            verticalArrangement = Arrangement.spacedBy(12.dp), horizontalAlignment = Alignment.CenterHorizontally) {
            if (error.isNotEmpty()) item { Text(error, color = MaterialTheme.colorScheme.error) }
            if (d == null) { if (error.isEmpty()) item { Text("Loading…") }; return@LazyColumn }
            // Which board: Everyone's or a group's (each group has its own board).
            if (d.boards.isNotEmpty()) item {
                Box(Modifier.widthIn(max = 640.dp).fillMaxWidth()) {
                    val opts = listOf("family" to "Everyone") + d.boards
                    OptionPicker("Board", opts.map { it.first }, board, { Board.board = it }) { id -> opts.find { it.first == id }?.second ?: id }
                }
            }
            if (d.canPost) item { BoardCompose(d) { text, notify -> act("POST", "/api/board", JSONObject().put("text", text).put("circle", if (board == "family") "" else board).put("notify", notify), "Posted") } }
            if (d.posts.isEmpty()) item { Text("Nothing on the board right now.", color = MaterialTheme.colorScheme.onSurfaceVariant) }
            items(d.posts, key = { "p" + it.id + it.time }) { p ->
                Card(Modifier.widthIn(max = 640.dp).fillMaxWidth()) {
                    Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(6.dp)) {
                        Text(p.text, style = MaterialTheme.typography.bodyLarge)
                        Text(listOf(p.byName, when_(p.time), if (p.notify) "" else "no notification").filter { it.isNotEmpty() }.joinToString(" · "),
                            style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        if (p.id.isNotEmpty() && d.canPost && (p.by == prefs.memberId || AdminMode.on)) Row {
                            Spacer(Modifier.weight(1f))
                            OutlinedButton(onClick = { act("DELETE", "/api/board/${p.id}", done = "Taken down") }) { Text("Take down") }
                        }
                    }
                }
            }
            if (d.taken.isNotEmpty()) item {
                TextButton(onClick = { showTaken = !showTaken }) { Text((if (showTaken) "▴ " else "▾ ") + "Taken down in the last 30 days (${d.taken.size})") }
            }
            if (d.taken.isNotEmpty() && showTaken) items(d.taken, key = { "t" + it.id }) { p ->
                Row(Modifier.widthIn(max = 640.dp).fillMaxWidth(), verticalAlignment = Alignment.CenterVertically) {
                    Column(Modifier.weight(1f)) {
                        Text(p.text, maxLines = 2, overflow = TextOverflow.Ellipsis, color = MaterialTheme.colorScheme.onSurfaceVariant)
                        Text(listOf(p.byName, when_(p.time)).joinToString(" · "), style = MaterialTheme.typography.bodySmall, color = MaterialTheme.colorScheme.onSurfaceVariant)
                    }
                    TextButton(onClick = { act("POST", "/api/board/${p.id}/restore", done = "Put back") }) { Text("Put back") }
                }
            }
        }
    }
}

@Composable
private fun BoardCompose(d: BoardData, onPost: (String, Boolean) -> Unit) {
    var text by remember { mutableStateOf("") }
    var notify by remember { mutableStateOf(true) }
    Card(Modifier.widthIn(max = 640.dp).fillMaxWidth()) {
        Column(Modifier.padding(14.dp), verticalArrangement = Arrangement.spacedBy(8.dp)) {
            OutlinedTextField(text, { text = it.take(500) }, label = { Text(d.board?.takeIf { it.first != "family" }?.second?.let { "Post for $it" } ?: "Post for everyone") }, placeholder = { Text("e.g. Dentist moved to Friday at 4") },
                minLines = 2, modifier = Modifier.fillMaxWidth(), shape = RoundedCornerShape(16.dp))
            Row(verticalAlignment = Alignment.CenterVertically) {
                Text("Send a notification", Modifier.weight(1f))
                Switch(notify, { notify = it }, colors = accentSwitch())
            }
            Row {
                Spacer(Modifier.weight(1f))
                Button(enabled = text.isNotBlank(), onClick = { onPost(text.trim(), notify); text = "" }) { Text("Post") }
            }
        }
    }
}
