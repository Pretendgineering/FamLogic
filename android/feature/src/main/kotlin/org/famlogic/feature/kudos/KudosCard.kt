package org.famlogic.feature.kudos

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.kudos.KudosModel
import org.famlogic.core.kudos.KudosWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * Thank someone. A kudos can be private to two people. Stars on it are credited at once only when the giver may adjust stars;
 * otherwise an adult approves them here. There are no counts and no rankings. Same words as web/src/feedscreen/Kudos.svelte.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun KudosCard(model: KudosModel, me: String, names: Map<String, String>, canPost: Boolean) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val nameOf = { id: String -> names[id] ?: "Someone" }
    val others = names.filterKeys { it != me }
    FamCard(title = "Thank someone") {
        Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
            if (canPost) {
                FamText("To", weight = FontWeight.SemiBold)
                org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    for ((id, name) in others) FamChoice(name, s.to == id, { model.to(id) })
                }
                FamField("What for", s.note, model::note, singleLine = false)
                FamText("Stars", weight = FontWeight.SemiBold)
                org.famlogic.core.ui.FamChoiceRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    for (n in KudosWords.starChoices) FamChoice("$n", s.stars == n, { model.stars(n) })
                }
                val who = if (s.to.isNotEmpty()) nameOf(s.to) else "they"
                Row(verticalAlignment = Alignment.CenterVertically) {
                    FamSwitch(s.private, model::private, "Only $who and I can see this")
                    FamText("Only $who and I can see this")
                }
                FamText(KudosWords.visibility(s.private) + " " + KudosWords.STARS_NOTE, style = FamTextStyle.Hint, color = c.muted)
                FamButton("Send thank-you", model::give, busy = s.busy, enabled = s.canSend)
            }
            if (!s.loaded) FamText("Loading", color = c.muted)
            else {
                if (s.waiting.isNotEmpty()) {
                    FamText("Stars waiting for approval", style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.semantics { heading() })
                    for (k in s.waiting) Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
                        FamText("${nameOf(k.fromMemberId)} to ${nameOf(k.toMemberId)}: ${KudosWords.stars(k.stars)}" + (if (k.note.isNotEmpty()) ". ${k.note}" else ""))
                        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                            FamButton("Give the stars", { model.approve(k) })
                            FamButton("Do not give", { model.decline(k) }, kind = ButtonKind.Secondary)
                        }
                    }
                }
                FamText("My thank-yous", style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.semantics { heading() })
                if (s.mine.isEmpty()) FamText(KudosWords.NONE_YET, color = c.muted)
                for (k in s.mine) Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
                    FamText("${nameOf(k.fromMemberId)} to ${nameOf(k.toMemberId)}: ${k.note}")
                    val line = (if (k.`private`) "Private. " else "") + KudosWords.starText(k)
                    if (line.isNotBlank()) FamText(line, style = FamTextStyle.Hint, color = c.muted)
                    if (k.canDecide && k.status == org.famlogic.core.api.models.Kudos.Status.credited) {
                        if (s.reversing == k.id) {
                            FamField("Why correct these stars", s.reason, model::reason)
                            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                                FamButton("Take the stars back", { model.reverse(k) }, enabled = s.reason.isNotBlank())
                                FamButton("Cancel", model::cancelReverse, kind = ButtonKind.Secondary)
                            }
                        } else FamButton("Correct the stars", { model.startReverse(k) }, kind = ButtonKind.Secondary)
                    }
                }
            }
        }
    }
}
