package org.famlogic.feature.cameras

import android.graphics.BitmapFactory
import androidx.compose.foundation.Image
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.fillMaxWidth
import androidx.compose.runtime.Composable
import androidx.compose.runtime.DisposableEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.runtime.remember
import androidx.compose.ui.Modifier
import androidx.compose.ui.graphics.asImageBitmap
import androidx.compose.ui.layout.ContentScale
import androidx.compose.ui.semantics.contentDescription
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Camera
import org.famlogic.core.cameras.CameraPicture
import org.famlogic.core.cameras.CameraWords
import org.famlogic.core.cameras.CamerasModel
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamSkeleton
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/**
 * Cameras: a picture from a home camera, on request. It is read when asked, shown with the time it was taken and dropped when hidden
 * or when this screen closes; nothing is kept. This is a snapshot, never live video, and says so.
 */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun CamerasCard(model: CamerasModel, isGroupAdmin: Boolean) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    DisposableEffect(model) { onDispose { model.close() } }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Cameras", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        if (!s.loaded) { FamSkeleton(lines = 3); return@Column }
        val v = s.viewing
        if (v != null) {
            FamText("Who can view ${v.camera.name}", weight = FontWeight.SemiBold)
            FamText("Being in the group, or being an admin, does not let anyone see a camera. Tick each person who may.", style = FamTextStyle.Hint, color = c.muted)
            if (!v.loaded) FamSkeleton(lines = 2)
            for (m in v.members) {
                org.famlogic.core.ui.FamCheckLine(m.membershipId in v.granted, { model.setViewer(m.membershipId, it) }, m.displayName, text = m.displayName)
            }
            FamButton("Done", model::closeViewers)
            return@Column
        }
        if (s.disconnecting) {
            FamText("Disconnect Frigate?", weight = FontWeight.SemiBold)
            FamText(CameraWords.DISCONNECT_ABOUT)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Keep it", model::keepFrigate, kind = ButtonKind.Secondary)
                FamButton("Disconnect", model::confirmDisconnect)
            }
            return@Column
        }
        val r = s.removing
        if (r != null) {
            FamText("Remove this camera?", weight = FontWeight.SemiBold)
            FamText("${r.name} and everyone's viewing grants for it will be removed. The camera itself is not touched.")
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                FamButton("Keep it", model::keep, kind = ButtonKind.Secondary)
                FamButton("Remove camera", model::confirmRemove)
            }
            return@Column
        }
        if (s.cameras.isEmpty()) FamText(if (isGroupAdmin) CameraWords.NONE_ADMIN else CameraWords.NONE, style = FamTextStyle.Hint, color = c.muted)
        for (cam in s.cameras) CameraRow(model, cam, s.pictures[cam.id], s.notes[cam.id].orEmpty(), s.busy == "show:${cam.id}", isGroupAdmin)
        s.alerts?.let { prefs -> if (s.cameras.any { it.canView }) MyAlerts(model, prefs, s.alertError) }
        val fr = s.frigate
        if (isGroupAdmin && s.cameras.isNotEmpty() && fr != null) FrigateSection(model, s, fr)
        if (isGroupAdmin) {
            FamText("Add a camera", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            FamText("Give the address that answers with one picture. The server admin must have listed its address first. The password stays on the server.", style = FamTextStyle.Hint, color = c.muted)
            val f = s.form
            FamField("Name", f.name, { model.editForm(f.copy(name = it.take(60))) })
            FamField("Picture address", f.address, { model.editForm(f.copy(address = it)) })
            FamField("Username (if the camera asks)", f.username, { model.editForm(f.copy(username = it)) })
            FamField("Password", f.password, { model.editForm(f.copy(password = it)) }, password = true)
            FamButton("Add camera", model::add, busy = s.busy == "add", enabled = f.valid && s.busy != "add")
        }
    }
}

