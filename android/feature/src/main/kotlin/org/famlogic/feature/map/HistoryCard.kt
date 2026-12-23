package org.famlogic.feature.map

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.map.HistoryModel
import org.famlogic.core.map.HistoryWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Location history: how long my own is kept, replaying a day, and deleting it. Same words as web/src/map/History.svelte. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun HistoryCard(model: HistoryModel, me: String, names: Map<String, String>) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    FamCard(title = "Location history") {
        FamText(HistoryWords.ABOUT, style = FamTextStyle.Hint, color = c.muted)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)
        FamText("Keep my detailed history for", weight = FontWeight.SemiBold)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((days, label) in HistoryWords.keepChoices) FamChoice(label, s.keep == days, { model.keep(days) })
        }
        FamButton("Save how long to keep it", model::saveKeep, busy = s.busy == "keep", enabled = s.settings != null)
        FamText("Whose day", weight = FontWeight.SemiBold)
        org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamChoice("Mine", s.person == me, { model.person(me) })
            for ((id, name) in names) if (id != me) FamChoice(name, s.person == id, { model.person(id) })
        }
        FamDateTimeField("Day (UTC)", s.day, model::day, dateOnly = true)
        FamButton("Show that day", model::replay, kind = ButtonKind.Secondary)
        s.lines?.let { lines ->
            if (lines.isEmpty()) FamText(HistoryWords.NONE, color = c.muted) else for (l in lines) FamText(l)
        }
        FamDateTimeField("Delete my history from this day on, or leave empty for all of it", s.deleteFrom, model::deleteFrom, dateOnly = true)
        FamButton("Delete my history", model::delete, kind = ButtonKind.Danger, busy = s.busy == "del")
    }
}
