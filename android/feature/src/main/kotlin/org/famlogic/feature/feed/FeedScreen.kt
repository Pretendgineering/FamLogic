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
                    }
                }
                if (s.more) FamButton("Older posts", { model.older() }, kind = ButtonKind.Secondary)
            }
        }
    }
}
