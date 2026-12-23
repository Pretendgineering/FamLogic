package org.famlogic.feature.search

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.SearchHit
import org.famlogic.core.search.SearchModel
import org.famlogic.core.search.SearchWords
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Search everything the person may read, in all their groups; tapping a result opens it where it lives. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun SearchCard(model: SearchModel, groups: List<GroupMembership>, onClose: () -> Unit, onOpen: (SearchHit) -> Unit) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Search", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamField("Look for", s.text, model::typed)
        if (s.suggestions.isNotEmpty()) FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (g in s.suggestions) FamButton(g, { model.run(g) }, kind = ButtonKind.Secondary)
        }
        if (s.modules.isNotEmpty()) {
            FamText("In", style = FamTextStyle.Hint, color = c.muted)
            FamChoice("Everything", s.module.isEmpty(), { model.module("") })
            for (m in s.modules) FamChoice(m.label, s.module == m.module, { model.module(m.module) })
        }
        if (groups.size > 1) {
            FamText("Group", style = FamTextStyle.Hint, color = c.muted)
            FamChoice("All my groups", s.group.isEmpty(), { model.group("") })
            for (g in groups) FamChoice(g.groupName, s.group == g.groupId, { model.group(g.groupId) })
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Search", { model.run() }, busy = s.busy, enabled = s.text.isNotBlank() && !s.busy)
            FamButton("Close search", onClose, kind = ButtonKind.Secondary)
        }
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.partial) FamBanner(BannerKind.Info, "Some places could not be searched this time.")

        if (s.ran.isNotEmpty()) {
            if (s.hits.isEmpty()) FamText("Nothing found for \"${s.ran}\".", style = FamTextStyle.Hint, color = c.muted)
            for (sec in SearchWords.sections(s.hits, model.labels)) {
                FamText("${sec.label} (${s.counts[sec.module] ?: sec.hits.size})", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                for (h in sec.hits) {
                    FamButton(h.title, { onOpen(h) }, kind = ButtonKind.Secondary)
                    if (!h.snippet.isNullOrEmpty() && h.snippet != h.title) FamText(h.snippet!!, style = FamTextStyle.Hint, color = c.muted)
                    FamText(SearchWords.hitLine(h, groups.size > 1), style = FamTextStyle.Hint, color = c.muted)
                }
            }
            if (s.hits.isNotEmpty()) {
                FamField("Save this search as", s.saveName, model::saveName)
                FamButton("Save search", model::save, kind = ButtonKind.Secondary, enabled = s.saveName.isNotBlank())
            }
        } else {
            if (s.saved.isNotEmpty()) {
                FamText("Saved searches", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                for (t in s.saved) {
                    FamButton(t.name ?: t.text, { model.rerun(t) }, kind = ButtonKind.Secondary)
                    FamText(t.text, style = FamTextStyle.Hint, color = c.muted)
                    FamButton("Remove ${t.name ?: t.text}", { model.forget(t) }, kind = ButtonKind.Secondary)
                }
            }
            if (s.recent.isNotEmpty()) {
                FamText("Recent", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                for (t in s.recent) FamButton(t.text, { model.rerun(t) }, kind = ButtonKind.Secondary)
                FamButton("Clear recent searches", model::clearRecent, kind = ButtonKind.Secondary)
            }
        }
    }
}
