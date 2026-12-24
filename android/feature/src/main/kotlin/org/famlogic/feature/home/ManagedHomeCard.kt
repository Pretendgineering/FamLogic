package org.famlogic.feature.home

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.home.ManagedHomeModel
import org.famlogic.core.home.Surface
import org.famlogic.core.home.TileCatalog
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.ui.UiMode

/** The tiles a Group Admin may place for someone else: those that need no data of their own (as on the web). */
private val addable = listOf("clock", "group.summary", "tasks.mine")

/**
 * A Group Admin's view of one member's Home: pick the person, their screen and viewing mode, arrange the tiles, and
 * save with or without a lock. Sample content stands in for real records; what the person sees is still decided by
 * their permissions.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ManagedHomeCard(model: ManagedHomeModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    var addTile by remember { mutableStateOf(addable.first()) }
    FamCard(title = "Manage member Homes") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.notice.isNotEmpty()) FamBanner(BannerKind.Info, s.notice)
        FamText("Member", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((id, name) in s.members) FamChoice(name, id == s.who, { model.chooseMember(id) })
        }
        FamText("Screen", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (sf in Surface.entries) FamChoice(sf.name, sf == s.surface, { model.chooseSurface(sf) })
        }
        FamText("Viewing", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamChoice("Standard", s.mode == UiMode.Standard, { model.chooseMode(UiMode.Standard) })
            FamChoice("Easy Viewing", s.mode == UiMode.Easy, { model.chooseMode(UiMode.Easy) })
        }
        if (s.loading) { FamSkeleton(lines = 3); return@FamCard }
        if (s.who.isEmpty()) { FamText("No members to manage.", color = c.muted); return@FamCard }
        if (!s.saved) FamText("${s.name} has not arranged this Home yet. You are looking at the default.", style = FamTextStyle.Hint, color = c.muted)
        FamText("Tiles", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.grid.items.isEmpty()) FamText("No tiles.", color = c.muted)
        for (i in s.grid.items.sortedWith(compareBy({ it.row }, { it.col }))) {
            val label = TileCatalog.find(i.tile)?.label ?: i.tile
            Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamText("$label, ${i.w} by ${i.h}, column ${i.col + 1}, row ${i.row + 1}", modifier = Modifier.weight(1f))
                FamButton("Remove", { model.remove(i.id) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Remove $label" })
            }
        }
        FamText("Add a tile", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (t in addable) FamChoice(TileCatalog.find(t)?.label ?: t, t == addTile, { addTile = t })
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (size in TileCatalog.find(addTile)?.sizes.orEmpty()) {
                FamButton("Add ${size.replace("x", " by ")}", { model.add(addTile, size) }, kind = ButtonKind.Secondary)
            }
            FamButton("Compact", model::compact, kind = ButtonKind.Secondary)
        }
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamSwitch(s.locked, { model.setLocked(!s.locked) }, label = "Lock this Home so ${s.name} cannot rearrange it")
            FamText("Lock this Home so ${s.name} cannot rearrange it", modifier = Modifier.weight(1f))
        }
        FamButton("Save this Home", model::save, busy = s.busy)
        FamText(
            "What this person can see is still decided by their permissions. Sample content stands in for real records, and per-tile locks are not available.",
            style = FamTextStyle.Hint, color = c.muted,
        )
    }
}
