package org.famlogic.feature.feed

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import java.time.LocalDate
import java.time.ZoneId
import org.famlogic.core.feed.FeedModel
import org.famlogic.core.feed.FeedWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** The Family Feed, opened from its Home tile (it is not a bottom-bar place), with the web's words. */
@Composable
fun FeedScreen(
    model: FeedModel,
    onBack: () -> Unit,
    zone: ZoneId = ZoneId.systemDefault(),
    today: () -> LocalDate = { LocalDate.now() },
    polls: org.famlogic.core.polls.PollsModel? = null,
) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        FamText("Family Feed", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
        FamButton("Back to Home", onBack, kind = ButtonKind.Secondary)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.canPost) {
            FamField("Write a post", s.text, model::type, singleLine = false)
            FamChoice("Pin to the top", selected = s.pinned, onSelect = { model.pin(!s.pinned) })
            FamButton("Post", { model.post() }, busy = s.busy, enabled = s.text.isNotBlank() && !s.busy)
        }
        when {
            !s.loaded -> FamText("Loading", color = c.muted)
            s.posts.isEmpty() && !s.failed -> FamText("No posts yet", color = c.muted)
            else -> {
                for (d in FeedWords.grouped(s.posts, zone, today())) {
                    FamText(d.heading, style = FamTextStyle.Hint, color = c.muted, weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                    for (p in d.posts) {
                        FamText("${s.nameOf(p.author)}  ${FeedWords.timeOf(p.posted, zone)}", weight = FontWeight.Bold)
                        FamText(p.text)
                        if (p.canRemove) FamButton("Remove", { model.remove(p) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Remove post by ${s.nameOf(p.author)}" })
                        PostTalk(model, p, s, polls)
                    }
                }
                if (s.more) FamButton("Older posts", { model.older() }, kind = ButtonKind.Secondary)
            }
        }
    }
}

/** Reactions, comments and polls under one post. Only what the person may do is offered; the server still checks every request. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun PostTalk(model: FeedModel, p: org.famlogic.core.api.models.FeedPost, s: org.famlogic.core.feed.FeedState, polls: org.famlogic.core.polls.PollsModel?) {
    val c = Fam.colors
    androidx.compose.foundation.layout.FlowRow(
        horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2)),
    ) {
        for ((kind, label) in FeedWords.reactions) {
            val r = p.reactions.firstOrNull { it.kind == kind }
            val shown = FeedGlyphs.of(kind)
            if (s.canInteract) {
                FamButton(
                    shown + (r?.let { " ${it.count}" } ?: ""), { model.react(p, kind) },
                    kind = if (r?.mine == true) ButtonKind.Primary else ButtonKind.Secondary,
                    modifier = Modifier.semantics { contentDescription = label + (r?.let { ", ${it.count}" } ?: "") + if (r?.mine == true) ", chosen" else "" },
                )
            } else if (r != null) {
                FamText("$shown ${r.count}", modifier = Modifier.semantics { contentDescription = "$label, ${r.count}" })
            }
        }
        if (s.canInteract || p.comments > 0) FamButton(FeedWords.commentsLabel(p.comments), { model.toggleComments(p) }, kind = ButtonKind.Secondary)
        if (polls != null) FamButton("Polls", { model.togglePolls(p) }, kind = ButtonKind.Secondary)
    }
    if (polls != null && s.polling == p.id) {
        androidx.compose.runtime.LaunchedEffect(p.id) { polls.open(model.groupId.orEmpty(), p.id) }
        org.famlogic.feature.polls.PollsBlock(polls, s.names)
    }
    if (s.talking == p.id) {
        val list = s.comments
        if (list == null) FamText("Loading", color = c.muted)
        else {
            for (cm in list) {
                FamText("${s.nameOf(cm.author)}  ${cm.text}")
                if (cm.canRemove) FamButton("Remove", { model.removeComment(p, cm) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Remove comment by ${s.nameOf(cm.author)}" })
            }
            if (s.canInteract) {
                FamField("Write a comment", s.commentText, model::typeComment)
                FamButton("Comment", { model.comment(p) }, busy = s.busy, enabled = s.commentText.isNotBlank() && !s.busy)
            }
        }
    }
}

/** The pictures people react with (their own expression, as on the web). */
private object FeedGlyphs {
    fun of(kind: org.famlogic.core.api.models.FeedReaction.Kind): String = when (kind) {
        org.famlogic.core.api.models.FeedReaction.Kind.like -> "\uD83D\uDC4D"
        org.famlogic.core.api.models.FeedReaction.Kind.love -> "\u2764\uFE0F"
        org.famlogic.core.api.models.FeedReaction.Kind.laugh -> "\uD83D\uDE02"
        org.famlogic.core.api.models.FeedReaction.Kind.wow -> "\uD83D\uDE2E"
        org.famlogic.core.api.models.FeedReaction.Kind.sad -> "\uD83D\uDE22"
        org.famlogic.core.api.models.FeedReaction.Kind.thanks -> "\uD83D\uDE4F"
    }
}
