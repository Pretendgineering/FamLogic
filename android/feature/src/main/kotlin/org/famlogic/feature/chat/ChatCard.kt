package org.famlogic.feature.chat

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.imePadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.layout.size
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.CircleShape
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.ui.semantics.Role
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.role
import androidx.compose.ui.unit.dp
import org.famlogic.core.chat.ChatPage
import org.famlogic.core.ui.FamIcon
import org.famlogic.core.ui.FamPageHead
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ColumnScope
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.ui.Alignment
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.semantics.liveRegion
import androidx.compose.ui.semantics.LiveRegionMode
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.ChatMessage
import org.famlogic.core.chat.ChatAction
import org.famlogic.core.chat.ChatModel
import org.famlogic.core.chat.ChatState
import org.famlogic.core.chat.ChatWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.chat.ChatFiles
import androidx.compose.ui.graphics.asImageBitmap
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * Chat: the group channel, direct conversations and private ones. Supervision is shown to everyone in a conversation, and a guardian who
 * reads through supervision cannot write. Says plainly that messages are sealed on the server but not end-to-end encrypted.
 */
@Composable
fun ChatCard(model: ChatModel, polls: (() -> org.famlogic.core.polls.PollsModel)? = null) {
    val s by model.state.collectAsState()
    Column(Modifier.fillMaxSize()) {
        val cur = s.current
        when {
            s.page == ChatPage.New -> SubPage("New chat", model) { StartConversation(model, s) }
            s.page == ChatPage.Settings -> SubPage("Chat settings", model) { SettingsPage(model, s) }
            cur != null -> ConversationScreen(model, s, cur, polls)
            else -> ListScreen(model, s)
        }
    }
}

/** A small round button with an icon; its words are for screen readers. */
@Composable
private fun RoundIcon(label: String, icon: List<String>, onClick: () -> Unit) {
    val c = Fam.colors
    Box(
        Modifier.size(maxOf(Fam.sizes.controlMin, 48.dp)).background(c.accentSoft, CircleShape)
            .semantics { contentDescription = label; role = Role.Button }
            .clickable(role = Role.Button, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { FamIcon(icon, size = 24.dp, color = c.secondary) }
}

private val PLUS = listOf("M12 5v14", "M5 12h14")
private val DOTS = listOf("M5 12h.01M12 12h.01M19 12h.01")

@Composable
private fun ColumnScope.SubPage(title: String, model: ChatModel, content: @Composable () -> Unit) {
    FamPageHead(title, onBack = { model.showPage(ChatPage.List) }, backLabel = "Back to Chat")
    Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(3))) { content() }
}

/** Everything about Chat that is not reading and writing: what is held for later, who is blocked, reports, which files may be sent, supervision. */
@Composable
private fun SettingsPage(model: ChatModel, s: ChatState) {
    FamText(ChatWords.SEALED, style = FamTextStyle.Hint, color = Fam.colors.muted)
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
    if (s.scheduled.isNotEmpty()) Scheduled(model, s)
    if (s.blocked.isNotEmpty()) Blocked(model, s)
    if (s.canModerate) Reports(model, s)
    if (model.admin && s.fileKinds.isNotEmpty()) FileKinds(model, s)
    if (model.admin && s.supervision != null) Supervision(model, s)
    if (s.scheduled.isEmpty() && s.blocked.isEmpty() && !s.canModerate && !(model.admin && (s.fileKinds.isNotEmpty() || s.supervision != null))) {
        FamText("Nothing to set here.", style = FamTextStyle.Hint, color = Fam.colors.muted)
    }
}

