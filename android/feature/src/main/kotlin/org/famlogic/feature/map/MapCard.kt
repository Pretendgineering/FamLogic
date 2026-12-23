package org.famlogic.feature.map

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.rememberCoroutineScope
import kotlinx.coroutines.delay
import kotlinx.coroutines.launch
import org.famlogic.core.map.PositionWords
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.api.models.LocationSettings
import org.famlogic.core.map.MapModel
import org.famlogic.core.map.MapWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * Map: who is sharing with me, my own sharing choices and who can see me, and saved places. Position is worded as
 * text first so a failed or absent map never hides useful status. Nothing here reads this phone's location.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MapCard(model: MapModel, phone: PhoneLocation = NoPhoneLocation) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val scope = rememberCoroutineScope()
    val active = s.settings?.sharing == true
    // While sharing is on, this phone sends where it is every minute for as long as this screen is open.
    LaunchedEffect(active, phone.allowed) {
        if (active && phone.allowed) while (true) { model.report(phone.fix()); delay(60_000) }
    }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Map", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.note.isNotEmpty()) FamBanner(BannerKind.Info, s.note)

        if (active) {
            FamBanner(BannerKind.Info, "Sharing is on. This phone sends where you are while this screen is open." + if (s.sentLine.isNotEmpty()) " ${s.sentLine}" else "")
        }
        if (s.settings?.enabled == true && !phone.allowed) {
            FamText("Where this phone is", weight = FontWeight.SemiBold)
            FamText(PositionWords.WHY, style = FamTextStyle.Hint, color = c.muted)
            FamButton("Allow location", phone::ask)
        }

        val tiles = s.services?.takeIf { it.tiles }
        val points = s.places.mapNotNull { pl -> pl.centre?.let { org.famlogic.core.map.MapPoint(it.lat, it.lng, pl.name) } } + s.people.mapNotNull { p -> p.position?.let { org.famlogic.core.map.MapPoint(it.lat, it.lng, model.name(p.membershipId)) } }
        if (tiles != null && points.isNotEmpty()) MapPicture(points, tiles.tileUrl, tiles.attribution)

        FamText("Sharing with me", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.loaded && s.people.isEmpty()) FamText("No people sharing with you yet.", style = FamTextStyle.Hint, color = c.muted)
        for (p in s.people) {
            FamText(model.name(p.membershipId), weight = FontWeight.SemiBold)
            val bits = listOf(MapWords.stateLine(p), MapWords.whereLine(p, s.places), MapWords.batteryLine(p)).filter { it.isNotEmpty() }
            FamText(bits.joinToString(". "), style = FamTextStyle.Hint, color = c.muted)
        }

        s.draft?.let { d -> Sharing(model, d, phone) }

        FamText("Places", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.loaded && s.places.isEmpty()) FamText("No saved places yet.", style = FamTextStyle.Hint, color = c.muted)
        for (pl in s.places) {
            FamText(pl.name, weight = FontWeight.SemiBold)
            FamText(MapWords.placeLine(pl), style = FamTextStyle.Hint, color = c.muted)
            if (pl.canEdit) FamButton("Remove ${pl.name}", { model.removePlace(pl) }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
        }
        val adding = s.adding
        if (adding == null) FamButton("Add a place", model::startPlace, kind = ButtonKind.Secondary) else {
            FamText("Add a place", weight = FontWeight.SemiBold)
            FamField("Name", adding.name, { model.editPlace(adding.copy(name = it.take(60))) })
            FamField("Latitude", adding.lat, { model.editPlace(adding.copy(lat = it)) }, keyboardType = KeyboardType.Decimal)
            FamField("Longitude", adding.lng, { model.editPlace(adding.copy(lng = it)) }, keyboardType = KeyboardType.Decimal)
            if (s.services?.search == true) {
                FamField("Search for an address", adding.query, { model.editPlace(adding.copy(query = it.take(200))) })
                FamButton("Find address", model::find, kind = ButtonKind.Secondary, enabled = adding.query.trim().length >= 3)
                if (s.findNote.isNotEmpty()) FamText(s.findNote, style = FamTextStyle.Hint, color = c.muted)
                for (r in s.found) FamButton(r.name, { model.pick(r) }, kind = ButtonKind.Secondary)
                FamText("Only the words you type are sent to the address search service.", style = FamTextStyle.Hint, color = c.muted)
            }
            if (phone.allowed) FamButton("Use where I am now", { scope.launch { model.useHere(phone.fix()) } }, kind = ButtonKind.Secondary)
            FamField("Radius in metres, 25 to 5000", adding.radius, { model.editPlace(adding.copy(radius = it.filter(Char::isDigit).take(4))) }, keyboardType = KeyboardType.Number)
            FamChoice("Share this place with the group", adding.shared, { model.editPlace(adding.copy(shared = !adding.shared)) })
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save place", model::savePlace, busy = s.busy == "place", enabled = adding.ready() && s.busy.isEmpty())
                FamButton("Cancel", model::cancelPlace, kind = ButtonKind.Secondary)
            }
        }
        PrivateZones(model, phone)
    }
}

