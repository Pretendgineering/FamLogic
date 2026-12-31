package io.github.pretendgineering.famlogic.launcher

import android.view.KeyEvent
import android.widget.Toast
import androidx.compose.foundation.background
import androidx.compose.foundation.focusable
import androidx.compose.foundation.gestures.animateScrollBy
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.PaddingValues
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.Spacer
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.height
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.lazy.LazyColumn
import androidx.compose.foundation.lazy.grid.items
import androidx.compose.foundation.lazy.grid.itemsIndexed
import androidx.compose.foundation.lazy.items
import androidx.compose.foundation.lazy.itemsIndexed
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.material.icons.Icons
import androidx.compose.material.icons.filled.Add
import androidx.compose.material3.Text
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
import androidx.compose.ui.draw.clip
import androidx.compose.ui.focus.FocusRequester
import androidx.compose.ui.focus.focusRequester
import androidx.compose.ui.input.key.onPreviewKeyEvent
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.unit.dp
import androidx.compose.ui.unit.sp
import io.github.pretendgineering.famlogic.*
import kotlinx.coroutines.launch
import org.json.JSONObject

/** Someone who can take a job: id, name, color. */
private data class Person(val id: String, val name: String, val color: String)

@Composable
internal fun MeetingsView(api: Api, look: Look, members: List<JSONObject>, onBack: () -> Unit) {
    val people = remember(members) { members.map { Person(it.optString("id"), it.optString("name"), it.optString("color")) } }
    var data by remember { mutableStateOf<MeetingsData?>(null) }
    var open by remember { mutableStateOf<Meeting?>(null) }
    var refresh by remember { mutableIntStateOf(0) }
    LaunchedEffect(refresh) { data = runCatching { api.meetings() }.getOrDefault(data) }
    open?.let { m -> MeetingTv(api, look, m, people, data?.canRun == true) { open = null; refresh++ }; return }
    val first = remember { FocusRequester() }
    val d = data
    ViewFrame(Access.name("meetings"), look, onBack, start = if (d?.meetings?.isNotEmpty() == true) first else null) {
        when {
            d == null -> Empty("Loading…", look)
            d.meetings.isEmpty() -> Empty("No meetings yet. A parent can make one in the app or the console, or ask Steward.", look)
            else -> LazyColumn(Modifier.widthIn(max = 900.dp), verticalArrangement = Arrangement.spacedBy(8.dp), contentPadding = PaddingValues(8.dp)) {
                itemsIndexed(d.meetings) { i, m ->
                    MenuRow("${m.title}   ·   ${listOfNotNull(m.date.ifEmpty { null }, "${m.slides.size} topics").joinToString(" · ")}", look,
                        if (i == 0) Modifier.focusRequester(first) else Modifier) { open = m }
                }
            }
        }
    }
}

