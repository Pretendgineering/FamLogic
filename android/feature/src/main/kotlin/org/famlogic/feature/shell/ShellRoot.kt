package org.famlogic.feature.shell

import androidx.compose.foundation.background
import androidx.compose.foundation.border
import androidx.compose.foundation.clickable
import androidx.compose.foundation.interaction.MutableInteractionSource
import androidx.compose.foundation.isSystemInDarkTheme
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Box
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.Row
import androidx.compose.foundation.layout.WindowInsets
import androidx.compose.foundation.layout.fillMaxHeight
import androidx.compose.foundation.layout.fillMaxSize
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.foundation.layout.safeDrawing
import androidx.compose.foundation.layout.widthIn
import androidx.compose.foundation.layout.windowInsetsPadding
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.shape.RoundedCornerShape
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.foundation.layout.size
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.role
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalConfiguration
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.unit.dp
import org.famlogic.core.api.models.GroupMembership
import org.famlogic.core.home.HomeState
import org.famlogic.core.home.Surface
import org.famlogic.core.session.GroupFeature
import org.famlogic.core.session.GroupRules
import org.famlogic.core.session.Section
import org.famlogic.core.session.Screen
import org.famlogic.core.session.ShellModel
import org.famlogic.core.session.ShellState
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBadge
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle
import org.famlogic.core.ui.FamTheme
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.FamBanner
import org.famlogic.feature.home.HomeView
import org.famlogic.feature.tasks.TasksScreen
import org.famlogic.feature.people.PeopleCard
import org.famlogic.feature.calendar.CalendarScreen
import org.famlogic.core.ui.FamBottomBar
import org.famlogic.core.ui.NavItem

/** The whole app: the look chosen on this device, a header, and whichever screen the model says. */
@Composable
fun ShellRoot(model: ShellModel, systemDark: Boolean = isSystemInDarkTheme()) {
    val state by model.state.collectAsState()
    val home by model.homeState.collectAsState()
    FamTheme(state.prefs, systemDark) {
        androidx.compose.runtime.CompositionLocalProvider(LocalMay provides state::may) {
            ShellContent(state, home, model, systemDark)
        }
    }
}

/** How many changes the server has told this device about; screens reload their data when it moves. */
val LocalChangesSeen = androidx.compose.runtime.compositionLocalOf { 0 }

/** Whether the person's rules allow an action in the open group (area, action); true when the rules could not be read. */
val LocalMay = androidx.compose.runtime.compositionLocalOf<(String, String) -> Boolean> { { _, _ -> true } }

