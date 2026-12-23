package org.famlogic.feature.profiles

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import java.time.Instant
import java.time.LocalDate
import org.famlogic.core.api.models.PetCareEntry
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.ProfileSection
import org.famlogic.core.profiles.CardForm
import org.famlogic.core.profiles.FieldRow
import org.famlogic.core.profiles.ProfileKinds
import org.famlogic.core.profiles.ProfilesModel
import org.famlogic.core.profiles.ProfilesState
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Profiles: a card for each person in the family, with or without an account, and for each pet. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ProfilesCard(model: ProfilesModel, today: () -> LocalDate = { LocalDate.now() }, careCards: org.famlogic.core.profiles.CareCardsModel? = null, dietary: org.famlogic.core.dietary.DietaryModel? = null, vaccines: org.famlogic.core.vaccines.VaccinesModel? = null, vet: org.famlogic.core.vet.VetVisitModel? = null) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    LaunchedEffect(s.list, s.open?.profile) { s.list.forEach(model::loadPhoto); s.open?.profile?.let(model::loadPhoto) }
    s.editingCard?.let { CardEditor(it, s, model); return }
    s.editingSection?.let { SectionEditor(it, model); return }
    if (careCards != null && CareCardsScreen(careCards)) return
    FamCard(title = "Profiles") {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        val open = s.open
        when {
            s.loading -> FamSkeleton(lines = 3)
            open != null -> Detail(open.profile, open.sections, s, model, today(), careCards, dietary, vaccines, vet)
            s.list.isEmpty() -> {
                FamText("No profiles yet. Add one for each person, including anyone who does not use the app.", color = c.muted)
                FamButton("New profile", model::newCard)
            }
            else -> {
                for (p in s.people) Row(p, s.photos, model)
                if (s.pets.isNotEmpty()) {
                    FamText("Pets", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
                    for (p in s.pets) Row(p, s.photos, model)
                }
                FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                    FamButton("New profile", model::newCard)
                    FamButton("New pet", model::newPet, kind = ButtonKind.Secondary)
                }
            }
        }
    }
}

