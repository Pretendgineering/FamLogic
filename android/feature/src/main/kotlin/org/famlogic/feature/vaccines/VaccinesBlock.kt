package org.famlogic.feature.vaccines

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Profile
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.vaccines.VaccineWords
import org.famlogic.core.vaccines.VaccinesModel

/** Vaccinations on a card: what, when it was given and when the next is due, as on the web. Kept sealed; the server decides who may read them. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun VaccinesBlock(model: VaccinesModel, groupId: String?, p: Profile) {
    LaunchedEffect(p.id, groupId) { if (groupId != null) model.open(groupId, p.id) }
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamText("Vaccinations", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText("Kept sealed. The people who can read these are reminded two weeks before a dose is due, and again if it is overdue.", style = FamTextStyle.Hint, color = c.muted)
    if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
    val e = s.editing
    if (e != null) {
        val f = e.form
        FamText(if (e.existing == null) "Add a vaccination" else "Change this vaccination", weight = FontWeight.SemiBold)
        FamField("Vaccine", f.name, { model.edit(f.copy(name = it.take(120))) })
        FamDateTimeField("Given on", f.givenOn, { model.edit(f.copy(givenOn = it)) }, dateOnly = true)
        FamDateTimeField("Next due", f.dueOn, { model.edit(f.copy(dueOn = it)) }, dateOnly = true)
        FamField("Note", f.notes, { model.edit(f.copy(notes = it.take(300))) })
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Cancel", model::cancel, kind = ButtonKind.Secondary)
            FamButton("Keep", model::save, busy = s.busy, enabled = model.canSave(f) && !s.busy)
        }
        return
    }
    if (s.loaded && s.list.isEmpty()) FamText("Nothing recorded yet.", style = FamTextStyle.Hint, color = c.muted)
    val today = model.today()
    for (v in s.list) {
        FamText(VaccineWords.line(v, today), weight = FontWeight.SemiBold)
        if (v.notes.isNotEmpty()) FamText(v.notes, style = FamTextStyle.Hint, color = c.muted)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Change", { model.change(v) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Change ${v.name}" })
            FamButton("Remove", { model.remove(v) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Remove ${v.name}" })
        }
    }
    FamButton("Add a vaccination", model::startNew, kind = ButtonKind.Secondary)
}
