package org.famlogic.feature.board

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.BoardNotice
import org.famlogic.core.board.BoardModel
import org.famlogic.core.board.BoardWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** The Bulletin Board, opened from its Home tile as its own screen (not a bottom-bar place), with the web's words. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun BoardScreen(model: BoardModel, onBack: () -> Unit, polls: org.famlogic.core.polls.PollsModel? = null) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        FamText("Bulletin Board", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
        FamButton("Back to Home", onBack, kind = ButtonKind.Secondary)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (!s.loaded) { FamText("Loading", color = c.muted); return@Column }
        if (s.boards.isEmpty()) {
            if (!s.failed) FamText(if (s.canMakeShared || s.canMakePrivate) "No boards yet. Make one below." else "No boards yet", color = c.muted)
        } else {
            FamText("Board", weight = FontWeight.SemiBold)
            for (b in s.boards) FamChoice(b.name, b.id == s.current, { model.pick(b.id) }, hint = BoardWords.audience(b))
            if (s.board?.canRemove == true) FamButton("Remove this board", { model.removeBoard() }, kind = ButtonKind.Secondary)
        }
        if (s.board != null) {
            if (s.board?.canPost == true) {
            FamField("Title (optional)", s.title, { v -> model.edit { it.copy(title = v.take(120)) } })
            FamField("Notice", s.text, { v -> model.edit { it.copy(text = v.take(4000)) } }, singleLine = false)
            FamText("Priority", weight = FontWeight.SemiBold)
            org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (p in BoardNotice.Priority.values()) FamButton(BoardWords.priority(p), { model.edit { it.copy(priority = p) } }, kind = if (s.priority == p) ButtonKind.Primary else ButtonKind.Secondary)
            }
            FamChoice("Pin to the top", s.pinned, { model.edit { it.copy(pinned = !it.pinned) } })
            FamChoice("Ask people to acknowledge it", s.required, { model.edit { it.copy(required = !it.required) } })
            if (s.required) {
                FamDateTimeField("Acknowledge by (optional)", s.ackBy, { v -> model.edit { it.copy(ackBy = v) } })
                FamText("People who have not acknowledged are reminded in the last day and once it has passed. You are told once, with a count.", style = FamTextStyle.Hint, color = c.muted)
            }
            if (s.events.isNotEmpty()) {
                FamText("Take it down with an event (optional)", weight = FontWeight.SemiBold)
                org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamChoice("No event", s.eventId.isEmpty(), { model.edit { it.copy(eventId = "") } })
                    for ((id, label) in s.events) FamChoice(label, s.eventId == id, { model.edit { it.copy(eventId = id) } })
                }
                if (s.eventId.isNotEmpty()) {
                    org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        FamChoice("when the event ends", s.eventAt == org.famlogic.core.api.models.CreateBoardNoticeRequest.EventAt.end, { model.edit { it.copy(eventAt = org.famlogic.core.api.models.CreateBoardNoticeRequest.EventAt.end) } })
                        FamChoice("when the event starts", s.eventAt == org.famlogic.core.api.models.CreateBoardNoticeRequest.EventAt.start, { model.edit { it.copy(eventAt = org.famlogic.core.api.models.CreateBoardNoticeRequest.EventAt.start) } })
                    }
                    FamText("If the event moves, so does this. If it is removed, the notice stops showing.", style = FamTextStyle.Hint, color = c.muted)
                }
            }
            if (s.eventId.isEmpty()) FamDateTimeField("Take it down on (optional)", s.expires, { v -> model.edit { it.copy(expires = v) } }, dateOnly = true)
            FamButton("Post notice", { model.post() }, busy = s.busy, enabled = model.canPost(s) && !s.busy)
            }
            val boardId = s.board?.id
            if (polls != null && boardId != null) {
                androidx.compose.runtime.LaunchedEffect(boardId) { polls.open(model.groupId.orEmpty(), boardId) }
                org.famlogic.feature.polls.PollsBlock(polls, s.names)
            }
            if (s.notices.isEmpty()) FamText("No notices right now", color = c.muted)
            for (n in s.notices) {
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    if (n.pinned) FamText("Pinned", style = FamTextStyle.Hint, color = c.muted)
                    if (n.priority != BoardNotice.Priority.normal) FamText(BoardWords.priority(n.priority), style = FamTextStyle.Hint, color = c.muted)
                    FamText(n.title.ifEmpty { s.nameOf(n.author) }, weight = FontWeight.Bold)
                }
                FamText(n.text)
                val until = BoardWords.until(n.expires)
                FamText(s.nameOf(n.author) + if (until.isNotEmpty()) " \u00b7 $until" else "", style = FamTextStyle.Hint, color = c.muted)
                if (n.required) {
                    n.ackDeadline?.let { FamText("Acknowledge by " + BoardWords.ackBy(it), style = FamTextStyle.Hint, color = c.muted) }
                    if (n.acknowledged) FamText("You have acknowledged this", style = FamTextStyle.Hint, color = c.muted)
                    else if (s.canAcknowledge) FamButton("I have read this", { model.acknowledge(n) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "I have read this, ${n.title.ifEmpty { n.text.take(30) }}" })
                    if (n.acknowledgedBy.isNotEmpty()) FamText("Acknowledged by " + n.acknowledgedBy.joinToString(", ") { s.nameOf(it) }, style = FamTextStyle.Hint, color = c.muted)
                    else if (n.author == model.me) FamText("Nobody has acknowledged this yet", style = FamTextStyle.Hint, color = c.muted)
                }
                if (n.canRemove) FamButton("Remove", { model.remove(n) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Remove notice ${n.title.ifEmpty { n.text.take(30) }}" })
            }
            // Expired notices are archived, never deleted; they are read here, one board at a time.
            FamButton(if (s.archive != null) "Hide expired notices" else "Expired notices", model::toggleArchive, kind = ButtonKind.Secondary)
            s.archive?.let { old ->
                if (old.isEmpty()) FamText("No expired notices", color = c.muted)
                for (n in old) {
                    FamText(n.title.ifEmpty { s.nameOf(n.author) }, weight = FontWeight.Bold)
                    FamText(n.text)
                    val gone = BoardWords.expired(n.expires)
                    FamText(s.nameOf(n.author) + if (gone.isNotEmpty()) " \u00b7 $gone" else "", style = FamTextStyle.Hint, color = c.muted)
                }
            }
        }
        if (s.canMakeShared || s.canMakePrivate) {
            FamText("New board name", weight = FontWeight.SemiBold)
            FamField("New board name", s.boardName, { v -> model.edit { it.copy(boardName = v.take(80)) } })
            if (s.canMakeShared && s.canMakePrivate) FamChoice("Share with everyone in the group", s.shared, { model.edit { it.copy(shared = !it.shared) } })
            else if (s.canMakeShared) FamText("Shared with everyone in the group", color = c.muted)
            FamButton("Make board", { model.makeBoard() }, kind = ButtonKind.Secondary, enabled = s.boardName.isNotBlank() && !s.busy)
        }
    }
}