@Composable
private fun Row(p: Profile, photos: Map<String, ByteArray>, model: ProfilesModel) {
    val tags = listOfNotNull(
        p.species.takeIf { it.isNotEmpty() }, "In memory".takeIf { p.memorial }, "You".takeIf { p.mine }, "No account".takeIf { p.species.isEmpty() && p.member.isEmpty() },
    )
    androidx.compose.foundation.layout.Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
    ProfileAvatar(p, photos)
    FamButton(
        ProfileKinds.shownName(p) + if (tags.isNotEmpty()) " (" + tags.joinToString(", ") + ")" else "", { model.show(p) }, kind = ButtonKind.Secondary,
        modifier = Modifier.weight(1f).semantics { contentDescription = "Open ${ProfileKinds.shownName(p)}" },
    )
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun Detail(p: Profile, sections: List<ProfileSection>, s: ProfilesState, model: ProfilesModel, today: LocalDate, careCards: org.famlogic.core.profiles.CareCardsModel?, dietary: org.famlogic.core.dietary.DietaryModel?, vaccines: org.famlogic.core.vaccines.VaccinesModel? = null, vet: org.famlogic.core.vet.VetVisitModel? = null) {
    val c = Fam.colors
    ProfileAvatar(p, s.photos, size = 64)
    FamText(
        (p.emoji.takeIf { it.isNotEmpty() }?.let { "$it " } ?: "") + ProfileKinds.shownName(p) + listOfNotNull(p.species.takeIf { it.isNotEmpty() }, "In memory".takeIf { p.memorial }, "You".takeIf { p.mine })
            .joinToString("") { " ($it)" },
        style = FamTextStyle.Title, modifier = Modifier.semantics { heading() },
    )
    val age = ProfileKinds.age(p.birthday, today)
    val line = listOfNotNull(
        p.name.takeIf { p.preferredName.isNotEmpty() }, p.pronouns.takeIf { it.isNotEmpty() },
        p.birthday.takeIf { it.isNotEmpty() }?.let { "Born " + ProfileKinds.birthdayText(it) + (age?.let { a -> " (age $a)" } ?: "") },
    ).joinToString(" \u00B7 ")
    if (line.isNotEmpty()) FamText(line, style = FamTextStyle.Hint, color = c.muted)
    if (p.species.isEmpty()) FamText(if (p.member.isNotEmpty()) "Signs in as ${s.names[p.member] ?: "a member"}" else "No account", style = FamTextStyle.Hint, color = c.muted)
    FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamButton("Change", { model.changeCard(p) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Change ${ProfileKinds.shownName(p)}" })
        if (p.species.isNotEmpty()) FamButton(if (p.memorial) "Bring back from memorial" else "Make a memorial", { model.memorial(p) }, kind = ButtonKind.Secondary)
        FamButton("All profiles", model::back, kind = ButtonKind.Secondary)
    }
    if (p.species.isNotEmpty()) PetCare(p, s, model, vet)
    for (sec in sections) {
        Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamText(ProfileKinds.title(sec), weight = FontWeight.SemiBold, modifier = Modifier.weight(1f).semantics { heading() })
            FamButton("Change", { model.changeSection(sec) }, kind = ButtonKind.Secondary, modifier = Modifier.semantics { contentDescription = "Change ${ProfileKinds.title(sec)}" })
        }
        val seen = if (sec.audience.kind.value == "everyone") "Everyone in the group can see this." else "Seen by ${sec.audience.ids?.size ?: 0} ${if ((sec.audience.ids?.size ?: 0) == 1) "person" else "people"}."
        FamText((if (sec.sensitive) "Kept sealed. " else "") + seen, style = FamTextStyle.Hint, color = c.muted)
        if (sec.fields.isEmpty()) FamText("Nothing here yet.", style = FamTextStyle.Hint, color = c.muted)
        for (f in sec.fields) {
            FamText(f.label, weight = FontWeight.SemiBold)
            FamText(f.value.ifEmpty { "\u2014" })
        }
    }
    if (s.addingSection) {
        FamText("Add a section", weight = FontWeight.SemiBold)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for (k in ProfileKinds.missing(sections.map { it.kind }, p.species.isNotEmpty())) FamButton(k.label, { model.newSection(k.id) }, kind = ButtonKind.Secondary)
            FamButton("Cancel", model::cancelAddSection, kind = ButtonKind.Secondary)
        }
    } else {
        FamButton("Add a section", model::startAddSection)
    }
    if (dietary != null) org.famlogic.feature.dietary.FoodBlock(dietary, model.groupId, p)
    if (vaccines != null) org.famlogic.feature.vaccines.VaccinesBlock(vaccines, model.groupId, p)
    if (careCards != null) CareCardsBlock(careCards, model.groupId, p, sections)
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun PetCare(p: Profile, s: ProfilesState, model: ProfilesModel, vet: org.famlogic.core.vet.VetVisitModel? = null) {
    val c = Fam.colors
    val visit = vet?.state?.collectAsState()?.value
    FamText("Care", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    if (p.memorial) {
        FamText("This is a memorial profile. Care has stopped and the history is kept.", style = FamTextStyle.Hint, color = c.muted)
    } else if (vet != null && visit?.open == true) {
        org.famlogic.feature.vet.VetVisitForm(vet, onRecorded = model::reloadCare)
    } else {
        s.recent?.let { (kind, e) ->
            val label = ProfileKinds.careKinds.first { it.first == kind }.second.lowercase()
            FamBanner(BannerKind.Info, "${model.name(e.by)} logged \"$label\" a moment ago.")
            Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Log it again", { model.log(kind, confirm = true) })
                FamButton("Cancel", model::cancelRecent, kind = ButtonKind.Secondary)
            }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (vet != null && model.groupId != null) FamButton("Vet visit", { vet.start(model.groupId!!, p.id) }, kind = ButtonKind.Secondary)
            for ((kind, label, _) in ProfileKinds.careKinds) FamButton(label, { model.log(kind) }, kind = ButtonKind.Secondary, busy = s.busy, modifier = Modifier.semantics { contentDescription = "Log: $label" })
        }
    }
    for ((kind, _, done) in ProfileKinds.careKinds) {
        val e = s.care.firstOrNull { it.kind == kind } ?: continue
        FamText("$done ${ago(e.at.toInstant())} by ${model.name(e.by)}" + if (e.note.isNotEmpty()) " (${e.note})" else "", style = FamTextStyle.Hint, color = c.muted)
    }
}

/** How long ago something happened, in plain words ("today", "3 weeks ago"). */
internal fun ago(at: Instant, now: Instant = Instant.now()): String {
    val days = java.time.Duration.between(at, now).toDays()
    return when {
        days < 1 -> "today"
        days == 1L -> "yesterday"
        days < 14 -> "$days days ago"
        days < 60 -> "${days / 7} weeks ago"
        days < 700 -> "${days / 30} months ago"
        else -> "${days / 365} years ago"
    }
}

@Composable
private fun CardEditor(e: org.famlogic.core.profiles.CardEditing, s: ProfilesState, model: ProfilesModel) {
    val f = e.form
    val pet = f.species.isNotEmpty()
    FamCard(title = if (e.profile == null) (if (pet) "New pet" else "New profile") else "Change profile") {
        e.profile?.let { PhotoControls(it, s.photos, s.busy, model) }
        FamField(if (pet) "Pet's name" else "Name", f.name, { model.editCard(f.copy(name = it.take(60))) })
        FamField("Goes by (if different)", f.preferredName, { model.editCard(f.copy(preferredName = it.take(60))) })
        if (!pet) FamField("Pronouns", f.pronouns, { model.editCard(f.copy(pronouns = it.take(40))) })
        if (pet) FamField("Kind of animal", f.species, { model.editCard(f.copy(species = it.take(40))) })
        FamField("Birthday (2016-04-09, or --04-09 when the year is not known)", f.birthday, { model.editCard(f.copy(birthday = it.take(10))) })
        FamField("Emoji", f.emoji, { model.editCard(f.copy(emoji = it.take(8))) })
        if (e.confirmDelete) {
            FamBanner(BannerKind.Error, "Delete this profile and everything in it?")
            Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Delete", model::deleteCard, kind = ButtonKind.Danger)
                FamButton("Keep", model::cancelCard, kind = ButtonKind.Secondary)
            }
        } else {
            Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save", model::saveCard, enabled = f.name.isNotBlank())
                FamButton("Cancel", model::cancelCard, kind = ButtonKind.Secondary)
                if (e.profile != null) FamButton("Delete", model::askDeleteCard, kind = ButtonKind.Secondary)
            }
        }
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun SectionEditor(e: org.famlogic.core.profiles.SectionEditing, model: ProfilesModel) {
    val info = ProfileKinds.info(e.kind)
    FamCard(title = (if (e.section == null) "Add " else "Change ") + info.label.lowercase()) {
        FamText(info.who + " can see this by default.", style = FamTextStyle.Hint, color = Fam.colors.muted)
        if (e.kind == org.famlogic.core.api.models.ProfileKind.custom) FamField("Title", e.title, { model.editSection(e.copy(title = it.take(60))) })
        e.rows.forEachIndexed { i, r ->
            FamField("Label ${i + 1}", r.label, { v -> model.editSection(e.copy(rows = e.rows.toMutableList().also { it[i] = r.copy(label = v.take(60)) })) })
            FamField("Detail ${i + 1}", r.value, { v -> model.editSection(e.copy(rows = e.rows.toMutableList().also { it[i] = r.copy(value = v.take(400)) })) })
        }
        FamButton("Add a detail", { model.editSection(e.copy(rows = e.rows + FieldRow(null, "", ""))) }, kind = ButtonKind.Secondary)
        if (e.confirmDelete) {
            FamBanner(BannerKind.Error, "Delete this section?")
            Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Delete", model::deleteSection, kind = ButtonKind.Danger)
                FamButton("Keep", model::cancelSection, kind = ButtonKind.Secondary)
            }
        } else {
            Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Save", model::saveSection)
                FamButton("Cancel", model::cancelSection, kind = ButtonKind.Secondary)
                if (e.section != null) FamButton("Delete", model::askDeleteSection, kind = ButtonKind.Secondary)
            }
        }
    }
}
