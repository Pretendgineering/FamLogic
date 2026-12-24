package org.famlogic.feature.safety

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Member
import org.famlogic.core.safety.EmergencyCardModel
import org.famlogic.core.safety.EmergencyWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * My emergency card: short lists I choose myself and exactly who may read it. Being an admin or an adult gives no right to read it,
 * and each read by someone else is listed here for me. It is information for a person who is helping, not a promise that anyone will.
 * The lock-screen choice is stored for the phone to act on; this screen does not put the card on the lock screen.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun EmergencyCardBlock(model: EmergencyCardModel, others: List<Member>) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    DisposableEffect(model) { onDispose { model.close() } }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Emergency card", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamText(EmergencyWords.ABOUT, style = FamTextStyle.Hint, color = c.muted)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
        if (!s.loaded) { FamSkeleton(lines = 3); return@Column }
        val f = s.form
        FamField("Conditions, one per line", f.conditions, { model.edit(f.copy(conditions = it)) }, singleLine = false)
        FamField("Allergies, one per line", f.allergies, { model.edit(f.copy(allergies = it)) }, singleLine = false)
        FamField("Medications, one per line", f.medications, { model.edit(f.copy(medications = it)) }, singleLine = false)
        FamField("Anything else a helper should know", f.notes, { model.edit(f.copy(notes = it.take(500))) }, singleLine = false)
        org.famlogic.core.ui.FamCheckLine(f.lockScreen, { model.edit(f.copy(lockScreen = it)) }, "Lock screen", text = "Let my phone show this card on its lock screen, where it can")
        FamText("Who may read it", weight = FontWeight.SemiBold)
        if (others.isEmpty()) FamText("Nobody else is in this group yet.", style = FamTextStyle.Hint, color = c.muted)
        for (m in others) {
            org.famlogic.core.ui.FamCheckLine(m.membershipId in f.viewers, { model.toggleViewer(m.membershipId, it) }, "May read: ${m.displayName}", text = m.displayName)
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save my card", model::save, busy = s.busy == "save", enabled = s.busy.isEmpty())
            if (s.card?.exists == true) FamButton("Remove my card", model::removeMine, kind = ButtonKind.Secondary, busy = s.busy == "rm", enabled = s.busy.isEmpty())
        }
        val views = s.card?.views.orEmpty()
        if (views.isNotEmpty()) {
            FamText("Who has read it", weight = FontWeight.SemiBold)
            for (v in views) FamText(EmergencyWords.viewLine(v.viewer, v.at))
        }
        if (s.shared.isNotEmpty()) {
            FamText("Cards shared with me", weight = FontWeight.SemiBold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (p in s.shared) FamButton("Open ${p.name}'s card", { model.openCard(p) }, kind = ButtonKind.Secondary)
            }
            FamText(EmergencyWords.OPENING, style = FamTextStyle.Hint, color = c.muted)
        }
        val o = s.opened
        if (o != null) {
            Column(Modifier.semantics { contentDescription = "${o.name}'s emergency card" }, verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
                FamText(o.name, style = FamTextStyle.Card)
                for ((label, items) in listOf("Conditions" to o.conditions, "Allergies" to o.allergies, "Medications" to o.medications))
                    FamText("$label: " + if (items.isEmpty()) "None listed" else items.joinToString(", "))
                if (o.notes.isNotEmpty()) FamText(o.notes)
                FamButton("Close", model::closeCard, kind = ButtonKind.Secondary)
            }
        }
    }
}