@Composable
fun ShellContent(state: ShellState, home: HomeState, model: ShellModel, systemDark: Boolean) {
    var showAppearance by rememberSaveable { mutableStateOf(false) }
    val widthDp = LocalConfiguration.current.screenWidthDp
    val surface = Surface.forWidthDp(widthDp)
    val sync by model.sync.state.collectAsState()
    androidx.compose.runtime.CompositionLocalProvider(LocalChangesSeen provides sync.changesSeen) {
    // Phones (under 600) get the bar at the bottom; tablets get a rail on the right, where thumbs rest.
    val wide = widthDp >= 600
    val mayChat = state.active?.let { it.isGroupAdmin || "chat" in state.viewable } == true
    val places = sectionItems.filter { it.id != Section.Chat.name || mayChat }
    Row(Modifier.fillMaxSize().background(Fam.colors.bg).windowInsetsPadding(WindowInsets.safeDrawing)) {
      Box(Modifier.weight(1f).fillMaxHeight(), contentAlignment = Alignment.TopCenter) {
        Column(Modifier.widthIn(max = 720.dp).fillMaxSize()) {
            // Before sign-in the app's name sits at the top; once signed in every screen has its own title, so nothing crowds it.
            if (state.screen !is Screen.Main) Row(
                Modifier.fillMaxWidth().padding(horizontal = Fam.space(4), vertical = Fam.space(3)),
                verticalAlignment = Alignment.CenterVertically,
                horizontalArrangement = Arrangement.SpaceBetween,
            ) {
                FamText("FamLogic", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
                FamButton(if (showAppearance) "Done" else "Appearance", onClick = { showAppearance = !showAppearance }, kind = ButtonKind.Secondary)
            }
            if (state.screen is Screen.Main) {
                // Live updates are only mentioned when they are not working; a plain working connection says nothing.
                val quiet = sync.live == org.famlogic.core.sync.LiveState.Live || (sync.live == org.famlogic.core.sync.LiveState.Connecting && !sync.offline)
                if (sync.offline || !quiet || sync.rejected > 0) Column(Modifier.fillMaxWidth().padding(start = Fam.space(4), end = Fam.space(4), top = Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
                    if (sync.offline) OfflineBanner(sync.pending) else if (!quiet) LiveLine(sync)
                    if (sync.rejected > 0) RejectedChanges(model.sync.rejectedChanges(), model.sync::dismiss)
                }
            }
            val corner = remember { mutableStateOf<org.famlogic.core.ui.CornerAdd?>(null) }
            androidx.compose.runtime.CompositionLocalProvider(org.famlogic.core.ui.LocalCornerAdd provides corner) {
            Box(Modifier.weight(1f).fillMaxWidth()) {
            // Chat is a full-height screen: a list of conversations, then one conversation with its message box fixed at the bottom.
            val chatGroup = state.active
            if (state.screen is Screen.Main && state.section == Section.Chat && chatGroup != null && mayChat) {
                val mayModerate = state.permitted?.contains("chat.moderate") == true
                LaunchedEffect(chatGroup.groupId, LocalChangesSeen.current, mayModerate) { model.chat.open(chatGroup.groupId, chatGroup.membershipId, chatGroup.isGroupAdmin, mayModerate) }
                Box(Modifier.fillMaxSize().padding(horizontal = Fam.space(4))) { org.famlogic.feature.chat.ChatCard(model.chat, model::newPollsModel) }
            } else
            Column(
                Modifier.fillMaxSize().verticalScroll(rememberScrollState()).padding(horizontal = Fam.space(4)).padding(bottom = if (corner.value != null) 88.dp else 0.dp),
                verticalArrangement = Arrangement.spacedBy(Fam.space(4)),
            ) {
                if (showAppearance && state.screen !is Screen.Main) AppearanceCard(state.prefs, systemDark, model::setPrefs)
                when (val s = state.screen) {
                    Screen.Loading -> FamSkeleton(lines = 3)
                    Screen.NeedsServer -> {
                        ServerScreen(state.serverUrl.orEmpty(), state.error, model::connect)
                        InvitationEntry(state.busy, model::openInvitation)
                    }
                    is Screen.Unreachable -> UnreachableScreen(s.message, model::start, model::changeServer)
                    Screen.SetupOff -> SetupOffScreen(model::start, model::changeServer)
                    Screen.Setup -> SetupScreen(state.busy, state.error, model::setup)
                    is Screen.Kit -> {
                        val files = rememberKitFiles(onSaved = model::kitFileSaved, onChosen = model::confirmKit, onProblem = model::kitFileProblem)
                        KitScreen(s, state.busy, state.error, model::makeKit, files)
                    }
                    Screen.SignIn -> {
                        SignInScreen(state.busy, state.error, state.serverUrl, model::signIn, model::changeServer)
                        InvitationEntry(state.busy, model::openInvitation)
                    }
                    is Screen.Invitation -> InvitationScreen(
                        s, state.busy, state.error, state.serverUrl,
                        InvitationActions(model::joinNew, model::joinExisting, model::joinSignedIn, model::invitationHaveAccount, model::leaveInvitation),
                    )
                    is Screen.Main -> MainScreen(state, home, model, surface, systemDark)
                }
            }
            corner.value?.let { org.famlogic.core.ui.FamAddButton(it.label, it.onClick, Modifier.align(Alignment.BottomEnd).padding(end = Fam.space(4), bottom = Fam.space(4))) }
            }
            }
            if (state.screen is Screen.Main && !wide) {
                FamBottomBar(places, state.section.name, { id -> model.go(Section.valueOf(id)) })
            }
        }
      }
      if (state.screen is Screen.Main && wide) org.famlogic.core.ui.FamRail(places, state.section.name, { id -> model.go(Section.valueOf(id)) })
    }
    }
}

private val sectionItems = listOf(
    NavItem(Section.Home.name, "Home", listOf("M3 11l9-8 9 8v10h-6v-6H9v6H3V11z")),
    NavItem(Section.Calendar.name, "Calendar", listOf("M3 5h18v16H3zM3 10h18M8 3v4M16 3v4")),
    NavItem(Section.Tasks.name, "Tasks", listOf("M5 13l4 4L19 7")),
    NavItem(Section.Chat.name, "Chat", listOf("M4 5h16v11H9l-5 4z")),
    NavItem(Section.Groups.name, "Groups", listOf("M16 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M8 11a3 3 0 1 0 0-6 3 3 0 0 0 0 6M2 20c0-3 3-5 6-5s6 2 6 5M14 15c3 0 8 1 8 5")),
)

@Composable
private fun MainScreen(state: ShellState, home: HomeState, model: ShellModel, surface: Surface, systemDark: Boolean) {
    val me = (state.screen as Screen.Main).me
    val active = state.active
    val mode = state.prefs.mode
    // Follow the server: the live stream and the open group's change feed run while someone is signed in, and a change seen reloads what is on screen.
    val sync by model.sync.state.collectAsState()
    androidx.compose.runtime.DisposableEffect(Unit) { model.sync.start(); onDispose { model.sync.stop() } }
    LaunchedEffect(state.activeGroupId) { model.sync.setActive(state.activeGroupId); model.sync.catchUpActive() }
    // Load Home again when the group, the kind of screen or the viewing mode changes.
    LaunchedEffect(state.activeGroupId, surface, mode) { if (state.activeGroupId != null) model.loadHome(surface, mode) }
    // Load tasks when they are shown, and again when the group changes.
    LaunchedEffect(state.activeGroupId, state.section, LocalChangesSeen.current) {
        val id = state.activeGroupId
        if (id != null && state.section == Section.Tasks) {
            model.tasks.open(id)
            model.chores.open(id, state.active?.membershipId.orEmpty())
            model.rewards.open(id, state.active?.membershipId.orEmpty())
            model.fairness.open(id, state.active?.membershipId.orEmpty())
            model.routines.open(id, state.active?.membershipId.orEmpty())
            model.templates.open(id)
        }
    }
    LaunchedEffect(state.activeGroupId, state.section, LocalChangesSeen.current) {
        val id = state.activeGroupId
        if (id != null && state.section == Section.Calendar) model.calendar.open(id, state.active?.membershipId.orEmpty())
    }
    when (state.section) {
        Section.Calendar -> {
            if (active == null) NoGroupYet() else {
                val cal by model.calendar.state.collectAsState()
                CalendarScreen(cal, model.calendar, active.groupName)
            }
        }
        Section.Home -> HomeSection(state, home, model, me.username, active)
        Section.Tasks -> {
            if (active == null) NoGroupYet() else {
                val tasks by model.tasks.state.collectAsState()
                TasksScreen(tasks, model.tasks, active.groupName, chores = { org.famlogic.feature.tasks.ChoresPanel(model.chores, model.rewards, model.fairness) }, routines = { org.famlogic.feature.tasks.RoutinesPanel(model.routines) }, templates = { org.famlogic.feature.tasks.TemplatesPanel(model.templates, tasks.members) })
            }
        }
        Section.Chat -> {
            if (active == null) NoGroupYet() else {
                val mayModerate = state.permitted?.contains("chat.moderate") == true
                LaunchedEffect(active.groupId, LocalChangesSeen.current, mayModerate) { model.chat.open(active.groupId, active.membershipId, active.isGroupAdmin, mayModerate) }
                org.famlogic.feature.chat.ChatCard(model.chat, model::newPollsModel)
            }
        }
        Section.Groups -> GroupsSection(state, model, me.username, systemDark)
    }
}

@Composable
private fun NoGroupYet() = FamText("You are not in a usable group yet. Open Groups to create one, or ask a group admin for an invitation.", color = Fam.colors.muted)

/** A small round button for one of Home's actions; its words are for screen readers. */
@Composable
private fun HomeAction(label: String, icon: List<String>, onClick: () -> Unit) {
    val c = Fam.colors
    androidx.compose.foundation.layout.Box(
        Modifier.size(maxOf(Fam.sizes.controlMin, 48.dp))
            .background(c.accentSoft, androidx.compose.foundation.shape.CircleShape)
            .semantics { contentDescription = label; role = androidx.compose.ui.semantics.Role.Button }
            .clickable(role = androidx.compose.ui.semantics.Role.Button, onClick = onClick),
        contentAlignment = Alignment.Center,
    ) { org.famlogic.core.ui.FamIcon(icon, size = 24.dp, color = c.secondary) }
}

@Composable
private fun HomeSection(state: ShellState, home: HomeState, model: ShellModel, username: String, active: GroupMembership?) {
    // The page header: the group's name in the serif and the second colour, a muted line under it. No card, as on the web.
    when {
        state.groupsLoading && state.groups.isEmpty() -> FamSkeleton(lines = 2)
        active != null -> Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalAlignment = Alignment.CenterVertically) {
            Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1)), modifier = Modifier.weight(1f)) {
                FamText(active.groupName, style = FamTextStyle.Title, color = Fam.colors.secondary, modifier = Modifier.semantics { heading() })
                FamText("Hello, $username", style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
            // Home's actions in one compact row beside the group name: Search and Quick add as small round buttons, Arrange at the right.
            val ready = home as? org.famlogic.core.home.HomeState.Ready
            if (ready == null || (!ready.managed && !ready.choosing && !ready.arranging)) {
                HomeAction("Search", listOf("M11 4.5a6.5 6.5 0 1 0 0 13 6.5 6.5 0 0 0 0-13z", "M16 16l4.5 4.5")) { model.openHome.value = "search" }
                HomeAction("Quick add", listOf("M12 5v14", "M5 12h14")) { model.openHome.value = "quick" }
                if (ready != null) FamButton("Arrange", { model.home.arrange(true) }, kind = ButtonKind.Secondary)
            }
        }
        else -> FamCard(title = "Hello, $username") {
            FamText("You are not in a usable group yet. Open Groups to create one, or ask a group admin for an invitation.", color = Fam.colors.muted)
        }
    }
    val mine by model.tasks.mine.collectAsState()
    val feed by model.feed.state.collectAsState()
    // The Family Feed opens from its Home tile as its own screen; it is not a bottom-bar place.
    var feedOpen by rememberSaveable { mutableStateOf(false) }
    val board by model.board.state.collectAsState()
    var boardOpen by rememberSaveable { mutableStateOf(false) }
    if (active != null && boardOpen) {
        LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.board.open(active.groupId, active.membershipId) }
        org.famlogic.feature.board.BoardScreen(model.board, onBack = { boardOpen = false }, polls = model.boardPolls)
        return
    }
    if (active != null && feedOpen) {
        LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.feed.open(active.groupId) }
        LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.kudos.open(active.groupId) }
        org.famlogic.feature.feed.FeedScreen(model.feed, onBack = { feedOpen = false }, polls = model.feedPolls, kudos = model.kudos, me = active.membershipId, onOpen = { kind ->
            feedOpen = false
            when (kind) {
                org.famlogic.core.api.models.FeedActivity.Kind.event -> model.go(Section.Calendar)
                org.famlogic.core.api.models.FeedActivity.Kind.task -> model.go(Section.Tasks)
                org.famlogic.core.api.models.FeedActivity.Kind.notice -> boardOpen = true
            }
        })
        return
    }
    if (active != null) {
        LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.feed.open(active.groupId) }
        // The My tasks tile reads the tasks of this group, loaded again whenever Home is shown for it.
        LaunchedEffect(active.groupId, active.membershipId, LocalChangesSeen.current) { model.tasks.refreshMine(active.groupId, active.membershipId) }
        val lookAhead = ((home as? org.famlogic.core.home.HomeState.Ready)?.shown?.items?.firstOrNull { it.tile == "calendar" }?.settings ?: emptyMap()).let { org.famlogic.core.home.TileRules.lookAhead(it) }
        val homeItems = (home as? org.famlogic.core.home.HomeState.Ready)?.shown?.items.orEmpty()
        val wantsCountdown = homeItems.any { it.tile == "countdown" }
        val wantsMeeting = homeItems.any { it.tile == "next_meeting" }
        val wantsWhere = homeItems.any { it.tile == "map" || it.tile == "locations" }
        val noteRefs = homeItems.filter { it.tile == "note" }.mapNotNull { (it.settings["notice"] as? String)?.takeIf { v -> org.famlogic.core.home.TileRules.splitNotice(v) != null } }.toSet()
        val wantsRecent = homeItems.any { it.tile == "search" }
        val wantsPicks = homeItems.any { it.tile == "note" }
        LaunchedEffect(active.groupId, active.membershipId, lookAhead, wantsCountdown, wantsMeeting, noteRefs, wantsRecent, wantsPicks, wantsWhere, LocalChangesSeen.current) { model.tileData.refresh(active.groupId, active.membershipId, lookAhead, wantsCountdown, wantsMeeting, noteRefs, wantsRecent, wantsPicks, where = wantsWhere) }
        val tiles by model.tileData.state.collectAsState()
        val wantsPictures = homeItems.any { it.tile == "picture_frame" }
        LaunchedEffect(active.groupId, wantsPictures, LocalChangesSeen.current) { if (wantsPictures) model.pictures.load(active.groupId) }
        // The Bulletin Board tile shows the newest notices, so the board is read whenever that tile is on Home (or being previewed).
        val wantsBoard = homeItems.any { it.tile == "board" }
        LaunchedEffect(active.groupId, wantsBoard, LocalChangesSeen.current) { if (wantsBoard) model.board.open(active.groupId, active.membershipId) }
        val wantsCameras = homeItems.any { it.tile == "camera.mine" }
        LaunchedEffect(active.groupId, wantsCameras, LocalChangesSeen.current) { if (wantsCameras) model.cameraTile.open(active.groupId) }
        var quickOpen by rememberSaveable { mutableStateOf(false) }
        var searchOpen by rememberSaveable { mutableStateOf(false) }
        var searchWords by rememberSaveable { mutableStateOf("") }
        // A search result for the Board or the Feed asks Home to open that screen.
        val wanted by model.openHome.collectAsState()
        LaunchedEffect(wanted) {
            when (wanted) { "board" -> boardOpen = true; "feed" -> feedOpen = true; "quick" -> quickOpen = true; "search" -> searchOpen = true }
            if (wanted != null) { if (wanted != "search") searchOpen = false; model.openHome.value = null }
        }
        if (searchOpen) {
            LaunchedEffect(Unit) { model.search.open(); if (searchWords.isNotEmpty()) model.search.run(searchWords); searchWords = "" }
            org.famlogic.feature.search.SearchCard(model.search, state.groups, onClose = { searchOpen = false }, onOpen = { hit ->
                if (hit.groupId != active.groupId) model.choose(hit.groupId)
                searchOpen = false
                when (val d = org.famlogic.core.search.SearchWords.destination(hit.module)) {
                    org.famlogic.core.search.Destination.Tasks -> { model.tasks.reveal(hit.id); model.go(Section.Tasks) }
                    org.famlogic.core.search.Destination.Calendar -> { if (hit.kind == "event") model.calendar.reveal(hit.id, hit.`when`?.atZoneSameInstant(java.time.ZoneId.systemDefault())?.toLocalDate()); model.go(Section.Calendar) }
                    is org.famlogic.core.search.Destination.GroupPart -> { when (hit.module) { "recipes" -> model.recipes.reveal(hit.id); "contacts" -> model.contacts.reveal(hit.id) };  model.openPart.value = d.feature; model.go(Section.Groups) }
                    org.famlogic.core.search.Destination.Board -> model.openHome.value = "board"
                    org.famlogic.core.search.Destination.Feed -> model.openHome.value = "feed"
                    org.famlogic.core.search.Destination.Home -> {}
                }
            })
        } else if (quickOpen) {
            LaunchedEffect(active.groupId) { model.quickAdd.open(active.groupId) }
            org.famlogic.feature.quickadd.QuickAddCard(model.quickAdd, onClose = { quickOpen = false })
        }
        HomeView(home, model.home, active, state.unread[active.groupId] ?: 0, mine = mine, feed = feed, onOpenFeed = { feedOpen = true }, board = board, onOpenBoard = { boardOpen = true }, tiles = tiles, onSearch = { searchWords = it; searchOpen = true }, pictures = model.pictures, cameraTile = model.cameraTile, showArrange = false)
        // A Group Admin can arrange and lock another member's Home (the server checks who may).
        if (active.isGroupAdmin) {
            var managing by rememberSaveable { mutableStateOf(false) }
            FamButton(if (managing) "Close member Homes" else "Manage member Homes", { managing = !managing }, kind = ButtonKind.Secondary)
            if (managing) {
                LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.managedHome.open(active.groupId) }
                org.famlogic.feature.home.ManagedHomeCard(model.managedHome)
            }
        }
    }
    if (state.error.isNotEmpty()) FamBanner(BannerKind.Error, state.error)
}

