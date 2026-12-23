package org.famlogic.feature.maintenance

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.text.font.FontWeight
import androidx.compose.ui.text.input.KeyboardType
import org.famlogic.core.api.models.CreateMaintenanceAssetRequest
import org.famlogic.core.api.models.MaintenanceMeter
import org.famlogic.core.api.models.MaintenanceMeterInput
import org.famlogic.core.maintenance.MaintenanceForm
import org.famlogic.core.maintenance.MaintenanceModel
import org.famlogic.core.maintenance.MaintenanceWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Maintenance, in the Groups tab as on the web: assets, what is due, what was done. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun MaintenanceCard(model: MaintenanceModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    // Adding an asset needs the Maintenance rule's create_shared; the server refuses it otherwise.
    val canAdd = org.famlogic.feature.shell.LocalMay.current("maintenance", "create_shared")
    FamCard(title = "Maintenance") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        val d = s.detail
        when {
            s.loading -> FamSkeleton(lines = 3)
            s.form != null -> MaintenanceFormView(model, s.form!!, d?.asset?.meters ?: emptyList(), s.busy, d?.spend?.visible == true, s.assets)
            d != null -> {
                FamText(d.asset.name, style = FamTextStyle.Card)
                FamText(MaintenanceWords.assetLine(d.asset), style = FamTextStyle.Hint, color = c.muted)
                FamText("Due", weight = FontWeight.SemiBold)
                if (d.due.isEmpty()) FamText("Nothing planned yet.", style = FamTextStyle.Hint, color = c.muted)
                for (x in d.due) {
                    FamText(MaintenanceWords.dueLine(x, d.asset.meters), weight = if (x.overdue) FontWeight.Bold else FontWeight.Normal)
                    if (x.rule.effectiveUntil.isEmpty()) FamButton("Change schedule", { model.startChange(x.rule) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Change schedule of ${x.rule.title}" })
                }
                if (s.features.isNotEmpty() || d.asset.kind == org.famlogic.core.api.models.MaintenanceAsset.Kind.home) {
                    FamText("What the home has", weight = FontWeight.SemiBold)
                    FamText("Ticking something plans its upkeep once. Unticking stops new reminders and keeps the history.", style = FamTextStyle.Hint, color = c.muted)
                    for (f in s.features) Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        FamCheckbox(f.ticked, { model.tick(f.id, !f.ticked) }, label = f.label)
                        FamText(f.label, modifier = Modifier.weight(1f))
                    }
                }
                if (d.asset.kind == org.famlogic.core.api.models.MaintenanceAsset.Kind.home) {
                    FamText("Collection days", weight = FontWeight.SemiBold)
                    if (s.binDays.isEmpty()) FamText("Add trash, recycling or garden waste days to keep them on the calendar.", style = FamTextStyle.Hint, color = c.muted)
                    for (b in s.binDays) {
                        FamText(MaintenanceWords.binLine(b))
                        FamButton("Stop", { model.stopBinDay(b) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Stop ${b.name}" })
                    }
                    FamButton("Add a collection day", { model.startBinDay() }, kind = ButtonKind.Secondary)
                }
                s.fuel?.let { fuel ->
                    FamText("Fuel and mileage", weight = FontWeight.SemiBold)
                    if (fuel.intervals.isEmpty()) FamText(fuel.note, style = FamTextStyle.Hint, color = c.muted)
                    for (iv in fuel.intervals) FamText(MaintenanceWords.fuelLine(iv))
                    MaintenanceWords.lastFill(fuel)?.let { FamText(it, style = FamTextStyle.Hint, color = c.muted) }
                    FamButton("Log a fill-up", { model.startFill() }, kind = ButtonKind.Secondary)
                }
                s.card?.let { card ->
                    FamText("Driver card and glovebox sheet", weight = FontWeight.SemiBold)
                    if (s.cardHeld) FamText("Held on this device. Shown as last saved.", style = FamTextStyle.Hint, color = c.muted)
                    if (card.fields.isEmpty()) FamText("Nothing on the card yet. Choose what a driver sees offline and what prints for the glovebox.", style = FamTextStyle.Hint, color = c.muted)
                    for (f in card.fields) {
                        FamText("${f.label}: ${f.value}" + (if (f.sensitive) " (private)" else ""))
                        val where = listOfNotNull(if (f.onCard) "on card" else null, if (f.onSheet) "on sheet" else null).joinToString(", ")
                        if (where.isNotEmpty() && !s.cardHeld) FamText(where, style = FamTextStyle.Hint, color = c.muted)
                    }
                    if (!s.cardHeld) FamButton("Edit the card", { model.startCard() }, kind = ButtonKind.Secondary)
                }
                FamText("Expires", weight = FontWeight.SemiBold)
                if (s.renewals.isEmpty()) FamText("Nothing recorded. Add registration, insurance, a warranty or an inspection to be reminded before it runs out.", style = FamTextStyle.Hint, color = c.muted)
                for (r in s.renewals) {
                    FamText("${r.title}: ${r.expires}")
                    FamButton("Renew", { model.startRenew(r) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Renew ${r.title}" })
                }
                FamButton("Add something that expires", { model.startRenewal() }, kind = ButtonKind.Secondary)
                FamText("Documents", weight = FontWeight.SemiBold)
                FamField("Search documents", s.docQuery, model::typeDocQuery)
                FamButton("Search", { model.searchDocuments() }, kind = ButtonKind.Secondary)
                if (s.documents.isEmpty()) FamText("Keep manuals, warranties, receipts and links here.", style = FamTextStyle.Hint, color = c.muted)
                val links = LocalUriHandler.current
                for (doc in s.documents) {
                    FamText("${doc.title} (${doc.category.value})")
                    if (doc.url.isNotEmpty()) FamButton("Open", { runCatching { links.openUri(doc.url) } }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Open ${doc.title}" })
                }
                FamButton("Add a document", { model.startDocument() }, kind = ButtonKind.Secondary)
                FamText("History", weight = FontWeight.SemiBold)
                if (d.history.isEmpty()) FamText("No service logged yet.", style = FamTextStyle.Hint, color = c.muted)
                for (e in d.history) FamText(MaintenanceWords.historyLine(e))
                MaintenanceWords.spend(d)?.let { FamText(it, style = FamTextStyle.Hint, color = c.muted) }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("Log a service", { model.startService() }, kind = ButtonKind.Secondary)
                    if (d.asset.meters.isNotEmpty()) FamButton("Record a reading", { model.startReading() }, kind = ButtonKind.Secondary)
                    FamButton("Plan a job", { model.startRule() }, kind = ButtonKind.Secondary)
                    FamButton("Change", { model.startEdit() }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Change ${d.asset.name}" })
                    FamButton("All assets", { model.allAssets() }, kind = ButtonKind.Secondary)
                }
            }
            s.assets.isEmpty() -> {
                FamText(if (canAdd) "Nothing here yet. Add the house, the car or an appliance to keep its service history and see what is due." else "Nothing here yet.", color = c.muted)
                if (canAdd) FamButton("Add an asset", { model.startAsset() })
            }
            else -> {
                for (a in s.assets) FamChoice(a.name, selected = false, onSelect = { model.openAsset(a) }, hint = MaintenanceWords.assetLine(a))
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    if (canAdd) FamButton("Add an asset", { model.startAsset() }, kind = ButtonKind.Secondary)
                    FamButton("All documents", { model.showLibrary() }, kind = ButtonKind.Secondary)
                    if (s.archived.isNotEmpty()) FamButton(if (s.showArchived) "Hide archived" else "Archived (${s.archived.size})", { model.toggleArchived() }, kind = ButtonKind.Secondary)
                }
                if (s.showArchived) for (a in s.archived) {
                    FamText("${a.name} \u00B7 ${MaintenanceWords.assetLine(a)}")
                    FamButton("Bring back", { model.setArchived(a, false) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Bring back ${a.name}" })
                }
                s.library?.let { lib ->
                    FamText("All documents", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                    FamField("Search all documents", s.libQuery, model::typeLibQuery)
                    FamButton("Search", { model.showLibrary() }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Search all documents now" })
                    if (lib.isEmpty()) FamText("No documents match.", style = FamTextStyle.Hint, color = c.muted)
                    val links = LocalUriHandler.current
                    for (doc in lib) {
                        val where = doc.assets.mapNotNull { id -> s.assets.firstOrNull { it.id == id }?.name }.joinToString(", ")
                        FamText("${doc.title} (${doc.category.value})" + (if (where.isNotEmpty()) " \u00B7 $where" else "") + (if (doc.tags.isNotEmpty()) " \u00B7 ${doc.tags.joinToString(", ")}" else ""))
                        if (doc.url.isNotEmpty()) FamButton("Open", { runCatching { links.openUri(doc.url) } }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Open ${doc.title}" })
                    }
                    FamButton("Close documents", { model.closeLibrary() }, kind = ButtonKind.Secondary)
                }
            }
        }
    }
}

@Composable
private fun MeterChoice(meters: List<MaintenanceMeter>, chosen: String, onChoose: (String) -> Unit) {
    FamText("Meter", weight = FontWeight.SemiBold)
    for (m in meters) FamChoice("${m.name} (${m.unit.value})", selected = chosen == m.id, onSelect = { onChoose(m.id) })
}

@Composable
private fun MaintenanceFormView(model: MaintenanceModel, form: MaintenanceForm, meters: List<MaintenanceMeter>, busy: Boolean, canSeeCosts: Boolean, assets: List<org.famlogic.core.api.models.MaintenanceAsset> = emptyList()) {
    val ok = model.canSave(form)
    when (form) {
        is MaintenanceForm.Asset -> {
            FamText("Add an asset", style = FamTextStyle.Card)
            FamText("Kind", weight = FontWeight.SemiBold)
            for (k in CreateMaintenanceAssetRequest.Kind.entries) FamChoice(k.value.replaceFirstChar { it.uppercase() }, selected = form.kind == k, onSelect = { model.edit(form.copy(kind = k)) })
            FamField("Name", form.name, { model.edit(form.copy(name = it.take(100))) })
            FamField("Where it is", form.location, { model.edit(form.copy(location = it.take(100))) })
            FamField("Meter, if it has one (odometer, engine hours)", form.meterName, { model.edit(form.copy(meterName = it.take(60))) })
            if (form.meterName.isNotBlank()) {
                FamText("Counts in", weight = FontWeight.SemiBold)
                for (u in MaintenanceMeterInput.Unit.entries) FamChoice(MaintenanceWords.unitLabel(u), selected = form.unit == u, onSelect = { model.edit(form.copy(unit = u)) })
            }
            Buttons(model, "Add", ok, busy)
        }
        is MaintenanceForm.Service -> {
            FamText("Log a service", style = FamTextStyle.Card)
            FamField("What was done", form.title, { model.edit(form.copy(title = it.take(200))) })
            FamDateTimeField("Date (blank for today)", form.date, { model.edit(form.copy(date = it)) }, dateOnly = true)
            if (meters.isNotEmpty()) {
                MeterChoice(meters, form.meterId) { model.edit(form.copy(meterId = it)) }
                FamField("Reading, if you have it", form.reading, { model.edit(form.copy(reading = it)) }, keyboardType = KeyboardType.Decimal)
            }
            if (canSeeCosts) {
                FamField("Cost", form.cost, { model.edit(form.copy(cost = it)) }, keyboardType = KeyboardType.Decimal)
                FamText("This is an", weight = FontWeight.SemiBold)
                FamChoice("expense that was paid", selected = !form.estimate, onSelect = { model.edit(form.copy(estimate = false)) })
                FamChoice("estimate", selected = form.estimate, onSelect = { model.edit(form.copy(estimate = true)) })
            }
            FamField("Notes", form.notes, { model.edit(form.copy(notes = it.take(1000))) })
            Buttons(model, "Save", ok, busy)
        }
        is MaintenanceForm.Edit -> {
            FamText("Change this asset", style = FamTextStyle.Card)
            FamField("Name", form.name, { model.edit(form.copy(name = it.take(120))) })
            val homes = assets.filter { it.kind == org.famlogic.core.api.models.MaintenanceAsset.Kind.home }
            if (homes.isNotEmpty() && model.state.value.detail?.asset?.kind != org.famlogic.core.api.models.MaintenanceAsset.Kind.home) {
                FamText("Which home", weight = FontWeight.SemiBold)
                FamChoice("Not tied to a home", form.parent.isEmpty(), { model.edit(form.copy(parent = "")) })
                for (h in homes) FamChoice(h.name, form.parent == h.id, { model.edit(form.copy(parent = h.id)) })
            }
            FamField("Where it is", form.location, { model.edit(form.copy(location = it.take(120))) })
            FamText("Its history, schedules and documents stay with it.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            model.state.value.detail?.asset?.let { a -> FamButton("Archive", { model.setArchived(a, true) }, kind = ButtonKind.Secondary, enabled = !busy, modifier = Modifier.semantics { contentDescription = "Archive ${a.name}" }) }
            Buttons(model, "Save", ok, busy)
        }
        is MaintenanceForm.Reading -> {
            FamText("Record a reading", style = FamTextStyle.Card)
            MeterChoice(meters, form.meterId) { model.edit(form.copy(meterId = it)) }
            FamField("Reading", form.value, { model.edit(form.copy(value = it)) }, keyboardType = KeyboardType.Decimal)
            FamChoice("The meter was replaced or corrected (adds no use)", selected = form.baseline, onSelect = { model.edit(form.copy(baseline = !form.baseline)) })
            Buttons(model, "Save", ok, busy)
        }
        is MaintenanceForm.Bin -> {
            FamText("Add a collection day", style = FamTextStyle.Card)
            FamField("What is collected (Trash, Recycling, Garden waste)", form.name, { model.edit(form.copy(name = it.take(80))) })
            FamDateTimeField("Next collection date", form.start, { model.edit(form.copy(start = it)) }, dateOnly = true)
            FamText("Repeats", weight = FontWeight.SemiBold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (n in listOf(1, 2, 3, 4)) FamButton(if (n == 1) "Every week" else "Every $n weeks", { model.edit(form.copy(everyWeeks = n)) }, kind = if (form.everyWeeks == n) ButtonKind.Primary else ButtonKind.Secondary)
            }
            FamText("Calendar", weight = FontWeight.SemiBold)
            for (cal in model.state.collectAsState().value.calendarChoices) FamChoice(cal.name, form.calendar == cal.id, { model.edit(form.copy(calendar = cal.id)) })
            FamText("Reminder", weight = FontWeight.SemiBold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for ((label, m) in listOf("None" to 0, "6 pm the evening before" to 360, "Noon the day before" to 720)) FamButton(label, { model.edit(form.copy(reminderMinutes = m)) }, kind = if (form.reminderMinutes == m) ButtonKind.Primary else ButtonKind.Secondary)
            }
            Buttons(model, "Add", ok, busy)
        }
        is MaintenanceForm.Fill -> {
            FamText("Log a fill-up", style = FamTextStyle.Card)
            FamField("Quantity", form.quantity, { model.edit(form.copy(quantity = it)) }, keyboardType = KeyboardType.Decimal)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for ((label, u) in listOf("Litres" to org.famlogic.core.api.models.LogFillUpRequest.Unit.l, "US gallons" to org.famlogic.core.api.models.LogFillUpRequest.Unit.gal_us, "UK gallons" to org.famlogic.core.api.models.LogFillUpRequest.Unit.gal_uk))
                    FamButton(label, { model.edit(form.copy(unit = u)) }, kind = if (form.unit == u) ButtonKind.Primary else ButtonKind.Secondary)
            }
            if (meters.isNotEmpty()) FamField("Meter reading", form.reading, { model.edit(form.copy(reading = it)) }, keyboardType = KeyboardType.Decimal)
            FamField("Price paid", form.total, { model.edit(form.copy(total = it)) }, keyboardType = KeyboardType.Decimal)
            FamChoice("Filled the tank", form.full, { model.edit(form.copy(full = !form.full)) })
            Buttons(model, "Save", ok, busy)
        }
        is MaintenanceForm.Card -> {
            FamText("Driver card and glovebox sheet", style = FamTextStyle.Card)
            FamText("A line shows on the card or the sheet only where you tick it. Mark a line private for things like the VIN.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            form.lines.forEachIndexed { i, f ->
                FamField("Label ${i + 1}", f.label, { v -> model.cardLines { l -> l.mapIndexed { j, x -> if (j == i) x.copy(label = v.take(60)) else x } } })
                FamField("Value ${i + 1}", f.value, { v -> model.cardLines { l -> l.mapIndexed { j, x -> if (j == i) x.copy(value = v.take(300)) else x } } })
                FamChoice("Private", f.sensitive, { model.cardLines { l -> l.mapIndexed { j, x -> if (j == i) x.copy(sensitive = !x.sensitive) else x } } })
                FamChoice("On the card", f.onCard, { model.cardLines { l -> l.mapIndexed { j, x -> if (j == i) x.copy(onCard = !x.onCard) else x } } })
                FamChoice("On the sheet", f.onSheet, { model.cardLines { l -> l.mapIndexed { j, x -> if (j == i) x.copy(onSheet = !x.onSheet) else x } } })
                FamButton("Remove line ${i + 1}", { model.cardLines { l -> l.filterIndexed { j, _ -> j != i } } }, kind = ButtonKind.Secondary)
            }
            FamButton("Add a line", { model.cardLines { it + org.famlogic.core.api.models.VehicleCardField("", "", "", false, false, false) } }, kind = ButtonKind.Secondary)
            Buttons(model, "Save", ok, busy)
        }
        is MaintenanceForm.Renewal -> {
            FamText("Add something that expires", style = FamTextStyle.Card)
            FamText("Kind", weight = FontWeight.SemiBold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (k in org.famlogic.core.api.models.AddMaintenanceRenewalRequest.Kind.values()) FamButton(k.value.replaceFirstChar(Char::uppercase), { model.edit(form.copy(kind = k)) }, kind = if (form.kind == k) ButtonKind.Primary else ButtonKind.Secondary)
            }
            FamField("Name", form.title, { model.edit(form.copy(title = it.take(200))) })
            FamDateTimeField("Expires", form.expires, { model.edit(form.copy(expires = it)) }, dateOnly = true)
            Buttons(model, "Add", ok, busy)
        }
        is MaintenanceForm.Change -> {
            FamText("Change ${form.rule.title}", style = FamTextStyle.Card)
            FamText("The new schedule starts on the date you choose and counts from it. Reminders already made, and everything done so far, stay as they are.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            FamField("Every how many days", form.everyDays, { model.edit(form.copy(everyDays = it.filter(Char::isDigit).take(5))) }, keyboardType = KeyboardType.Number)
            if (form.rule.meter.isNotEmpty()) FamField("Or every how much use", form.everyMeter, { model.edit(form.copy(everyMeter = it)) }, keyboardType = KeyboardType.Decimal)
            FamDateTimeField("Starts on", form.effectiveFrom, { model.edit(form.copy(effectiveFrom = it)) }, dateOnly = true)
            org.famlogic.core.ui.FamSeasonField(form.seasonFrom, form.seasonTo) { a, b -> model.edit(form.copy(seasonFrom = a, seasonTo = b)) }
            Buttons(model, "Change", ok, busy)
        }
        is MaintenanceForm.Renew -> {
            FamText("Renew ${form.renewal.title}", style = FamTextStyle.Card)
            FamDateTimeField("New expiry", form.expires, { model.edit(form.copy(expires = it)) }, dateOnly = true)
            Buttons(model, "Renew", ok, busy)
        }
        is MaintenanceForm.Document -> {
            FamText("Add a document", style = FamTextStyle.Card)
            FamText("Kind", weight = FontWeight.SemiBold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for (k in org.famlogic.core.api.models.AddMaintenanceDocumentRequest.Category.values()) FamButton(k.value.replaceFirstChar(Char::uppercase), { model.edit(form.copy(category = k)) }, kind = if (form.category == k) ButtonKind.Primary else ButtonKind.Secondary)
            }
            FamField("Name", form.title, { model.edit(form.copy(title = it.take(200))) })
            FamField("A web address", form.url, { model.edit(form.copy(url = it.trim())) }, keyboardType = KeyboardType.Uri)
            Buttons(model, "Keep", ok, busy)
        }
        is MaintenanceForm.Rule -> {
            FamText("Plan a job", style = FamTextStyle.Card)
            FamField("Job (oil change, filter, service)", form.title, { model.edit(form.copy(title = it.take(200))) })
            FamField("Every how many days", form.everyDays, { model.edit(form.copy(everyDays = it.filter(Char::isDigit).take(5))) }, keyboardType = KeyboardType.Number)
            if (meters.isNotEmpty()) {
                MeterChoice(meters, form.meterId) { model.edit(form.copy(meterId = it)) }
                FamField("Or every how much use", form.everyMeter, { model.edit(form.copy(everyMeter = it)) }, keyboardType = KeyboardType.Decimal)
            }
            org.famlogic.core.ui.FamSeasonField(form.seasonFrom, form.seasonTo) { a, b -> model.edit(form.copy(seasonFrom = a, seasonTo = b)) }
            Buttons(model, "Save", ok, busy)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Buttons(model: MaintenanceModel, save: String, ok: Boolean, busy: Boolean) {
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Cancel", { model.cancel() }, kind = ButtonKind.Secondary)
        FamButton(save, { model.save() }, busy = busy, enabled = ok && !busy)
    }
}
