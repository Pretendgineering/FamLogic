package org.famlogic.feature.calendar

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.semantics
import org.famlogic.core.calendar.Choice
import org.famlogic.core.calendar.SharingModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Who a calendar is shared with and at what level. One choice covers everyone; a person's own choice replaces it. The server enforces every level. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SharingScreen(model: SharingModel, onClose: () -> Unit) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamCard(title = "Sharing: ${s.calendar.name}") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FamText(
            "You always have full access to a calendar you made. A person's own choice replaces the one for everyone, and the group's permissions still apply on top.",
            style = FamTextStyle.Hint, color = c.muted,
        )
        if (s.loading) {
            FamText("Loading")
            return@FamCard
        }
        FamText("Everyone in the group")
        Choices(listOf(Choice.None) + s.levels, s.draft.everyone, "everyone") { model.everyone(it) }
        for (m in s.others) {
            FamText(m.displayName)
            FamText(s.draft.effective(m.membershipId), style = FamTextStyle.Hint, color = c.muted)
            val own = s.draft.choiceOf(m.membershipId)
            val options = listOf(Choice.Inherit, Choice.None) + s.levels + if (own == Choice.Custom) listOf(Choice.Custom) else emptyList()
            Choices(options, own, m.displayName) { model.person(m.membershipId, it) }
        }
        for (l in s.levels) FamText("${l.label}: ${l.help}", style = FamTextStyle.Hint, color = c.muted)
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Cancel", onClose, kind = ButtonKind.Secondary)
            FamButton("Save sharing", model::save, busy = s.busy)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Choices(options: List<Choice>, selected: Choice, who: String, pick: (Choice) -> Unit) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        for (o in options) {
            val label = if (o == Choice.None && who == "everyone") "Not shared" else o.label
            FamButton(
                label, { pick(o) }, kind = if (o == selected) ButtonKind.Primary else ButtonKind.Secondary,
                modifier = Modifier.semantics { contentDescription = "$who: $label" + if (o == selected) ", chosen" else "" },
            )
        }
    }
}
