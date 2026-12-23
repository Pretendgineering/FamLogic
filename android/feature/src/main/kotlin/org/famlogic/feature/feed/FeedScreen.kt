package org.famlogic.feature.feed

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import java.time.LocalDate
import java.time.ZoneId
import org.famlogic.core.api.models.FeedActivity
import org.famlogic.core.feed.FeedModel
import org.famlogic.core.feed.FeedView
import org.famlogic.core.ui.FamTabs
import org.famlogic.core.ui.NavItem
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
    /** Where an activity entry opens: the screen its source lives in. */
    onOpen: (FeedActivity.Kind) -> Unit = {},
    /** Thank someone, shown under a button; given with the signed-in member's id so a person cannot thank themselves. */
    kudos: org.famlogic.core.kudos.KudosModel? = null,
    me: String = "",
) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        FamText("Family Feed", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
        FamButton("Back to Home", onBack, kind = ButtonKind.Secondary)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FamTabs(feedViews, s.view.id, { id -> model.chooseView(FeedView.entries.first { it.id == id }) })
        FeedFilter(s, model)
        if (kudos != null) {
            var thanking by androidx.compose.runtime.saveable.rememberSaveable { androidx.compose.runtime.mutableStateOf(false) }
            FamButton(if (thanking) "Hide thank-yous" else "Thank someone", { thanking = !thanking }, kind = ButtonKind.Secondary)
            if (thanking) org.famlogic.feature.kudos.KudosCard(kudos, me, s.names, s.canPost)
        }
        if (s.canPost && s.view != FeedView.Activity) {
            FamField("Write a post", s.text, model::type, singleLine = false)
            FamChoice("Pin to the top", selected = s.pinned, onSelect = { model.pin(!s.pinned) })
            FamButton("Post", { model.post() }, busy = s.busy, enabled = s.text.isNotBlank() && !s.busy)
        }
        val shownPosts = FeedWords.filterPosts(s.posts, s.from, zone, s.by)
        val shownActivity = FeedWords.filterActivity(s.activity, s.kinds, s.from, zone, s.by)
        when {
            !s.loaded -> FamText("Loading", color = c.muted)
            s.view == FeedView.Activity -> {
                s.window?.takeIf { it.canChange }?.let { w ->
                    FamText("Show activity from the last", weight = FontWeight.SemiBold)
                    androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        for (d in w.options) FamChoice("$d days", w.activityDays == d, { model.chooseWindow(d) })
                    }
                    FamText("This only changes this list. The tasks, events and notices themselves are never deleted.", style = FamTextStyle.Hint, color = c.muted)
                }
                if (shownActivity.isEmpty()) FamText(if (s.activity.isEmpty()) "No activity yet" else "Nothing matches. Change the filter above.", color = c.muted)
                for (a in shownActivity) ActivityRow(a, s, zone, onOpen)
                if (s.moreShown) FamButton("Older", { model.older() }, kind = ButtonKind.Secondary)
            }
            (if (s.view == FeedView.Posts) shownPosts.size else shownPosts.size + shownActivity.size) == 0 && !s.failed ->
                FamText(if (s.filtering) "Nothing matches. Change the filter above." else if (s.view == FeedView.Posts) "No posts yet" else "Nothing yet", color = c.muted)
            s.view == FeedView.Posts -> {
                for (d in FeedWords.grouped(shownPosts, zone, today())) {
                    FamText(d.heading, style = FamTextStyle.Hint, color = c.muted, weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                    for (p in d.posts) PostRow(model, p, s, zone, polls)
                }
                if (s.moreShown) FamButton("Older posts", { model.older() }, kind = ButtonKind.Secondary)
            }
            else -> {
                for (b in FeedWords.combined(shownPosts, shownActivity, zone, today())) {
                    FamText(b.heading, style = FamTextStyle.Hint, color = c.muted, weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                    for (r in b.rows) {
                        r.post?.let { PostRow(model, it, s, zone, polls) }
                        r.activity?.let { ActivityRow(it, s, zone, onOpen) }
                    }
                }
                if (s.moreShown) FamButton("Older", { model.older() }, kind = ButtonKind.Secondary)
            }
        }
    }
}

@Composable
private fun PostRow(model: FeedModel, p: org.famlogic.core.api.models.FeedPost, s: org.famlogic.core.feed.FeedState, zone: ZoneId, polls: org.famlogic.core.polls.PollsModel?) {
    FamText("${s.nameOf(p.author)}  ${FeedWords.timeOf(p.posted, zone)}", weight = FontWeight.Bold)
    FamText(p.text)
    if (p.canRemove) FamButton("Remove", { model.remove(p) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Remove post by ${s.nameOf(p.author)}" })
    PostTalk(model, p, s, polls)
}

@Composable
private fun ActivityRow(a: FeedActivity, s: org.famlogic.core.feed.FeedState, zone: ZoneId, onOpen: (FeedActivity.Kind) -> Unit) {
    FamText(FeedWords.timeOf(a.at, zone), style = FamTextStyle.Hint, color = Fam.colors.muted)
    FamText(FeedWords.activityText(a, s.nameOf(a.actor)))
    FamButton("Open", { onOpen(a.kind) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Open, " + FeedWords.activityText(a, s.nameOf(a.actor)) })
}

/** Which kinds of activity to show, and nothing older than a day. Hides, never removes. */
@OptIn(androidx.compose.foundation.layout.ExperimentalLayoutApi::class)
@Composable
private fun FeedFilter(s: org.famlogic.core.feed.FeedState, model: FeedModel) {
    androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        if (s.view != FeedView.Posts) for (k in FeedActivity.Kind.entries) FamChoice(FeedWords.kindLabel(k), k in s.kinds, { model.toggleKind(k) })
    }
    org.famlogic.core.ui.FamDateTimeField("From", s.from, model::from, dateOnly = true)
    FamText("From person", weight = FontWeight.SemiBold)
    androidx.compose.foundation.layout.FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamChoice("Everyone", s.by.isEmpty(), { model.by("") })
        for ((id, name) in s.names) FamChoice(name, s.by == id, { model.by(id) })
    }
    if (s.filtering) FamButton("Show everything", { model.showEverything() }, kind = ButtonKind.Secondary)
}

/** The three views of the Feed, in the web's order. */
private val feedViews = FeedView.entries.map { NavItem(it.id, it.label, listOf(when (it) { FeedView.Combined -> "M4 6h16M4 12h16M4 18h16"; FeedView.Posts -> "M5 4h14v12H9l-4 4z"; FeedView.Activity -> "M4 12h4l3-7 4 14 3-7h2" })) }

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