/** One meeting, a topic at a time: what it's about, its jobs (and who has them), and its notes. */
@Composable
private fun MeetingTv(api: Api, look: Look, start: Meeting, people: List<Person>, canRun: Boolean, onBack: () -> Unit) {
    val context = LocalContext.current
    val scope = rememberCoroutineScope()
    var m by remember { mutableStateOf(start) }
    var at by remember { mutableIntStateOf(0) }
    var jobMenu by remember { mutableStateOf<Int?>(null) }
    var voteFor by remember { mutableStateOf<Int?>(null) } // a choice picked: whose vote is it?
    var asking by remember { mutableStateOf<String?>(null) } // "job" or "note": typing or saying one
    var starsWho by remember { mutableStateOf<Person?>(null) } // giving stars: picked who, now how many
    var starsPick by remember { mutableStateOf(false) }
    fun act(f: suspend Api.() -> Meeting) = scope.launch {
        runCatching { api.f() }.onSuccess { m = it }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
    }
    val next = remember { FocusRequester() }
    ViewFrame(m.title, look, onBack, start = next) {
        if (m.slides.isEmpty()) { Empty("This meeting has no topics yet.", look); return@ViewFrame }
        val i = at.coerceIn(0, m.slides.size - 1)
        val s = m.slides[i]
        Column(Modifier.fillMaxSize()) {
            Row(Modifier.weight(1f).fillMaxWidth(), horizontalArrangement = Arrangement.spacedBy(20.dp)) {
                // The topic, big.
                // Coming up can run long: the card takes the remote's focus and Up and Down scroll it.
                val sc = rememberScrollState()
                val scroller = if (s.kind == "coming") Modifier.onPreviewKeyEvent { e ->
                    val k = e.nativeKeyEvent
                    if (k.action != KeyEvent.ACTION_DOWN) false
                    else when (k.keyCode) {
                        KeyEvent.KEYCODE_DPAD_DOWN -> if (sc.value < sc.maxValue) { scope.launch { sc.animateScrollBy(180f) }; true } else false
                        KeyEvent.KEYCODE_DPAD_UP -> if (sc.value > 0) { scope.launch { sc.animateScrollBy(-180f) }; true } else false
                        else -> false
                    }
                }.tvFocus(look, look.card, 24.dp, grow = 1f).focusable() else Modifier
                Column(Modifier.weight(1.5f).fillMaxHeight().clip(RoundedCornerShape(24.dp)).background(look.card).then(scroller).verticalScroll(sc).padding(28.dp)) {
                    Text("${i + 1} of ${m.slides.size}", color = look.accent, fontSize = 16.sp, fontWeight = FontWeight.SemiBold)
                    Spacer(Modifier.height(6.dp))
                    Text(s.title, color = look.ink, fontFamily = Serif, fontWeight = FontWeight.Bold, fontSize = 32.sp, lineHeight = 38.sp)
                    Spacer(Modifier.height(12.dp))
                    if (s.text.isNotEmpty()) Text(s.text, color = look.ink, fontSize = 22.sp, lineHeight = 30.sp)
                    // A vote: each choice with its tally; pick a choice, then who's voting.
                    if (s.options.isNotEmpty()) {
                        Spacer(Modifier.height(14.dp))
                        Text(if (canRun) "Pick a choice, then who's voting." else "The choices", color = look.soft, fontSize = 16.sp)
                        Spacer(Modifier.height(6.dp))
                        s.options.forEachIndexed { k, o ->
                            val names = o.votes.mapNotNull { id -> people.find { it.id == id }?.name }
                            MenuRow(o.text + "   ·   " + if (names.isEmpty()) "no votes" else "${names.size}: ${names.joinToString(", ")}", look) { if (canRun) voteFor = k }
                        }
                    }
                }
                // Its jobs and notes: only on a topic or a jobs slide (Coming up, votes and
                // wins have their own content and get the whole width).
                val hasJobs = s.kind.isEmpty() || s.kind == "jobs"
                if (hasJobs) LazyColumn(Modifier.weight(1f).fillMaxHeight(), verticalArrangement = Arrangement.spacedBy(6.dp), contentPadding = PaddingValues(6.dp)) {
                    item { Heading("Jobs", look) }
                    if (s.jobs.isEmpty()) item { Text("None yet.", color = look.soft, fontSize = 15.sp) }
                    itemsIndexed(s.jobs) { k, j ->
                        val who = people.find { it.id == j.who }
                        MenuRow((if (j.sent) "📋  " else "") + j.text + "  —  " + (who?.name ?: "needs a volunteer"), look) { if (canRun) jobMenu = k }
                    }
                    if (canRun) item { TvButton("Add a job", look, icon = Icons.Filled.Add) { asking = "job" } }
                    // Stars for work done well: given when the meeting's changes are applied.
                    item { Heading("Stars", look) }
                    items(s.stars) { st -> Text("⭐ ${st.stars}  ${people.find { it.id == st.who }?.name ?: "?"}" + (if (st.forWhat.isNotEmpty()) "  ·  ${st.forWhat}" else "") + if (st.given) "  (given)" else "", color = look.ink, fontSize = 16.sp) }
                    if (canRun) item { TvButton("Give stars", look) { starsPick = true } }
                    if (s.kind.isEmpty()) {
                        item { Heading("Notes", look) }
                        if (s.notes.isEmpty()) item { Text("None yet.", color = look.soft, fontSize = 15.sp) }
                        items(s.notes) { n -> Text("• $n", color = look.ink, fontSize = 16.sp) }
                        if (canRun) item { TvButton("Add a note", look, icon = Icons.Filled.Add) { asking = "note" } }
                    }
                }
            }
            Spacer(Modifier.height(14.dp))
            Row(horizontalArrangement = Arrangement.spacedBy(12.dp), verticalAlignment = Alignment.CenterVertically) {
                TvButton("‹ Back", look, enabled = i > 0) { at = i - 1 }
                TvButton("Next ›", look, Modifier.focusRequester(next), enabled = i < m.slides.size - 1) { at = i + 1 }
                Spacer(Modifier.weight(1f))
                // At the end of the deck: what it settled, and one button to apply it all (stars too:
                // the family runs meetings here, and it's all in the feed).
                if (canRun && i == m.slides.size - 1) {
                    val lines = MeetingEnd.pending(m) { id -> people.find { it.id == id }?.name ?: "?" }
                    Text(if (lines.isEmpty()) (if (m.ended.isNotEmpty()) "Everything's applied." else "Nothing to apply yet.") else lines.joinToString("   ·   "),
                        color = look.soft, fontSize = 15.sp, maxLines = 2, modifier = Modifier.weight(3f))
                    TvButton(if (m.ended.isNotEmpty()) "Apply what's left" else "Apply changes & end meeting", look) {
                        scope.launch {
                            runCatching { api.endMeeting(m.id) }.onSuccess { r ->
                                m = r.meeting
                                Toast.makeText(context, MeetingEnd.said(r), Toast.LENGTH_LONG).show()
                            }.onFailure { Toast.makeText(context, it.message, Toast.LENGTH_LONG).show() }
                        }
                    }
                }
            }
        }
        voteFor?.let { k ->
        val i = at.coerceIn(0, maxOf(0, m.slides.size - 1))
        TvMenu("Who's voting for ${m.slides.getOrNull(i)?.options?.getOrNull(k)?.text.orEmpty()}?", people.map { p -> p.name to { voteFor = null; act { meetingVote(m.id, i, k, p.id) }; Unit } }, look) { voteFor = null }
    }
    if (starsPick) TvMenu("Stars for who?", people.map { p -> p.name to { starsPick = false; starsWho = p; Unit } }, look) { starsPick = false }
    starsWho?.let { p ->
        val i = at.coerceIn(0, maxOf(0, m.slides.size - 1))
        TvMenu("How many stars for ${p.name}?", listOf(1, 2, 3, 5).map { n -> "⭐ $n" to { starsWho = null; act { meetingStars(m.id, i, p.id, n) }; Unit } }, look) { starsWho = null }
    }
    jobMenu?.let { k ->
            val opts = people.map { p -> "${p.name} will do it" to { act { setMeetingJob(m.id, i, k, p.id) }; Unit } } +
                listOf<Pair<String, () -> Unit>>("Needs a volunteer" to { act { setMeetingJob(m.id, i, k, "") } }, "Remove the job" to { act { setMeetingJob(m.id, i, k, "", remove = true) } })
            TvMenu(s.jobs.getOrNull(k)?.text ?: "Job", opts, look) { jobMenu = null }
        }
        asking?.let { what ->
            TvTextEntry(if (what == "job") "A job" else "A note", look, onDone = { text ->
                asking = null
                if (text.isNotBlank()) act { if (what == "job") addMeetingJob(m.id, i, text.trim()) else addMeetingNote(m.id, i, text.trim()) }
            })
        }
    }
}