/** The person's own choice to be told when a camera sees something, and about what. */
@Composable
private fun MyAlerts(model: CamerasModel, prefs: org.famlogic.core.api.models.CameraAlertPrefs, error: String) {
    val c = Fam.colors
    FamText("My alerts", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    FamText(CameraWords.ALERTS_ABOUT, style = FamTextStyle.Hint, color = c.muted)
    if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
    org.famlogic.core.ui.FamCheckLine(prefs.enabled, { model.setAlerts(it, prefs.labels) }, "Alert me when a camera sees something", text = "Alert me when a camera sees something")
    if (prefs.enabled) {
        FamText("Tell me about", weight = FontWeight.SemiBold)
        for (k in CameraWords.kindsToShow(prefs.labels)) {
            org.famlogic.core.ui.FamCheckLine(k in prefs.labels, { model.setAlerts(true, CameraWords.toggleKind(prefs.labels, k, it)) }, CameraWords.kindLabel(k), text = CameraWords.kindLabel(k))
        }
    }
}

/** Group Admin: connect Frigate and match each camera to its name there. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun FrigateSection(model: CamerasModel, s: org.famlogic.core.cameras.CamerasState, fr: org.famlogic.core.api.models.CameraFrigate) {
    val c = Fam.colors
    FamText("Camera alerts from Frigate", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
    if (s.frigateError.isNotEmpty()) FamBanner(BannerKind.Error, s.frigateError)
    if (fr.connected) {
        FamText(CameraWords.frigateConnected(fr.host.orEmpty()), style = FamTextStyle.Hint, color = c.muted)
        if (fr.status == org.famlogic.core.api.models.CameraFrigate.Status.offline) FamBanner(BannerKind.Warn, CameraWords.FRIGATE_OFFLINE)
        for (cam in s.cameras) {
            FamField("${cam.name}: name in Frigate", s.matches[cam.id].orEmpty(), { model.editMatch(cam.id, it) })
            FamButton("Save match for ${cam.name}", { model.saveMatch(cam.id) }, kind = ButtonKind.Secondary)
        }
        FamButton("Disconnect Frigate", model::askDisconnect, kind = ButtonKind.Secondary)
    } else {
        FamText(CameraWords.FRIGATE_ABOUT, style = FamTextStyle.Hint, color = c.muted)
        val f = s.frigateForm
        FamField("Frigate address", f.address, { model.editFrigate(f.copy(address = it)) })
        FamField("Frigate username (if it asks)", f.username, { model.editFrigate(f.copy(username = it)) })
        FamField("Frigate password", f.password, { model.editFrigate(f.copy(password = it)) }, password = true)
        FamButton("Connect Frigate", model::connectFrigate, busy = s.busy == "frigate", enabled = f.valid && s.busy != "frigate")
    }
}

@OptIn(ExperimentalLayoutApi::class)
@Composable
private fun CameraRow(model: CamerasModel, cam: Camera, pic: CameraPicture?, note: String, busy: Boolean, admin: Boolean) {
    val c = Fam.colors
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(1))) {
            FamText(cam.name, style = FamTextStyle.Card)
            if (cam.status == Camera.Status.offline) FamText("Offline", style = FamTextStyle.Hint, color = c.muted)
            val host = cam.host
            if (admin && !host.isNullOrEmpty()) FamText(host, style = FamTextStyle.Hint, color = c.muted)
        }
        if (pic != null) {
            val image = remember(pic) { BitmapFactory.decodeByteArray(pic.bytes, 0, pic.bytes.size)?.asImageBitmap() }
            if (image != null) Image(image, "Picture from ${cam.name}", modifier = Modifier.fillMaxWidth(), contentScale = ContentScale.FillWidth)
            FamText(CameraWords.taken(pic.takenAt), style = FamTextStyle.Hint, color = c.muted)
        }
        if (note.isNotEmpty()) FamText(note)
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            if (cam.canView) {
                FamButton(if (pic != null) "Refresh picture" else "Show picture", { model.show(cam) }, busy = busy, enabled = !busy)
                if (pic != null) FamButton("Hide", { model.hide(cam.id) }, kind = ButtonKind.Secondary)
            } else if (admin) {
                FamText("You do not have a viewing grant for this camera.", style = FamTextStyle.Hint, color = c.muted)
            }
            if (admin) {
                FamButton("Who can view", { model.openViewers(cam) }, kind = ButtonKind.Secondary)
                FamButton("Remove", { model.askRemove(cam) }, kind = ButtonKind.Secondary)
            }
        }
    }
}
