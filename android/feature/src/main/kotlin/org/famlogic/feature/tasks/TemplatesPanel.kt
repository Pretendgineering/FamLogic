package org.famlogic.feature.tasks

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
import org.famlogic.core.api.models.Member
import org.famlogic.core.tasks.TemplateWords
import org.famlogic.core.tasks.TemplatesModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Checklist templates under the Checklists tab: keep a list the family reuses, start a fresh copy, offer it for events in a category. Same words as web/src/tasks/Templates.svelte. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TemplatesPanel(model: TemplatesModel, members: List<Member>) {
    val s by model.state.collectAsState()
    val editing = s.editing
    val starting = s.starting
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
        if (editing != null) {
            FamText(if (editing.id == null) "New template" else "Change ${editing.name}", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
            FamField("Name", editing.name, model::name)
            FamField("Items, one per line", editing.lines, model::lines, singleLine = false)
            FamField("Offer it for events in these categories, separated by commas", editing.categories, model::categories)
            FamText(TemplateWords.KEEP, style = FamTextStyle.Hint, color = Fam.colors.muted)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save", { model.save() }, busy = s.busy, enabled = s.canSave)
                if (editing.id != null) FamButton("Remove template", { model.retire() }, kind = ButtonKind.Secondary, enabled = !s.busy)
                FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
            }
            return@Column
        }
        if (starting != null) {
            FamText("Start ${starting.name}", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
            if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
            FamText("For", weight = androidx.compose.ui.text.font.FontWeight.SemiBold)
            org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamChoice("Me, only me", s.forWho.isEmpty(), { model.forWho("") })
                for (m in members) FamChoice(m.displayName, s.forWho == m.membershipId, { model.forWho(m.membershipId) })
            }
            FamText(TemplateWords.starts(starting.items.size), style = FamTextStyle.Hint, color = Fam.colors.muted)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Start", { model.start() }, busy = s.busy)
                FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
            }
            return@Column
        }
        FamText("Templates", style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        when {
            s.loading -> FamSkeleton(lines = 2)
            s.templates.isEmpty() -> FamText(TemplateWords.EMPTY, color = Fam.colors.muted)
            else -> for (t in s.templates) FamCard {
                FamText(t.name, weight = androidx.compose.ui.text.font.FontWeight.SemiBold)
                FamText(TemplateWords.count(t.items.size), style = FamTextStyle.Hint, color = Fam.colors.muted)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Start a copy", { model.chooseStart(t) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Start a copy of ${t.name}" })
                    FamButton("Change ${t.name}", { model.change(t) }, kind = ButtonKind.Secondary)
                }
            }
        }
        FamButton("New template", { model.startNew() }, kind = ButtonKind.Secondary)
    }
}
