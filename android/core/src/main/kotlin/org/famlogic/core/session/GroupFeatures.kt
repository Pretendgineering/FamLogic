package org.famlogic.core.session

/**
 * The parts of a group, listed under Groups. Groups shows a short list of them and each opens on its own screen,
 * so the page stays short. The list is permission-aware: a person sees a part only when the server lets them view
 * it. A screen hiding something is never the control; the server still decides every action. The same list, order
 * and words as web/src/shell/features.ts.
 */
enum class GroupFeature(val label: String, val hint: String, val area: String? = null, val groupAdminOnly: Boolean = false) {
    People("People", "Who is in this group, invitations and roles"),
    Meals("Meal plan", "Plan the week and send shopping to a checklist", "meals"),
    Recipes("Recipes", "Keep and scale recipes", "recipes"),
    Pantry("Pantry", "What is on hand", "pantry"),
    Tools("Tools", "Timers, timelines and more", "tools"),
    Map("Map", "Who shares where, and your saved places", "map"),
    Safety("Safety", "Check in, arrival windows and who to tell", "safety"),
    DayProfiles("Day profiles", "School days, sick days, custody days and what each means", "dayprofiles"),
    Profiles("Profiles", "People and pets in the family", "profiles"),
    Contacts("Contacts", "Shared address book"),
    Maintenance("Maintenance", "Home, vehicles and renewals", "maintenance"),
    Trips("Trips", "Plan a trip and its itinerary", "trips"),
    Cameras("Cameras", "Pictures from home cameras, when you are allowed to see them"),
    ScreenTime("Screen time", "Devices, app rules and requests for a child's phone", "launcher"),
    Vault("Vault", "Sealed family documents", groupAdminOnly = true),
    Notifications("Notifications", "Mute, quiet hours and what shows"),
    Export("Export my data", "Download your own records"),
    Appearance("Appearance", "View, theme and colors");

    companion object {
        /** What this person is offered: Group Admins see every part with an area; others only the areas they may view. */
        fun visible(isGroupAdmin: Boolean, viewable: Set<String>): List<GroupFeature> = values().filter { f ->
            when {
                f.groupAdminOnly -> isGroupAdmin
                f.area != null -> isGroupAdmin || f.area in viewable
                else -> true
            }
        }
    }
}
