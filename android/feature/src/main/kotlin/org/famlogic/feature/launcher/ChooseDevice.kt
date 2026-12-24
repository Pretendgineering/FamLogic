package org.famlogic.feature.launcher

import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.padding
import androidx.compose.foundation.rememberScrollState
import androidx.compose.foundation.verticalScroll
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import org.famlogic.core.launcher.AppInfo
import org.famlogic.core.launcher.DeviceInfo
import org.famlogic.core.launcher.LauncherModel
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamText

/**
 * "Which device is this?" A guardian registers a device from the web or the app; the person it belongs to picks it
 * here once. Until a device is picked, nothing is restricted. Choosing "none of these" keeps this device unmanaged.
 */
@Composable
fun ChooseDevice(model: LauncherModel, groupId: String, apps: List<AppInfo>, onSkip: () -> Unit, modifier: Modifier = Modifier, onBack: (() -> Unit)? = null) {
    val s by model.state.collectAsState()
    LaunchedEffect(groupId) { model.chooseFrom(groupId) }
    Column(modifier.verticalScroll(rememberScrollState()).padding(Fam.space(4))) {
        FamCard(title = "Which tablet is this?") {
            FamText("A grown-up adds a child's tablet under Screen time, on their own phone or the web. Pick this tablet from the list so its rules apply here.")
            if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
            val mine = s.choices
            if (mine.isEmpty()) FamText("This tablet is not in the list yet. Ask a grown-up to add it under Screen time, then come back to this page.", color = Fam.colors.muted)
            mine.forEach { d: DeviceInfo ->
                FamButton("${d.name}${if (d.managed) "" else " (no rules)"}", { model.choose(d, apps) })
            }
            FamButton("None of these. Use this device without rules.", onSkip, kind = ButtonKind.Secondary)
            onBack?.let { FamButton("Back to what this device is", it, kind = ButtonKind.Secondary) }
        }
    }
}