/** Parts that share one page with tabs: the page's title and each tab's part and label (the same as the web). */
private class PartFamily(val title: String, val tabs: List<Pair<GroupFeature, String>>)

private val partFamilies = listOf(
    PartFamily("Meals", listOf(GroupFeature.Meals to "The week", GroupFeature.Recipes to "Recipes", GroupFeature.Pantry to "On hand")),
    PartFamily("Profiles", listOf(GroupFeature.Profiles to "People", GroupFeature.Contacts to "Contacts")),
)

@Composable
private fun GroupsSection(state: ShellState, model: ShellModel, username: String, systemDark: Boolean) {
    val active = state.active
    // Groups is a short list of the parts of the group; each opens on its own screen with a way back (as on the web).
    var part by rememberSaveable { mutableStateOf<String?>(null) }
    // A search result for a part of the group opens it.
    val requested by model.openPart.collectAsState()
    LaunchedEffect(requested) { requested?.let { part = it; model.openPart.value = null } }
    LaunchedEffect(active?.groupId, active?.membershipId) { model.loadViewable() }
    val feature = part?.let { runCatching { GroupFeature.valueOf(it) }.getOrNull() }
    if (feature != null && active != null && feature in GroupFeature.visible(active.isGroupAdmin, state.viewable)) {
        val family = partFamilies.firstOrNull { f -> f.tabs.any { it.first == feature } }
        org.famlogic.core.ui.FamPageHead(family?.title ?: feature.label, active.groupName, onBack = { part = null }, backLabel = "Back to Groups")
        if (family != null) {
            // Parts that belong together share one page with tabs, as on the web; each tab is still its own part with its own rules.
            val seen = family.tabs.filter { it.first in GroupFeature.visible(active.isGroupAdmin, state.viewable) }
            if (seen.size > 1) org.famlogic.core.ui.FamTabs(seen.map { org.famlogic.core.ui.NavItem(it.first.name, it.second, emptyList()) }, feature.name, { part = it })
        }
        GroupPart(feature, active, state, model, systemDark)
        return
    }
    FamText("Groups", style = FamTextStyle.Title, modifier = Modifier.semantics { heading() })
    // On a device set up by the launcher, what the device is and the Home app come first, not buried in a part.
    org.famlogic.feature.launcher.LocalThisDevice.current?.let { org.famlogic.feature.launcher.ThisDeviceCard(it) }
    if (state.groups.isNotEmpty()) {
        Column(verticalArrangement = Arrangement.spacedBy(Fam.space(3))) {
            for (g in state.groups) GroupRow(g, g.groupId == state.activeGroupId, state.unread[g.groupId] ?: 0) { model.choose(g.groupId) }
        }
    }
    if (active != null) {
        Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            for ((section, parts) in GroupFeature.grouped(active.isGroupAdmin, state.viewable)) {
                FamText(section.label, style = FamTextStyle.Card, modifier = Modifier.semantics { heading() })
                for (f in parts) {
                    FamButton(f.label, { if (f == GroupFeature.Chat) model.go(Section.Chat) else part = f.name }, kind = ButtonKind.Secondary, modifier = Modifier.fillMaxWidth())
                    FamText(f.hint, style = FamTextStyle.Hint, color = Fam.colors.muted)
                }
            }
        }
    }
    if (state.notice.isNotEmpty()) FamBanner(BannerKind.Info, state.notice)
    if (state.error.isNotEmpty()) FamBanner(BannerKind.Error, state.error)
    InvitationEntry(state.busy, model::openInvitation)
    if (state.creatingGroup) NewGroupCard(state, model, username) else {
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(3))) {
            FamButton("New group", onClick = { model.showCreateGroup(true) })
            FamButton("Sign out", onClick = model::signOut, kind = ButtonKind.Secondary)
        }
    }
}

