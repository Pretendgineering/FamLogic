package org.famlogic.feature.profiles

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.clickable
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.ProfileSection
import org.famlogic.core.profiles.CareCardsModel
import org.famlogic.core.profiles.CareCardsState
import org.famlogic.core.profiles.CareLabels
import org.famlogic.core.profiles.ProfileKinds
import org.famlogic.core.tasks.TaskTime
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.feature.people.rememberCopy
import org.famlogic.feature.people.rememberShare

/** The Care Cards of one profile: make one, see exactly what the recipient sees, when it was opened, and stop it at once. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun CareCardsBlock(model: CareCardsModel, groupId: String?, p: Profile, sections: List<ProfileSection>) {
    LaunchedEffect(p.id, sections, groupId) { if (groupId != null) model.open(groupId, p.id, sections) }
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamText("Care Cards", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText("Give a sitter or relative a link to only the details you choose. It expires and can be stopped at any time.", style = FamTextStyle.Hint, color = c.muted)
    if (s.error.isNotEmpty() && s.making == null) FamBanner(BannerKind.Error, s.error)
    val now = model.now()
    for (card in s.cards) {
        FamText(card.recipient, weight = FontWeight.SemiBold, modifier = Modifier.clickable { model.look(card) })
        FamText(CareLabels.status(card, now) + " \u00B7 " + CareLabels.opened(card), style = FamTextStyle.Hint, color = c.muted)
    }
    FamButton("New care card", model::startMaking, kind = ButtonKind.Secondary)
}

/** Shows the making, made or preview screen if one is open, and says whether it did. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
internal fun CareCardsScreen(model: CareCardsModel): Boolean {
    val s by model.state.collectAsState()
    s.making?.let { Making(model, s); return true }
    s.made?.let { made ->
        val copy = rememberCopy()
        val share = rememberShare()
        FamCard(title = "Care card ready") {
            FamText("Send this link to ${made.recipient}. It is shown only now; make a new card if you lose it.")
            FamText(made.link, style = FamTextStyle.Hint)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Copy link", { copy(made.link) })
                FamButton("Share link", { share(made.link) }, kind = ButtonKind.Secondary)
                FamButton("Done", model::done, kind = ButtonKind.Secondary)
            }
        }
        return true
    }
    s.looking?.let { look ->
        val v = look.view
        FamCard(title = v.name) {
            FamText("Care information for ${v.recipient}. Works until ${TaskTime.show(v.expiresAt.toString())}.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            v.hidden?.takeIf { it > 0 }?.let { n ->
                FamText("This is what ${v.recipient} sees, except ${if (n == 1) "one section" else "$n sections"} you cannot read yourself.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
            if (v.sections.isEmpty()) FamText("Nothing is shared on this card right now.", color = Fam.colors.muted)
            for (sec in v.sections) {
                FamText(sec.title.ifEmpty { ProfileKinds.info(sec.kind).label }, weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                for (f in sec.fields) {
                    FamText(f.label, style = FamTextStyle.Hint, color = Fam.colors.muted)
                    FamText(f.value.ifEmpty { "\u2014" })
                }
            }
            if (!v.allowPrint) FamText("Printing is turned off for this card.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            FamText("Opened", weight = FontWeight.SemiBold)
            if (look.openings.isEmpty()) FamText("Not opened yet.", color = Fam.colors.muted)
            for (o in look.openings) FamText(TaskTime.show(o.toString()), style = FamTextStyle.Hint)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                if (look.card.live) FamButton("Stop this card", { model.stop(look.card) })
                FamButton("Back", model::closeLook, kind = ButtonKind.Secondary)
            }
        }
        return true
    }
    return false
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Making(model: CareCardsModel, s: CareCardsState) {
    val d = s.making ?: return
    FamCard(title = "New care card") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        FamField("Who is it for", d.recipient, { model.edit(d.copy(recipient = it)) })
        FamText("Starting point")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (t in CareLabels.templates) FamButton(t.label, { model.pickTemplate(t.id) }, kind = if (d.template == t.id) ButtonKind.Primary else ButtonKind.Secondary)
        }
        FamText("Works for")
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((days, label) in CareLabels.expiryChoices) FamButton(label, { model.edit(d.copy(days = days)) }, kind = if (d.days == days) ButtonKind.Primary else ButtonKind.Secondary)
        }
        val offered = model.offered()
        if (offered.isEmpty()) FamText("Add details to this profile first, then choose which to share.", color = Fam.colors.muted)
        for (sec in offered) {
            FamText(ProfileKinds.title(sec), weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            for (f in sec.fields) {
                val label = f.label + ": " + f.value
                Row(Modifier.clickable { model.toggle(f.id) }, verticalAlignment = Alignment.CenterVertically) {
                    FamCheckbox(f.id in d.ticked, { model.toggle(f.id) }, label = label)
                    FamText(label)
                }
            }
        }
        Row(Modifier.clickable { model.edit(d.copy(allowPrint = !d.allowPrint)) }, verticalAlignment = Alignment.CenterVertically) {
            FamSwitch(d.allowPrint, { model.edit(d.copy(allowPrint = it)) }, label = "Allow printing")
            FamText("Allow printing")
        }
        if (d.allowPrint) FamText("A printed copy cannot be taken back if you stop the card later.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Make card", model::make, enabled = !s.busy)
            FamButton("Cancel", model::cancelMaking, kind = ButtonKind.Secondary)
        }
    }
}
