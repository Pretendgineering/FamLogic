package org.famlogic.feature.launcher

import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.setValue
import androidx.compose.ui.Modifier
import org.famlogic.core.launcher.AppInfo
import org.famlogic.core.launcher.DeviceInfo
import org.famlogic.core.launcher.LauncherModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText

/**
 * "Which tablet is this?" For a child's tablet. A tablet a grown-up already added is picked from the list. A
 * grown-up holding a new tablet signs in on it and adds it here, choosing whose it is, so nothing has to be done
 * on another device first. Until a device is picked, nothing is restricted.
 */
@Composable
fun ChooseDevice(
    model: LauncherModel, groupId: String, apps: List<AppInfo>, onSkip: () -> Unit, modifier: Modifier = Modifier,
    onBack: (() -> Unit)? = null, zone: String = java.util.TimeZone.getDefault().id, defaultName: String = "Tablet",
    step: Int = 3, of: Int = 4, onBeforeAdd: () -> Unit = {}, onAdded: () -> Unit = {}, onAddFailed: () -> Unit = {}, canSkip: Boolean = false,
) {
    val s by model.state.collectAsState()
    LaunchedEffect(groupId) { model.chooseFrom(groupId); model.loadPeople(groupId) }
    var name by remember { mutableStateOf(defaultName) }
    var who by remember { mutableStateOf("") }
    SetupFrame(step, of, modifier) {
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (s.choices.isNotEmpty()) FamCard(title = "Is this tablet already in the list?") {
            FamText("A grown-up has already added it. Pick it so its rules apply here.")
            s.choices.forEach { d: DeviceInfo ->
                FamButton("${d.name}${if (d.managed) "" else " (no rules)"}", { model.choose(d, apps) })
            }
        }
        if (s.people.isNotEmpty()) FamCard(title = "Add this tablet") {
            FamText("A grown-up can add it now. Whose tablet is it?")
            s.people.forEach { (id, person) -> FamChoice(person, who == id, { who = id }) }
            FamField("Name for this tablet", name, { name = it })
            FamButton("Add this tablet", { model.addThisDevice(groupId, name, who, zone, onBeforeAdd, onAdded, onAddFailed) }, busy = s.adding)
            FamText("You are then signed out of this tablet so the child signs in as themselves. Set which apps open and when from Screen time.", color = Fam.colors.muted)
        } else if (s.choices.isEmpty()) FamCard(title = "Add this tablet") {
            FamText("A grown-up signs in on this tablet to add it. If you are the grown-up, go back and sign in with your own account.", color = Fam.colors.muted)
        }
        // Only a Group Admin may drop the rules: a child who is signed in here must not be able to skip them.
        if (canSkip) FamButton("None of these. Use this device without rules.", onSkip, kind = ButtonKind.Secondary)
        else FamText("To use this tablet without rules, ask a grown-up to sign in and choose that.", color = Fam.colors.muted)
        onBack?.let { FamButton("Back to what this device is", it, kind = ButtonKind.Secondary) }
    }
}