@Composable
private fun GroupRow(g: GroupMembership, isActive: Boolean, unread: Int, onClick: () -> Unit) {
    val c = Fam.colors
    val usable = GroupRules.usable(g)
    val why = GroupRules.whyUnavailable(g)
    val shape = RoundedCornerShape(Fam.radius("tile"))
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        Row(
            Modifier
                .fillMaxWidth()
                .background(if (isActive) c.accentSoft else c.surface, shape)
                .border(2.dp, if (isActive) c.accent else c.line, shape)
                .clickable(enabled = usable, onClick = onClick, interactionSource = remember { MutableInteractionSource() }, indication = null)
                .padding(horizontal = Fam.space(4), vertical = Fam.space(3)),
            verticalAlignment = Alignment.CenterVertically,
            horizontalArrangement = Arrangement.spacedBy(Fam.space(3)),
        ) {
            Column(Modifier.weight(1f)) {
                FamText((if (isActive) "\u2713  " else "") + g.groupName, weight = androidx.compose.ui.text.font.FontWeight.Bold, color = if (usable) c.text else c.muted)
                FamText((if (g.isGroupAdmin) "Group admin" else "Member") + " as ${g.displayName}", style = FamTextStyle.Hint, color = c.muted)
            }
            if (unread > 0) FamBadge(unread)
        }
        if (why != null) FamText(why, style = FamTextStyle.Hint, color = c.muted, modifier = Modifier.padding(horizontal = Fam.space(1)))
    }
}

