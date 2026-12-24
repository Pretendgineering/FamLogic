package org.famlogic.core.session

/** The headings the parts are listed under (Proposed, as on the web: the flat list had grown past twenty). */
enum class GroupSection(val label: String) {
    Household("Household"), People("People"), Safety("Safety and screens"), Account("You and this server"),
}

/**
 * The parts of a group, listed under Groups. Groups shows a short list of them and each opens on its own screen,
 * so the page stays short. The list is permission-aware: a person sees a part only when the server lets them view
 * it. A screen hiding something is never the control; the server still decides every action. The same list, order
 * and words as web/src/shell/features.ts.
 */
enum class GroupFeature(val label: String, val hint: String, val area: String? = null, val groupAdminOnly: Boolean = false, val section: GroupSection = GroupSection.Account) {
    People("People", "Who is in this group, invitations and roles", section = GroupSection.People),
    Chat("Chat", "Talk with the group or with one person", "chat", section = GroupSection.People),
    Meals("Meal plan", "Plan the week and send shopping to a checklist", "meals", section = GroupSection.Household),
    Recipes("Recipes", "Keep and scale recipes", "recipes", section = GroupSection.Household),
    Pantry("Pantry", "What is on hand", "pantry", section = GroupSection.Household),
    Tools("Tools", "Timers, timelines and more", "tools", section = GroupSection.Safety),
    Map("Map", "Who shares where, and your saved places", "map", section = GroupSection.Safety),
    Safety("Safety", "Check in, arrival windows and who to tell", "safety", section = GroupSection.Safety),
    DayProfiles("Day profiles", "School days, sick days, custody days and what each means", "dayprofiles", section = GroupSection.People),
    Profiles("Profiles", "People and pets in the family", "profiles", section = GroupSection.People),
    Health("Health", "Your own measurements, water and sleep, private to you", "health", section = GroupSection.People),
    Contacts("Contacts", "Shared address book", section = GroupSection.People),
    Maintenance("Maintenance", "Home, vehicles and renewals", "maintenance", section = GroupSection.Household),
    Trips("Trips", "Plan a trip and its itinerary", "trips", section = GroupSection.Household),
    Cameras("Cameras", "Pictures from home cameras, when you are allowed to see them", section = GroupSection.Safety),
    ScreenTime("Screen time", "Devices, app rules and requests for a child's phone", "launcher", section = GroupSection.Safety),
    Vault("Vault", "Sealed family documents", groupAdminOnly = true, section = GroupSection.Account),
    Notifications("Notifications", "Mute, quiet hours and what shows", section = GroupSection.Account),
    Export("Export my data", "Download your own records", section = GroupSection.Account),
    Appearance("Appearance", "View, theme and colors", section = GroupSection.Account);

    companion object {
        /** What this person is offered: Group Admins see every part with an area; others only the areas they may view. */
        /** The parts a person may see, under their headings in the web's order, with empty headings left out. */
        fun grouped(isGroupAdmin: Boolean, viewable: Set<String>): List<Pair<GroupSection, List<GroupFeature>>> {
            val all = visible(isGroupAdmin, viewable)
            return GroupSection.values().map { h -> h to all.filter { it.section == h } }.filter { it.second.isNotEmpty() }
        }

        fun visible(isGroupAdmin: Boolean, viewable: Set<String>): List<GroupFeature> = values().filter { f ->
            when {
                f.groupAdminOnly -> isGroupAdmin
                f.area != null -> isGroupAdmin || f.area in viewable
                else -> true
            }
        }
    }
}
