package org.famlogic.core.profiles

import java.time.LocalDate
import java.time.Month
import java.time.format.TextStyle
import java.util.Locale
import org.famlogic.core.api.models.Profile
import org.famlogic.core.api.models.ProfileKind
import org.famlogic.core.api.models.ProfileSection

/** What a profile section is called, in what order, and what a new one starts with. The same on every client (spec 06AP, web/src/profiles/kinds.ts). */
data class KindInfo(val id: ProfileKind, val label: String, val starters: List<String>, val who: String)

object ProfileKinds {
    val all = listOf(
        KindInfo(ProfileKind.contact, "Contact details", listOf("Phone", "Email", "Address"), "Everyone in the group"),
        KindInfo(ProfileKind.family, "Family and emergency contacts", listOf("Guardian", "Emergency contact"), "Everyone in the group"),
        KindInfo(ProfileKind.health, "Health and care", listOf("Allergies", "Conditions", "Medicines", "Care instructions"), "The person and those who can change any profile"),
        KindInfo(ProfileKind.school, "School", listOf("School", "Teacher", "Transport"), "Everyone in the group"),
        KindInfo(ProfileKind.likes, "Likes and dislikes", listOf("Favourite foods", "Interests", "Dislikes", "Comfort items"), "Everyone in the group"),
        KindInfo(ProfileKind.routines, "Routines and instructions", listOf("Bedtime", "Diet", "Special instructions"), "Everyone in the group"),
        KindInfo(ProfileKind.sizes, "Sizes", listOf("Shoe size", "Shirt size", "Trouser size"), "Everyone in the group"),
        KindInfo(ProfileKind.gifts, "Gift ideas", listOf("Idea"), "Everyone except the person it is about"),
        KindInfo(ProfileKind.identity, "Identifying details", listOf("Breed", "Sex", "Microchip", "Adopted on", "Identifying marks"), "Everyone in the group"),
        KindInfo(ProfileKind.feeding, "Feeding and walks", listOf("Food and portions", "Feeding times", "Walks", "Special instructions"), "Everyone in the group"),
        KindInfo(ProfileKind.vet, "Vet and vaccinations", listOf("Vet", "Vaccinations due", "Insurance", "Medicines"), "Those who can change any profile, and the writer"),
        KindInfo(ProfileKind.custom, "Other", emptyList(), "Everyone in the group"),
    )

    fun info(id: ProfileKind) = all.firstOrNull { it.id == id } ?: all.last()

    /** The heading for a section: a custom one uses its own title. */
    fun title(s: ProfileSection) = if (s.kind == ProfileKind.custom && s.title.isNotEmpty()) s.title else info(s.kind).label

    fun shownName(p: Profile) = p.preferredName.ifEmpty { p.name }

    private val petOnly = listOf(ProfileKind.identity, ProfileKind.feeding, ProfileKind.vet)
    private val personOnly = listOf(ProfileKind.family, ProfileKind.school, ProfileKind.sizes, ProfileKind.gifts)

    /** The kinds a card does not have yet, in order. Custom can be added again and again. A pet is offered pet sections, a person is not. */
    fun missing(have: List<ProfileKind>, pet: Boolean): List<KindInfo> =
        all.filter { (it.id == ProfileKind.custom || it.id !in have) && it.id !in (if (pet) personOnly else petOnly) }

    /** Whole years since a birthday, or null when there is no year to count from. */
    fun age(birthday: String, today: LocalDate): Int? {
        val m = Regex("^(\\d{4})-(\\d{2})-(\\d{2})$").find(birthday) ?: return null
        val (y, mo, d) = m.destructured
        var age = today.year - y.toInt()
        if (today.monthValue < mo.toInt() || (today.monthValue == mo.toInt() && today.dayOfMonth < d.toInt())) age--
        return age.takeIf { it >= 0 }
    }

    /** "9 April", with the year when it is known. */
    fun birthdayText(birthday: String): String {
        val m = Regex("^(?:(\\d{4})|-)-(\\d{2})-(\\d{2})$").find(birthday) ?: return ""
        val (year, month, day) = m.destructured
        val name = Month.of(month.toInt()).getDisplayName(TextStyle.FULL, Locale.ENGLISH)
        return "${day.toInt()} $name" + if (year.isNotEmpty()) " $year" else ""
    }

    val careKinds = listOf(
        Triple(org.famlogic.core.api.models.PetCareEntry.Kind.fed, "Fed", "Fed"),
        Triple(org.famlogic.core.api.models.PetCareEntry.Kind.walked, "Walked", "Walked"),
        Triple(org.famlogic.core.api.models.PetCareEntry.Kind.medicine, "Medicine given", "Medicine given"),
    )
}