@Composable
private fun NewGroupCard(state: ShellState, model: ShellModel, username: String) {
    var name by rememberSaveable { mutableStateOf("") }
    var display by rememberSaveable { mutableStateOf("") }
    FamCard(title = "New group") {
        FamField("Group name", name, { name = it })
        FamField("Your name in this group", display, { display = it }, placeholder = username)
        Row(horizontalArrangement = Arrangement.spacedBy(Fam.space(3))) {
            FamButton("Create group", onClick = { model.createGroup(name, display) }, busy = state.busy)
            FamButton("Cancel", onClick = { model.showCreateGroup(false) }, kind = ButtonKind.Secondary)
        }
    }
}

/** One part of the group, on its own screen. */
@Composable
private fun GroupPart(feature: GroupFeature, active: GroupMembership, state: ShellState, model: ShellModel, systemDark: Boolean) {
    when (feature) {
        GroupFeature.People -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.people.open(active) }
            PeopleCard(active, model.people)
        }
        GroupFeature.Tools -> {
            LaunchedEffect(active.groupId, active.isGroupAdmin, LocalChangesSeen.current) { model.tools.open(active.groupId, active.isGroupAdmin) }
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.timers.open(active.groupId, active.membershipId) }
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.timelines.open(active.groupId); model.wake.open(active.groupId); model.meetings.open(active.groupId) }
            org.famlogic.feature.tools.ToolsCard(model.tools, model.timers, model.timelines, model.wake, model.meetings, active.membershipId)
        }
        GroupFeature.Meals -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.meals.open(active.groupId) }
            org.famlogic.feature.meals.MealsCard(model.meals, model.mealPolls, model.dietary)
        }
        GroupFeature.Pantry -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.pantry.open(active.groupId) }
            org.famlogic.feature.pantry.PantryCard(model.pantry)
        }
        GroupFeature.Recipes -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.recipes.open(active.groupId) }
            org.famlogic.feature.recipes.RecipesCard(model.recipes)
        }
        GroupFeature.Profiles -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.profiles.open(active.groupId) }
            org.famlogic.feature.profiles.ProfilesCard(model.profiles, careCards = model.careCards, dietary = model.dietary, vaccines = model.vaccines, vet = model.vetVisit)
        }
        GroupFeature.Contacts -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.contacts.open(active.groupId, active.membershipId) }
            org.famlogic.feature.profiles.ContactsCard(model.contacts)
        }
        GroupFeature.Maintenance -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.maintenance.open(active.groupId) }
            org.famlogic.feature.maintenance.MaintenanceCard(model.maintenance)
        }
        GroupFeature.Chat -> {
            val mayModerate = state.permitted?.contains("chat.moderate") == true
            LaunchedEffect(active.groupId, LocalChangesSeen.current, mayModerate) { model.chat.open(active.groupId, active.membershipId, active.isGroupAdmin, mayModerate) }
            org.famlogic.feature.chat.ChatCard(model.chat, model::newPollsModel)
        }
        GroupFeature.Trips -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.trips.open(active.groupId, active.membershipId) }
            org.famlogic.feature.trips.TripsCard(model.trips, model.tripPolls)
        }
        GroupFeature.Health -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.health.open(active.groupId) }
            org.famlogic.feature.health.HealthCard(model.health)
        }
        GroupFeature.Cameras -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.cameras.open(active.groupId, active.isGroupAdmin) }
            org.famlogic.feature.cameras.CamerasCard(model.cameras, active.isGroupAdmin)
        }
        GroupFeature.Map -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.map.open(active.groupId, active.membershipId) }
            org.famlogic.feature.map.MapCard(model.map, org.famlogic.feature.map.rememberPhoneLocation())
            val mapState by model.map.state.collectAsState()
            LaunchedEffect(active.groupId, mapState.members, LocalChangesSeen.current) { model.journeys.open(active.groupId, active.membershipId, mapState.members) }
            org.famlogic.feature.map.JourneysCard(model.journeys, mapState.places)
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.history.open(active.groupId, active.membershipId) }
            org.famlogic.feature.map.HistoryCard(model.history, active.membershipId, mapState.members.associate { it.membershipId to it.displayName })
        }
        GroupFeature.Safety -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.safety.open(active.groupId, active.membershipId) }
            val where = org.famlogic.feature.map.rememberPhoneLocation()
            org.famlogic.feature.safety.UsePhonePosition(model.positions, where)
            org.famlogic.feature.safety.SafetyCard(model.safety, where)
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.emergency.open(active.groupId) }
            val safetyState by model.safety.state.collectAsState()
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.safeJourney.open(active.groupId) }
            org.famlogic.feature.safety.SafeJourneyBlock(model.safeJourney, model.safety.others(safetyState), where)
            org.famlogic.feature.safety.EmergencyCardBlock(model.emergency, model.safety.others(safetyState))
        }
        GroupFeature.DayProfiles -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.dayProfiles.open(active.groupId) }
            org.famlogic.feature.dayprofiles.DayProfilesCard(model.dayProfiles)
        }
        GroupFeature.Notifications -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.notices.open(active.groupId) }
            org.famlogic.feature.notices.NoticesCard(model.notices, active.groupName)
        }
        GroupFeature.Export -> {
            LaunchedEffect(active.groupId) { model.exportData.open(active.groupId) }
            org.famlogic.feature.export.ExportCard(model.exportData)
        }
        GroupFeature.ScreenTime -> {
            LaunchedEffect(active.groupId, LocalChangesSeen.current) { model.screenTime.open(active.groupId) }
            org.famlogic.feature.screentime.ScreenTimeCard(model.screenTime, active.isGroupAdmin)
        }
        GroupFeature.Vault -> {
            LaunchedEffect(active.groupId, active.isGroupAdmin, LocalChangesSeen.current) { model.vault.open(active.groupId, active.isGroupAdmin) }
            org.famlogic.feature.vault.VaultCard(model.vault)
        }
        GroupFeature.Appearance -> AppearanceCard(state.prefs, systemDark, model::setPrefs)
    }
    if (state.notice.isNotEmpty()) FamBanner(BannerKind.Info, state.notice)
    if (state.error.isNotEmpty()) FamBanner(BannerKind.Error, state.error)
}
