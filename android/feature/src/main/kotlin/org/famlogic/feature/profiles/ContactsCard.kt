package org.famlogic.feature.profiles

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.clickable
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.platform.LocalUriHandler
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Contact
import org.famlogic.core.api.models.ContactDetail
import org.famlogic.core.profiles.ContactEditing
import org.famlogic.core.profiles.ContactsModel
import org.famlogic.core.profiles.ContactsState
import org.famlogic.core.profiles.DetailRow
import org.famlogic.core.profiles.ImportDraft
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamSwitch
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

private val kindLabels = listOf(ContactDetail.Kind.phone to "Phone", ContactDetail.Kind.email to "Email", ContactDetail.Kind.address to "Address", ContactDetail.Kind.other to "Other")

/** Contacts: the vet, the plumber, the neighbour. Personal unless shared. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ContactsCard(model: ContactsModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val context = LocalContext.current
    var pending by remember { mutableStateOf("") }
    val create = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("text/vcard")) { uri ->
        if (uri != null) runCatching { context.contentResolver.openOutputStream(uri)?.use { it.write(pending.toByteArray()) } }
    }
    val pick = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        runCatching { context.contentResolver.openInputStream(uri)?.use { it.readBytes().decodeToString() } ?: error("no stream") }
            .onSuccess(model::fileChosen).onFailure { model.fileProblem() }
    }
    LaunchedEffect(s.export) {
        val (name, text) = s.export ?: return@LaunchedEffect
        pending = text
        create.launch(name)
        model.exported()
    }
    LaunchedEffect(s.list, s.open) { s.list.forEach(model::loadPhoto); s.open?.let(model::loadPhoto) }
    s.editing?.let { ContactEditor(it, s, model); return }
    s.importing?.let { ImportCard(it, s, model) { pick.launch(arrayOf("text/vcard", "text/x-vcard", "text/*", "*/*")) }; return }
    FamCard(title = "Contacts") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        val open = s.open
        when {
            s.loading -> FamSkeleton(lines = 3)
            open != null -> Detail(open, s, model)
            s.list.isEmpty() -> {
                FamText("No contacts yet. Add the vet, the plumber, the neighbour, or bring them in from a phone contacts file.", color = c.muted)
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("New contact", model::startNew)
                    FamButton("Import vCard", model::startImport, kind = ButtonKind.Secondary)
                }
            }
            else -> {
                FamField("Find a contact", s.query, model::query)
                for (x in s.shown) {
                    Row(Modifier.clickable { model.show(x) }.semantics { contentDescription = "Open ${x.name}" }, horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalAlignment = Alignment.CenterVertically) {
                        ContactAvatar(x, s.photos)
                        Column(Modifier.weight(1f)) {
                            FamText(x.name, weight = FontWeight.SemiBold)
                            FamText(listOfNotNull(x.relationship.takeIf { it.isNotEmpty() }, "Emergency".takeIf { x.emergency }, "Only you".takeIf { !x.shared }).joinToString(" \u00B7 "), style = FamTextStyle.Hint, color = c.muted)
                        }
                    }
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("New contact", model::startNew)
                    FamButton("Import vCard", model::startImport, kind = ButtonKind.Secondary)
                }
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Detail(x: Contact, s: ContactsState, model: ContactsModel) {
    val c = Fam.colors
    val links = LocalUriHandler.current
    ContactAvatar(x, s.photos, size = 64)
    FamText(x.name + listOfNotNull("Emergency".takeIf { x.emergency }, "Only you".takeIf { !x.shared }).joinToString("") { " ($it)" }, style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
    val line = listOf(x.relationship, x.organization).filter { it.isNotEmpty() }.joinToString(" \u00B7 ")
    if (line.isNotEmpty()) FamText(line, style = FamTextStyle.Hint, color = c.muted)
    for (d in x.details) {
        FamText(d.label?.takeIf { it.isNotEmpty() } ?: d.kind.value.replaceFirstChar { it.uppercase() }, style = FamTextStyle.Hint, color = c.muted)
        when (d.kind) {
            ContactDetail.Kind.phone -> FamText(d.value, color = c.accent, modifier = Modifier.clickable { runCatching { links.openUri("tel:" + d.value.filter { it.isDigit() || it == '+' }) } })
            ContactDetail.Kind.email -> FamText(d.value, color = c.accent, modifier = Modifier.clickable { runCatching { links.openUri("mailto:" + d.value) } })
            else -> FamText(d.value)
        }
    }
    if (x.links.isNotEmpty()) {
        FamText("Looks after", style = FamTextStyle.Hint, color = c.muted)
        FamText(x.links.joinToString(", ") { id -> s.cards.firstOrNull { it.id == id }?.let { it.preferredName.ifEmpty { it.name } } ?: "A profile" })
    }
    if (x.notes.isNotEmpty()) {
        FamText("My notes", style = FamTextStyle.Hint, color = c.muted)
        FamText(x.notes)
    }
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Change", { model.change(x) }, kind = ButtonKind.Secondary)
        FamButton(if (x.shared) "Make personal" else "Share with the group", { model.share(x) }, kind = ButtonKind.Secondary)
        FamButton("Save as vCard", { model.export(x, false) }, kind = ButtonKind.Secondary)
        if (x.notes.isNotEmpty()) FamButton("Save with my notes", { model.export(x, true) }, kind = ButtonKind.Secondary)
        FamButton("All contacts", { model.show(null) }, kind = ButtonKind.Secondary)
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ContactEditor(e: ContactEditing, s: ContactsState, model: ContactsModel) {
    val f = e.form
    FamCard(title = if (e.contact == null) "New contact" else "Change contact") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        e.contact?.let { c -> PhotoPicker({ ContactAvatar(c, s.photos, size = 72) }, !c.photo.isNullOrEmpty(), s.busy) { model.keepPhoto(c, it) } }
        if (e.similar.isNotEmpty()) {
            FamBanner(BannerKind.Info, "This looks like ${if (e.similar.size == 1) "a contact" else "contacts"} you can already see: ${e.similar.joinToString(", ") { it.name }}. Add it anyway only if it is a different person. Notes are never combined.")
            Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Add anyway", { model.save(true) }, enabled = !s.busy)
                FamButton("Go back", model::goBack, kind = ButtonKind.Secondary)
            }
        }
        FamField("Name", f.name, { model.edit(f.copy(name = it.take(100))) })
        FamField("Organisation", f.organization, { model.edit(f.copy(organization = it.take(100))) })
        FamField("What they are to us (vet, plumber, neighbour)", f.relationship, { model.edit(f.copy(relationship = it.take(60))) })
        FamText("Ways to reach them", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        f.rows.forEachIndexed { i, r ->
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for ((k, label) in kindLabels) FamButton(label, { model.edit(f.copy(rows = f.rows.toMutableList().also { l -> l[i] = r.copy(kind = k) })) }, kind = if (r.kind == k) ButtonKind.Primary else ButtonKind.Secondary)
            }
            FamField("Label ${i + 1}", r.label, { model.edit(f.copy(rows = f.rows.toMutableList().also { l -> l[i] = r.copy(label = it.take(40)) })) })
            FamField("Value ${i + 1}", r.value, { model.edit(f.copy(rows = f.rows.toMutableList().also { l -> l[i] = r.copy(value = it.take(500)) })) })
            FamButton("Remove ${i + 1}", { model.edit(f.copy(rows = f.rows.filterIndexed { j, _ -> j != i })) }, kind = ButtonKind.Secondary)
        }
        FamButton("Add another", { model.edit(f.copy(rows = f.rows + DetailRow())) }, kind = ButtonKind.Secondary)
        Tick("Emergency contact", f.emergency) { model.edit(f.copy(emergency = it)) }
        if (s.cards.isNotEmpty()) {
            FamText("Looks after", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            for (p in s.cards) Tick(p.preferredName.ifEmpty { p.name }, p.id in f.links) { model.toggleLink(p.id) }
        }
        Tick("Share with everyone in the group", f.shared) { model.edit(f.copy(shared = it)) }
        if (e.mine) {
            FamField("My notes", f.notes, { model.edit(f.copy(notes = it.take(2000))) })
            FamText("Only you can read your notes, even when the contact is shared.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        }
        if (e.confirmDelete) {
            FamText("Delete this contact? This cannot be undone.")
            Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Yes, delete", model::delete, kind = ButtonKind.Danger)
                FamButton("Keep it", { model.askDelete(false) }, kind = ButtonKind.Secondary)
            }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save", { model.save() }, enabled = !s.busy)
            FamButton("Cancel", model::cancelEdit, kind = ButtonKind.Secondary)
            if (e.contact != null && !e.confirmDelete) FamButton("Delete", { model.askDelete(true) }, kind = ButtonKind.Danger)
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun ImportCard(d: ImportDraft, s: ContactsState, model: ContactsModel, choose: () -> Unit) {
    FamCard(title = "Import contacts") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (d.done.isNotEmpty()) FamBanner(BannerKind.Success, d.done)
        FamButton("Choose a vCard file (.vcf)", choose, kind = ButtonKind.Secondary)
        if (d.items.isNotEmpty()) {
            FamText("Nothing is added until you press Add. Contacts that look like ones you can already see are left unticked.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            d.items.forEachIndexed { i, it ->
                Tick(it.contact.name + (it.similar.firstOrNull()?.let { x -> " (looks like ${x.name})" } ?: ""), i in d.picks) { model.togglePick(i) }
            }
            Tick("Share them with the group", d.shared) { model.importOptions(d.copy(shared = it)) }
            if (d.items.any { it.similar.isNotEmpty() }) Tick("Add look-alikes too", d.addDuplicates) { model.importOptions(d.copy(addDuplicates = it)) }
        }
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (d.items.isNotEmpty()) FamButton("Add", model::runImport, enabled = d.picks.isNotEmpty() && !s.busy)
            FamButton(if (d.done.isNotEmpty()) "Done" else "Cancel", model::cancelImport, kind = ButtonKind.Secondary)
        }
    }
}

@Composable
private fun Tick(label: String, on: Boolean, change: (Boolean) -> Unit) {
    Row(Modifier.clickable { change(!on) }, verticalAlignment = Alignment.CenterVertically) {
        FamSwitch(on, change, label = label)
        FamText(label)
    }
}

/** A contact's picture: their photo in a ring, or the first letter of their name. */
@Composable
private fun ContactAvatar(x: Contact, photos: Map<String, ByteArray>, size: Int = 40) =
    Avatar(x.photo.orEmpty(), "", x.name.take(1).uppercase(), photos, size)
