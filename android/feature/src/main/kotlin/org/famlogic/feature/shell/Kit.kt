package org.famlogic.feature.shell

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.rememberUpdatedState
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.platform.LocalContext
import org.famlogic.core.session.Screen
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText

/** How the kit file reaches and returns from the person's own storage. Real on a phone; replaced in tests. */
class KitFiles(val save: (String) -> Unit, val choose: () -> Unit)

@Composable
fun rememberKitFiles(onSaved: () -> Unit, onChosen: (String) -> Unit, onProblem: (String) -> Unit): KitFiles {
    val context = LocalContext.current
    var pending by remember { mutableStateOf("") }
    val saved by rememberUpdatedState(onSaved)
    val chosen by rememberUpdatedState(onChosen)
    val problem by rememberUpdatedState(onProblem)
    val create = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/json")) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        runCatching { context.contentResolver.openOutputStream(uri)?.use { it.write(pending.toByteArray()) } ?: error("no stream") }
            .onSuccess { saved() }
            .onFailure { problem("The kit could not be saved there. Choose another place.") }
    }
    val open = rememberLauncherForActivityResult(ActivityResultContracts.OpenDocument()) { uri ->
        if (uri == null) return@rememberLauncherForActivityResult
        runCatching { context.contentResolver.openInputStream(uri)?.use { it.readBytes().decodeToString() } ?: error("no stream") }
            .onSuccess { chosen(it) }
            .onFailure { problem("That file could not be read. Choose the saved kit file.") }
    }
    return remember(create, open) { KitFiles(save = { text -> pending = text; create.launch("famlogic-recovery-kit.json") }, choose = { open.launch(arrayOf("application/json", "text/*", "*/*")) }) }
}

/** Save the recovery kit, then give the saved file back so the server can check it opens (spec 05C). */
@Composable
fun KitScreen(
    kit: Screen.Kit,
    busy: Boolean,
    error: String,
    onMake: (accountPassword: String, passphrase: String, again: String) -> Unit,
    files: KitFiles,
) {
    val c = Fam.colors
    var passphrase by rememberSaveable { mutableStateOf("") }
    var again by rememberSaveable { mutableStateOf("") }
    var password by rememberSaveable { mutableStateOf("") }
    FamCard(title = "Save your recovery kit") {
        val file = kit.file
        if (file == null) {
            FamText(
                "The kit holds the keys that open your backups. If this server is lost, a backup cannot be opened without it. " +
                    "Choose a passphrase and write it down; nobody can recover it for you. Keep the file and the passphrase in two different safe places, away from the server.",
                color = c.muted,
            )
            FamField("Kit passphrase (at least 12 characters)", passphrase, { passphrase = it }, password = true)
            FamField("Type the passphrase again", again, { again = it }, password = true)
            FamField("Your account password, to confirm it is you", password, { password = it }, password = true)
            if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
            FamButton("Make the kit", onClick = { onMake(password, passphrase, again) }, busy = busy)
        } else if (!kit.saved) {
            FamText("The kit is ready. Save the file somewhere safe, away from this phone's only copy of your data, such as a cloud drive or another device.", color = c.muted)
            if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
            FamButton("Save the kit file", onClick = { files.save(file) })
        } else {
            FamText("Now choose the saved file again so FamLogic can check it opens.", color = c.muted)
            if (error.isNotEmpty()) FamBanner(BannerKind.Error, error)
            FamButton("Choose the saved kit file", onClick = files.choose, busy = busy)
            FamButton("Save the file again", onClick = { files.save(file) }, kind = ButtonKind.Secondary)
        }
    }
}
