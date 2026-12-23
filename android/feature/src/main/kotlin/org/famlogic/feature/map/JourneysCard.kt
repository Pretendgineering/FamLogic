package org.famlogic.feature.map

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
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.api.models.Place
import org.famlogic.core.map.JourneyWords
import org.famlogic.core.map.JourneysModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Journeys: "I am leaving now" with a destination, who is told and my own estimate. Nobody told ever sees where I am. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun JourneysCard(model: JourneysModel, places: List<Place>) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Journeys", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)

        FamText("Leaving now", weight = FontWeight.SemiBold)
        FamText("Where to", style = FamTextStyle.Hint, color = c.muted)
        FamChoice("Type a name", s.placeId.isEmpty(), { model.placeId("") })
        for (p in places) FamChoice(p.name, s.placeId == p.id, { model.placeId(p.id) })
        if (s.placeId.isEmpty()) FamField("Destination", s.destination, model::destination)
        FamField("My estimate in minutes, if I know", s.minutes, model::minutes, keyboardType = KeyboardType.Number)
        if (model.others.isNotEmpty()) {
            FamText("Who is told", weight = FontWeight.SemiBold)
            for (m in model.others) {
                FamText(m.displayName)
                val now = s.choices[m.membershipId] ?: "none"
                for ((id, label) in JourneyWords.choices) FamChoice("$label (${m.displayName})", now == id, { model.choose(m.membershipId, id) })
            }
            FamText("Nobody you tell here ever sees where you are.", style = FamTextStyle.Hint, color = c.muted)
        }
        FamButton("I am leaving now", model::start, busy = s.busy == "start", enabled = model.ready(s) && s.busy.isEmpty())
        FamField("Name this trip to save it", s.tripName, model::tripName)
        FamButton("Save trip", model::saveTrip, kind = ButtonKind.Secondary, enabled = model.ready(s) && s.tripName.isNotBlank() && s.busy.isEmpty())

        FamText("My journeys", weight = FontWeight.SemiBold)
        if (s.loaded && s.mine.isEmpty()) FamText("No journeys under way.", style = FamTextStyle.Hint, color = c.muted)
        for (j in s.mine) {
            FamText(j.destination, weight = FontWeight.SemiBold)
            FamText(JourneyWords.etaWords(j.etaAt, j.etaState.value) + ". " + JourneyWords.told(j, model::name), style = FamTextStyle.Hint, color = c.muted)
            FamField("New estimate in minutes (${j.destination})", s.newEta[j.id] ?: "", { model.newEta(j.id, it) }, keyboardType = KeyboardType.Number)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Update estimate", { model.updateEta(j) }, kind = ButtonKind.Secondary, enabled = (s.newEta[j.id]?.toIntOrNull() ?: 0) > 0 && s.busy.isEmpty())
                FamButton("I got to ${j.destination}", { model.arrive(j) }, enabled = s.busy.isEmpty())
                FamButton("Cancel journey to ${j.destination}", { model.cancel(j) }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
            }
        }

        FamText("Coming to me", weight = FontWeight.SemiBold)
        if (s.loaded && s.incoming.isEmpty()) FamText("No journeys coming to you.", style = FamTextStyle.Hint, color = c.muted)
        for (j in s.incoming) {
            FamText("${j.traveller} is going to ${j.destination}.")
            FamText(JourneyWords.etaWords(j.etaAt, j.etaState), style = FamTextStyle.Hint, color = c.muted)
        }

        FamText("Saved trips", weight = FontWeight.SemiBold)
        if (s.loaded && s.saved.isEmpty()) FamText("No saved trips yet.", style = FamTextStyle.Hint, color = c.muted)
        for (t in s.saved) {
            FamText(t.name, weight = FontWeight.SemiBold)
            FamText("to ${t.destination}", style = FamTextStyle.Hint, color = c.muted)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Start ${t.name}", { model.startSaved(t) }, enabled = s.busy.isEmpty())
                FamButton("Remove ${t.name}", { model.removeSaved(t) }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
            }
        }
    }
}