@Composable
private fun ColumnScope.ListScreen(model: ChatModel, s: ChatState) {
    val c = Fam.colors
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamPageHead("Chat", modifier = Modifier.weight(1f))
        RoundIcon("New chat", PLUS) { model.showPage(ChatPage.New) }
        RoundIcon("Chat settings", DOTS) { model.showPage(ChatPage.Settings) }
    }
    Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(rememberScrollState()).padding(top = Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
        val watchers = s.supervision?.of.orEmpty()
        if (watchers.isNotEmpty()) FamBanner(BannerKind.Info, "${watchers.joinToString(" and ") { it.guardian.name }} can read your messages sent while Chat Supervision is on.")
        if (!s.loaded) FamSkeleton(lines = 3)
        if (s.loaded && s.conversations.isEmpty()) FamText("No conversations yet. Use New chat to start one.", style = FamTextStyle.Hint, color = c.muted)
        for (cv in s.conversations) ConversationRow(model, cv)
    }
}

@Composable
private fun ConversationRow(model: ChatModel, cv: org.famlogic.core.api.models.ChatConversation) {
    val c = Fam.colors
    val shape = RoundedCornerShape(Fam.radius("tile"))
    val unread = cv.unread ?: 0
    val tags = listOfNotNull("supervised".takeIf { cv.supervised }, "read only".takeIf { cv.viaSupervision }).joinToString(", ")
    Row(
        Modifier.fillMaxWidth().background(c.surface, shape).border(1.dp, c.line, shape)
            .semantics(mergeDescendants = true) { contentDescription = ChatWords.name(cv, model.myId) + (if (tags.isNotEmpty()) " ($tags)" else "") + ChatWords.unread(unread) }
            .clickable(role = Role.Button, onClickLabel = "Open") { model.openConversation(cv.id) }
            .padding(Fam.space(3)),
        verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        Column(Modifier.weight(1f), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            FamText(ChatWords.name(cv, model.myId), weight = FontWeight.Bold)
            if (tags.isNotEmpty()) FamText(tags, style = FamTextStyle.Hint, color = c.muted)
        }
        if (unread > 0) FamText(unread.toString(), style = FamTextStyle.Hint, color = c.onAccent, modifier = Modifier.background(c.accent, CircleShape).padding(horizontal = Fam.space(2), vertical = Fam.space(1)))
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ColumnScope.ConversationScreen(model: ChatModel, s: ChatState, cur: org.famlogic.core.api.models.ChatConversation, polls: (() -> org.famlogic.core.polls.PollsModel)?) {
    val c = Fam.colors
    var people by rememberSaveable { mutableStateOf(false) }
    Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamPageHead(ChatWords.name(cur, model.myId), onBack = model::closeConversation, backLabel = "Back to conversations", modifier = Modifier.weight(1f))
        if (cur.kind != "channel" && !cur.viaSupervision) RoundIcon(if (people) "Close people options" else "People options", DOTS) { people = !people }
    }
    val scroll = rememberScrollState()
    androidx.compose.runtime.LaunchedEffect(s.messages.size, s.openId) { scroll.scrollTo(scroll.maxValue) }
    Column(Modifier.weight(1f).fillMaxWidth().verticalScroll(scroll).padding(vertical = Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        // The supervision notice stays in the conversation, where the people in it can see it.
        val line = ChatWords.supervisedLine(cur)
        if (line.isNotEmpty()) FamBanner(BannerKind.Info, line)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
        if (cur.viaSupervision && s.supervisedPolls.isNotEmpty()) SupervisedPollsCard(s)
        if (people && cur.kind != "channel" && !cur.viaSupervision) People(model, s, cur)
        if (s.pins.isNotEmpty()) Pinned(model, s)
        if (s.messages.isEmpty()) FamText("No messages you can read yet.", style = FamTextStyle.Hint, color = c.muted)
        var lastDay = ""
        for (m in s.messages) {
            val day = ChatWords.dayHeading(m.sentAt, model.now, model.zone)
            if (day.isNotEmpty() && day != lastDay) {
                FamText(day, style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.fillMaxWidth().padding(top = Fam.space(1)).semantics { heading() })
                lastDay = day
            }
            Message(model, s, cur, m, polls)
        }
    }
    if (!cur.viaSupervision) Composer(model, s)
}

/** The message box, fixed at the bottom. Pictures, voice, send later and polls sit behind the plus button. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Composer(model: ChatModel, s: ChatState) {
    val c = Fam.colors
    val device = LocalChatDevice.current
    var more by rememberSaveable { mutableStateOf(false) }
    Column(Modifier.fillMaxWidth().background(c.bg).imePadding().padding(vertical = Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (device != null) AttachStatus(model, s, device)
        val pollForm = s.poll
        if (pollForm != null) AskPoll(model, s, pollForm)
        if (more) FamCard {
            if (device != null) {
                FamButton("Add pictures or PDFs", { device.pickFiles(model::addFiles) }, kind = ButtonKind.Secondary)
                FamText(ChatFiles.EXPLAINER, style = FamTextStyle.Hint, color = c.muted)
                if (device.canRecord() && s.recording == 0 && s.files.none { it.isVoice }) {
                    FamButton("Record a voice message", {
                        model.recordingSeconds(1)
                        device.startRecording(model::recordingSeconds) { f, problem -> if (f != null) model.setVoice(f) else model.recordingProblem(problem) }
                    }, kind = ButtonKind.Secondary)
                    FamText(ChatFiles.VOICE, style = FamTextStyle.Hint, color = c.muted)
                }
            }
            org.famlogic.core.ui.FamDateTimeField("Send later (optional)", s.later, model::editLater)
            if (s.later.isNotEmpty()) FamText(ChatWords.SCHEDULE_EXPLAINER, style = FamTextStyle.Hint, color = c.muted)
            if (pollForm == null) FamButton("Ask a poll", model::startPoll, kind = ButtonKind.Secondary)
        }
        Row(Modifier.fillMaxWidth(), verticalAlignment = Alignment.Bottom, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            RoundIcon(if (more) "Close more options" else "More options", PLUS) { more = !more }
            FamField("Message", s.text, model::editText, modifier = Modifier.weight(1f), singleLine = false)
            if (s.later.isEmpty()) FamButton("Send", model::send, busy = s.busy == "send", enabled = (s.text.isNotBlank() || s.files.isNotEmpty()) && s.busy != "send")
            else FamButton("Schedule", model::schedule, busy = s.busy == "schedule", enabled = s.text.isNotBlank() && s.busy != "schedule")
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Scheduled(model: ChatModel, s: ChatState) {
    val c = Fam.colors
    FamCard(title = "Scheduled messages") {
        for (x in s.scheduled) {
            val where = s.conversations.firstOrNull { it.id == x.conversationId }?.let { ChatWords.name(it, model.myId) } ?: "a conversation"
            FamText("$where · ${ChatWords.sentAt(x.sendAt)} · ${ChatWords.scheduledState(x.state)}", weight = androidx.compose.ui.text.font.FontWeight.Bold)
            if (!x.reason.isNullOrEmpty()) FamText(x.reason!!, style = FamTextStyle.Hint, color = c.muted)
            val ch = s.changing
            if (ch != null && ch.id == x.id) {
                FamField("Message", ch.text, model::changingText, singleLine = false)
                org.famlogic.core.ui.FamDateTimeField("Send at", ch.when_, model::changingWhen)
                Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Save", model::saveChange, busy = s.busy == "es${x.id}")
                    FamButton("Cancel editing", model::stopChange, kind = ButtonKind.Secondary)
                }
            } else {
                FamText(x.text)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    if (x.state != "failed") FamButton("Change", { model.startChange(x) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Change the message to $where" })
                    if (x.state == "held") FamButton("Send now", { model.sendScheduledNow(x) }, busy = s.busy == "sh${x.id}")
                    FamButton("Cancel this message", { model.cancelScheduled(x) }, kind = ButtonKind.Secondary, busy = s.busy == "cs${x.id}", modifier = Modifier.semantics { contentDescription = "Cancel the message to $where" })
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Message(model: ChatModel, s: ChatState, cur: org.famlogic.core.api.models.ChatConversation, m: ChatMessage, polls: (() -> org.famlogic.core.polls.PollsModel)?) {
    val c = Fam.colors
    val selected = s.selected == m.id
    val system = m.kind == "system"
    val gone = m.deleted == true
    val shape = RoundedCornerShape(18.dp)
    Column(Modifier.fillMaxWidth(), verticalArrangement = Arrangement.spacedBy(Fam.space(1)), horizontalAlignment = if (system) Alignment.CenterHorizontally else if (m.mine) Alignment.End else Alignment.Start) {
        Column(
            Modifier.widthIn(max = 320.dp)
                .background(if (system) c.bg else if (m.mine) c.accentSoft else c.surface, shape)
                .then(if (system) Modifier else Modifier.border(1.dp, if (selected) c.accent else c.line, shape))
                .then(if (system || gone) Modifier else Modifier.clickable(role = Role.Button, onClickLabel = if (selected) "Hide actions" else "Show actions") { model.select(m.id) })
                .padding(horizontal = Fam.space(3), vertical = Fam.space(2)),
            verticalArrangement = Arrangement.spacedBy(Fam.space(1)),
        ) {
            if (!system && !gone && !m.mine) FamText(m.sender, style = FamTextStyle.Hint, weight = FontWeight.Bold, color = c.secondary)
            when {
                system -> FamText(m.text, color = c.muted)
                gone -> FamText(ChatWords.DELETED, color = c.muted)
                else -> FamText(m.text + (if (m.edited == true) " (Edited)" else ""))
            }
            FamText(ChatWords.timeOfDay(m.sentAt, model.zone), style = FamTextStyle.Hint, color = c.muted)
            if (!system && !gone) for (at in m.attachments.orEmpty()) Attachment(model, s, m, at)
        }
        if (system || gone) return@Column
        if (m.kind == "poll" && polls != null && !cur.viaSupervision) {
            val pm = androidx.compose.runtime.remember(m.id) { polls() }
            androidx.compose.runtime.LaunchedEffect(m.id, model.group) { pm.open(model.group, m.id, "chat") }
            org.famlogic.feature.polls.PollsBlock(pm, s.members.associate { it.membershipId to it.displayName })
        }
        val reactions = m.reactions.orEmpty()
        if (reactions.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(1)), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            for (r in reactions) FamButton(
                "${r.emoji} ${r.count}", { model.react(m, r.emoji) }, kind = if (r.mine) ButtonKind.Primary else ButtonKind.Secondary, enabled = !cur.viaSupervision,
                modifier = Modifier.semantics { contentDescription = "${r.emoji} from ${r.count} ${if (r.count == 1) "person" else "people"}${if (r.mine) ", including you" else ""}" },
            )
        }
        if (!cur.viaSupervision && selected) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(1)), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            for ((emoji, label) in ChatWords.REACTIONS) FamButton(emoji, { model.react(m, emoji) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "React with $label" })
            if (ChatWords.canEditNow(m, model.now)) FamButton("Edit", { model.startEdit(m) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Edit message from ${if (m.mine) "you" else m.sender}" })
            FamButton("Delete", { model.askDelete(m) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Delete message from ${if (m.mine) "you" else m.sender}" })
            FamButton("Pin", { model.askPin(m) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Pin message from ${if (m.mine) "you" else m.sender}" })
            if (!m.mine && m.senderId.isNotEmpty()) FamButton("Block ${m.sender}", { model.block(m) }, kind = ButtonKind.Secondary, busy = s.busy == "b${m.senderId}")
            if (!m.mine) FamButton("Report", { model.askReport(m) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Report message from ${m.sender}" })
        }
        if (m.edited == true) {
            FamButton("Show earlier versions", { model.showVersions(m) }, kind = ButtonKind.Secondary, busy = s.busy == "v${m.id}")
            for (v in s.versions[m.id].orEmpty()) FamText("${v.text} \u00B7 replaced ${ChatWords.sentAt(v.replacedAt)}", style = FamTextStyle.Hint, color = c.muted)
        }
        when (val a = s.action) {
            is ChatAction.Edit -> if (a.messageId == m.id) {
                FamField("Edit message", a.text, model::editing, singleLine = false)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Save", model::saveEdit, busy = s.busy == "e${m.id}")
                    FamButton("Cancel", model::cancelAction, kind = ButtonKind.Secondary)
                }
            }
            is ChatAction.Pin -> if (a.messageId == m.id) {
                FamText("Pin this message", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                FamField("Keep it pinned for how many days (leave empty for no end)", a.days, model::pinDays)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Pin for me", { model.pin(m, false) }, busy = s.busy == "pin${m.id}false")
                    FamButton("Pin for everyone", { model.pin(m, true) }, busy = s.busy == "pin${m.id}true")
                    FamButton("Cancel", model::cancelAction, kind = ButtonKind.Secondary)
                }
            }
            is ChatAction.Report -> if (a.messageId == m.id) {
                FamText("Report this message", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                FamText(ChatWords.REPORT_EXPLAINER)
                FamField("Why are you reporting it", a.reason, model::reason, singleLine = false)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Send report", model::sendReport, busy = s.busy == "p${m.id}", enabled = a.reason.isNotBlank())
                    FamButton("Cancel", model::cancelAction, kind = ButtonKind.Secondary)
                }
            }
            is ChatAction.Delete -> if (a.messageId == m.id) {
                val everyone = ChatWords.canDeleteForEveryoneNow(m, model.now)
                FamText("Delete this message", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                FamText(ChatWords.DELETE_FOR_ME)
                if (everyone) FamText(ChatWords.DELETE_FOR_EVERYONE)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Delete for me", { model.delete(m, false) }, kind = ButtonKind.Secondary, busy = s.busy == "d${m.id}")
                    if (everyone) FamButton("Delete for everyone", { model.delete(m, true) }, busy = s.busy == "d${m.id}")
                    FamButton("Cancel", model::cancelAction, kind = ButtonKind.Secondary)
                }
            }
            null -> {}
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Reports(model: ChatModel, s: ChatState) {
    val c = Fam.colors
    FamCard(title = "Reported messages") {
        FamText(ChatWords.REPORTS_ABOUT, style = FamTextStyle.Hint, color = c.muted)
        if (s.reports.isEmpty()) FamText("Nothing has been reported.", style = FamTextStyle.Hint, color = c.muted)
        for (r in s.reports) {
            FamText("${r.reporter}: ${r.reason}")
            FamText("${ChatWords.reportState(r.state)}, ${ChatWords.sentAt(r.createdAt)}", style = FamTextStyle.Hint, color = c.muted)
            if (r.state == "open") FamButton("Review", { model.openReview(r) }, kind = ButtonKind.Secondary, busy = s.busy == "o${r.id}", modifier = Modifier.semantics { contentDescription = "Review report from ${r.reporter}" })
        }
        val rv = s.review
        if (rv != null) {
            FamText("Reviewing a report", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            FamText("${rv.sender} wrote, ${ChatWords.sentAt(rv.sentAt)}:")
            if (rv.held) FamText((if (rv.deleted) "(deleted) " else "") + rv.text) else FamText("The content is no longer held.", color = c.muted)
            for (v in rv.versions) FamText("${v.text} \u00B7 replaced ${ChatWords.sentAt(v.replacedAt)}", style = FamTextStyle.Hint, color = c.muted)
            FamText("Opened by: " + rv.reads.joinToString(", ") { "${it.reviewer} ${ChatWords.sentAt(it.at)}" }, style = FamTextStyle.Hint, color = c.muted)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Dismiss report", { model.resolve(rv.report, false) }, kind = ButtonKind.Secondary, busy = s.busy == "x${rv.report.id}")
                FamButton("Remove for everyone", { model.resolve(rv.report, true) }, busy = s.busy == "x${rv.report.id}")
                FamButton("Close", model::closeReview, kind = ButtonKind.Secondary)
            }
        }
    }
}

@Composable
private fun StartConversation(model: ChatModel, s: ChatState) {
    val others = s.members.filter { it.membershipId != model.myId }
    FamCard(title = "Start a conversation") {
        FamText("Who to talk with", weight = FontWeight.SemiBold)
        for (m in others) {
            Row(verticalAlignment = androidx.compose.ui.Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamCheckbox(m.membershipId in s.withIds, { model.toggleWith(m.membershipId, it) }, m.displayName)
                FamText(m.displayName)
            }
        }
        if (s.withIds.size > 1) FamField("Name for the conversation", s.title, model::editTitle)
        FamButton("Start", model::start, busy = s.busy == "start", enabled = s.withIds.isNotEmpty() && s.busy != "start")
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Supervision(model: ChatModel, s: ChatState) {
    val c = Fam.colors
    val others = s.members.filter { it.membershipId != model.myId }
    FamCard(title = "Chat Supervision") {
        FamText(ChatWords.SUPERVISION_ABOUT, style = FamTextStyle.Hint, color = c.muted)
        for (m in others) {
            val on = model.supervisedNow(m.membershipId)
            FamText(m.displayName)
            FamButton((if (on) "Turn off for " else "Turn on for ") + m.displayName, { model.setSupervision(m.membershipId, !on) }, kind = ButtonKind.Secondary, busy = s.busy == "s${m.membershipId}")
        }
        FamText("Approved contacts", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamText(ChatWords.CONTACTS_ABOUT, style = FamTextStyle.Hint, color = c.muted)
        FamText("Child", weight = FontWeight.SemiBold)
        for (m in others) FamChoice(m.displayName, s.contactWho == m.membershipId, { model.pickChild(m.membershipId) })
        FamText("Approve", weight = FontWeight.SemiBold)
        for (m in others) FamChoice(m.displayName, s.contactWith == m.membershipId, { model.pickContact(m.membershipId) })
        FamButton("Approve this contact", model::approveContact, kind = ButtonKind.Secondary, busy = s.busy == "ok", enabled = s.contactWho.isNotEmpty() && s.contactWith.isNotEmpty())
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Pinned(model: ChatModel, s: ChatState) {
    val c = Fam.colors
    FamText("Pinned", style = FamTextStyle.Section, modifier = Modifier.semantics { heading() })
    for (p in s.pins) Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        FamText((if (p.shared) "For everyone" else "Only you") + " \u00B7 ${p.message.sender}: ${p.message.text.ifEmpty { "Files" }}" + (p.expiresAt?.let { " \u00B7 until ${ChatWords.sentAt(it)}" } ?: ""))
        FamButton("Unpin", { model.unpin(p) }, kind = ButtonKind.Secondary, busy = s.busy == "u${p.id}", modifier = Modifier.semantics { contentDescription = "Unpin message from ${p.message.sender}" })
    }
}

@Composable
private fun Blocked(model: ChatModel, s: ChatState) {
    FamCard(title = "People you blocked") {
        FamText("You do not see what they send you, and they are not told. A guardian reading under Chat Supervision still sees everything.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        for (p in s.blocked) Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
            FamText(p.name)
            FamButton("Unblock", { model.unblock(p) }, kind = ButtonKind.Secondary, busy = s.busy == "ub${p.membershipId}", modifier = Modifier.semantics { contentDescription = "Unblock ${p.name}" })
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun People(model: ChatModel, s: ChatState, cur: org.famlogic.core.api.models.ChatConversation) {
    val c = Fam.colors
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Add people", model::toggleAdding, kind = ButtonKind.Secondary)
        if (cur.kind == "multi") FamButton("Leave conversation", model::leave, kind = ButtonKind.Secondary, busy = s.busy == "leave")
    }
    if (cur.canRemove == true) {
        FamText(ChatWords.REMOVE_PEOPLE, style = FamTextStyle.Hint, color = c.muted)
        for (p in cur.participants.filter { it.membershipId != model.myId }) Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
            FamText(p.name)
            FamButton("Remove ${p.name}", { model.removePerson(p) }, kind = ButtonKind.Secondary, busy = s.busy == "rm${p.membershipId}")
        }
    }
    if (s.adding) {
        FamText("Add to this conversation", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamText(ChatWords.ADD_PEOPLE, style = FamTextStyle.Hint, color = c.muted)
        for (m in s.members.filter { it.membershipId != model.myId && cur.participants.none { p -> p.membershipId == it.membershipId } }) {
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                org.famlogic.core.ui.FamCheckbox(m.membershipId in s.addIds, { model.toggleAdd(m.membershipId, it) }, m.displayName)
                FamText(m.displayName)
            }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Add", model::addPeople, busy = s.busy == "add", enabled = s.addIds.isNotEmpty())
            FamButton("Cancel", model::toggleAdding, kind = ButtonKind.Secondary)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AskPoll(model: ChatModel, s: ChatState, f: org.famlogic.core.polls.PollForm) {
    FamText("Ask a poll", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText("Only the people in this conversation now can see it.", style = FamTextStyle.Hint, color = Fam.colors.muted)
    FamField("Question", f.question, { model.editPoll(f.copy(question = it.take(200))) })
    f.options.forEachIndexed { i, o -> FamField("Option ${i + 1}", o, { v -> model.editPoll(f.copy(options = f.options.mapIndexed { j, x -> if (j == i) v.take(100) else x })) }) }
    if (f.options.size < 20) FamButton("Add an option", { model.editPoll(f.copy(options = f.options + "")) }, kind = ButtonKind.Secondary)
    org.famlogic.core.ui.FamCheckLine(f.multiple, { model.editPoll(f.copy(multiple = it)) }, "People can choose more than one")
    org.famlogic.core.ui.FamCheckLine(f.anonymous, { model.editPoll(f.copy(anonymous = it)) }, "Nobody sees who voted for what")
    org.famlogic.core.ui.FamCheckLine(f.allowAdd, { model.editPoll(f.copy(allowAdd = it)) }, "People can add options")
    FamText("Show results", weight = FontWeight.SemiBold)
    org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        for (r in org.famlogic.core.polls.ShowResults.entries) FamChoice(r.label, f.results == r, { model.editPoll(f.copy(results = r)) })
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Ask the poll", model::askPoll, enabled = f.canSave, busy = s.busy == "poll")
        FamButton("Cancel", model::cancelPoll, kind = ButtonKind.Secondary)
    }
}

/** What is being recorded or is waiting to be sent, shown above the message box. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun AttachStatus(model: ChatModel, s: ChatState, device: ChatDevice) {
    if (s.recording > 0) {
        FamText("Recording ${ChatFiles.clock(s.recording)}", modifier = Modifier.semantics { liveRegion = LiveRegionMode.Polite })
        FamButton("Stop", device::stopRecording)
    }
    s.files.forEachIndexed { i, f ->
        Row(Modifier.fillMaxWidth(), horizontalArrangement = Arrangement.SpaceBetween, verticalAlignment = Alignment.CenterVertically) {
            FamText("${f.name} (${ChatFiles.size(f.size.toLong())})", modifier = Modifier.weight(1f, fill = false))
            FamButton("Remove ${f.name}", { model.removeFile(i) }, kind = ButtonKind.Secondary)
        }
        if (f.isVoice) {
            var playing by androidx.compose.runtime.remember(f) { androidx.compose.runtime.mutableStateOf(false) }
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton(if (playing) "Stop playing" else "Listen to your recording", { if (playing) { device.stopPlaying(); playing = false } else { playing = true; device.play(f.bytes, f.contentType) { playing = false } } }, kind = ButtonKind.Secondary)
                FamButton("Discard recording", { device.stopPlaying(); model.discardVoice() }, kind = ButtonKind.Secondary)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Attachment(model: ChatModel, s: ChatState, m: ChatMessage, at: org.famlogic.core.api.models.ChatAttachment) {
    val c = Fam.colors
    val device = LocalChatDevice.current
    val bytes = s.opened[at.id]
    val who = if (m.mine) "you" else m.sender
    when {
        ChatFiles.isVoice(at.contentType) -> {
            var playing by androidx.compose.runtime.remember(at.id) { androidx.compose.runtime.mutableStateOf(false) }
            if (device == null) FamText("Voice message (${ChatFiles.size(at.propertySize)})", style = FamTextStyle.Hint, color = c.muted)
            else FamButton(if (playing) "Stop voice message from $who" else "Play voice message from $who (${ChatFiles.size(at.propertySize)})", {
                if (playing) { device.stopPlaying(); playing = false }
                else {
                    val start = { b: ByteArray -> playing = true; device.play(b, at.contentType) { playing = false } }
                    if (bytes != null) start(bytes) else model.open(m, at, start)
                }
            }, kind = ButtonKind.Secondary, busy = s.busy == "f${at.id}")
        }
        ChatFiles.isImage(at.contentType) -> {
            if (bytes == null) FamButton("Show picture ${at.name} (${ChatFiles.size(at.propertySize)})", { model.open(m, at) }, kind = ButtonKind.Secondary, busy = s.busy == "f${at.id}")
            else {
                val bmp = androidx.compose.runtime.remember(at.id, bytes) { runCatching { android.graphics.BitmapFactory.decodeByteArray(bytes, 0, bytes.size) }.getOrNull() }
                if (bmp != null) androidx.compose.foundation.Image(bmp.asImageBitmap(), contentDescription = "Picture ${at.name} from $who", modifier = Modifier.fillMaxWidth(), contentScale = androidx.compose.ui.layout.ContentScale.FillWidth)
                else FamText("This picture could not be shown.", style = FamTextStyle.Hint, color = c.muted)
            }
        }
        else -> FamButton("Open ${at.name} (${ChatFiles.size(at.propertySize)})", {
            if (device == null) return@FamButton
            if (bytes != null) device.view(at.name, at.contentType, bytes) else model.open(m, at) { device.view(at.name, at.contentType, it) }
        }, kind = ButtonKind.Secondary, busy = s.busy == "f${at.id}", enabled = device != null)
    }
}

@Composable
private fun FileKinds(model: ChatModel, s: ChatState) {
    FamCard(title = "Files people may send") {
        FamText(ChatFiles.KINDS, style = FamTextStyle.Hint, color = Fam.colors.muted)
        for (k in s.fileKinds) {
            FamText(k.name, weight = FontWeight.SemiBold)
            org.famlogic.core.ui.FamCheckLine(k.images, { model.setFileKinds(k, images = it) }, "Pictures for ${k.name}", "Pictures")
            org.famlogic.core.ui.FamCheckLine(k.pdfs, { model.setFileKinds(k, pdfs = it) }, "PDFs for ${k.name}", "PDFs")
            org.famlogic.core.ui.FamCheckLine(k.voice != false, { model.setFileKinds(k, voice = it) }, "Voice messages for ${k.name}", "Voice messages")
        }
    }
}

@Composable
private fun SupervisedPollsCard(s: ChatState) {
    FamCard(title = org.famlogic.core.chat.SupervisedPolls.TITLE) {
        FamText(org.famlogic.core.chat.SupervisedPolls.EXPLAINER, style = FamTextStyle.Hint, color = Fam.colors.muted)
        for (x in s.supervisedPolls) {
            FamText(x.poll.question + if (x.poll.closed) " (closed)" else "", weight = FontWeight.SemiBold)
            for (o in x.poll.options) FamText(o.text + if (x.poll.resultsVisible) ": ${o.votes ?: 0}" else "")
        }
    }
}