/** Private zones: places where I show less than I normally share. Only I ever see this list. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PrivateZones(model: MapModel, phone: PhoneLocation) {
    val s by model.state.collectAsState()
    val scope = rememberCoroutineScope()
    val c = Fam.colors
    FamText("Private zones", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText("Inside a private zone, people see less of you than you normally share. Only you can see this list. Where zones overlap, the most private one applies.", style = FamTextStyle.Hint, color = c.muted)
    if (s.loaded && s.zones.isEmpty()) FamText("No private zones yet.", style = FamTextStyle.Hint, color = c.muted)
    for (z in s.zones) {
        FamText(z.name, weight = FontWeight.SemiBold)
        FamText(org.famlogic.core.map.ZoneWords.line(z), style = FamTextStyle.Hint, color = c.muted)
        FamButton("Remove ${z.name}", { model.removeZone(z) }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
    }
    val d = s.zone
    if (d == null) { FamButton("Add a private zone", model::startZone, kind = ButtonKind.Secondary); return }
    FamText("Add a private zone", weight = FontWeight.SemiBold)
    FamField("Zone name", d.name, { model.editZone(d.copy(name = it.take(60))) })
    FamField("Zone latitude", d.lat, { model.editZone(d.copy(lat = it)) }, keyboardType = KeyboardType.Decimal)
    FamField("Zone longitude", d.lng, { model.editZone(d.copy(lng = it)) }, keyboardType = KeyboardType.Decimal)
    if (phone.allowed) FamButton("Use where I am now for the zone", { scope.launch { model.useHere(phone.fix()) } }, kind = ButtonKind.Secondary)
    FamField("Zone radius in metres, 25 to 5000", d.radius, { model.editZone(d.copy(radius = it.filter(Char::isDigit).take(4))) }, keyboardType = KeyboardType.Number)
    FamText("Inside it, people see", weight = FontWeight.SemiBold)
    for ((id, label) in org.famlogic.core.map.ZoneWords.modes) FamChoice(label, d.mode == id, { model.editZone(d.copy(mode = id)) })
    if (d.mode == "status") FamField("The words", d.status, { model.editZone(d.copy(status = it.take(60))) })
    FamDateTimeField("Ends at (leave empty for always)", d.until, { model.editZone(d.copy(until = it)) })
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Add private zone", model::saveZone, busy = s.busy == "zone", enabled = d.ready() && s.busy.isEmpty())
        FamButton("What would people see here", model::previewZone, kind = ButtonKind.Secondary)
        FamButton("Cancel", model::cancelZone, kind = ButtonKind.Secondary)
    }
    if (s.zonePreview.isNotEmpty()) FamText(s.zonePreview, style = FamTextStyle.Hint, color = c.muted)
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Sharing(model: MapModel, d: LocationSettings, phone: PhoneLocation) {
    val s by model.state.collectAsState()
    val scope = rememberCoroutineScope()
    val set = s.settings
    val c = Fam.colors
    FamText("My sharing", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    if (set != null) FamText(MapWords.sharingLine(set, s.viewers.size), style = FamTextStyle.Hint, color = c.muted)
    FamChoice("Share my position with this group", d.enabled, { model.draft { it.copy(enabled = !it.enabled) } })
    if (d.enabled) {
        FamText("Who can see it", weight = FontWeight.SemiBold)
        FamChoice("Only the people I choose", d.audience == LocationSettings.Audience.selected, { model.draft { it.copy(audience = LocationSettings.Audience.selected) } })
        FamChoice("Everyone in this group", d.audience == LocationSettings.Audience.everyone, { model.draft { it.copy(audience = LocationSettings.Audience.everyone) } })
        if (d.audience == LocationSettings.Audience.selected) for (m in model.others) {
            FamChoice(m.displayName, m.membershipId in d.viewers, { model.toggleViewer(m.membershipId, m.membershipId !in d.viewers) })
        }
        FamChoice("Also share my battery level and whether it is charging, with the same people", d.battery == true, { model.draft { it.copy(battery = d.battery != true) } })
        FamText("How closely", weight = FontWeight.SemiBold)
        for ((p, label) in listOf(LocationSettings.Precision.exact to "Exactly", LocationSettings.Precision.approximate to "To about 1 km", LocationSettings.Precision.city to "To about 11 km (city only)")) {
            FamChoice(label, d.precision == p, { model.draft { it.copy(precision = p) } })
        }
        FamText("For how long", weight = FontWeight.SemiBold)
        FamChoice("Until I turn it off", d.mode == LocationSettings.Mode.indefinite, { model.draft { it.copy(mode = LocationSettings.Mode.indefinite) } })
        FamChoice("Until a time I choose", d.mode == LocationSettings.Mode.until, { model.draft { it.copy(mode = LocationSettings.Mode.until) } })
        if (d.mode == LocationSettings.Mode.until) FamDateTimeField("Until", s.untilText, model::typeUntil)
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Save sharing choices", model::saveSharing, busy = s.busy == "save", enabled = s.busy.isEmpty())
        if (set?.enabled == true) {
            if (MapWords.paused(set)) FamButton("Resume sharing", { model.pause(0) }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
            else {
                FamButton("Pause for an hour", { model.pause(60) }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
                FamButton("Pause for 4 hours", { model.pause(240) }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
            }
            if (phone.allowed) FamButton("Send my position now", { scope.launch { model.report(phone.fix()) } }, kind = ButtonKind.Secondary, enabled = s.busy.isEmpty())
        }
    }
    if (set?.sharing == true) {
        FamText("Who can see me now", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.viewers.isEmpty()) FamText("Nobody.", style = FamTextStyle.Hint, color = c.muted)
        for (v in s.viewers) FamText("${model.name(v.membershipId)} ${MapWords.precisionWords(v.precision.value)}")
    }
}
