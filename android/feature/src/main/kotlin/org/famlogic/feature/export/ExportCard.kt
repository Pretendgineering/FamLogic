package org.famlogic.feature.export

import androidx.activity.compose.rememberLauncherForActivityResult
import androidx.activity.result.contract.ActivityResultContracts
import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.runtime.Composable
import androidx.compose.runtime.LaunchedEffect
import androidx.compose.runtime.collectAsState
import androidx.compose.runtime.getValue
import androidx.compose.ui.Modifier
import androidx.compose.ui.platform.LocalContext
import androidx.compose.ui.semantics.heading
import androidx.compose.ui.semantics.semantics
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.export.ExportModel
import org.famlogic.core.export.ExportWords
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamChoice
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

/** Export my data: choose what to include, see what it holds, then save one zip where the person chooses. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun ExportCard(model: ExportModel) {
    val s by model.state.collectAsState()
    val c = Fam.colors
    val context = LocalContext.current
    val create = rememberLauncherForActivityResult(ActivityResultContracts.CreateDocument("application/zip")) { uri ->
        val file = model.state.value.ready
        if (uri == null || file == null) model.dismissed()
        else model.finished(runCatching { context.contentResolver.openOutputStream(uri)?.use { out -> file.inputStream().use { it.copyTo(out) } } ?: error("no stream") }.isSuccess)
    }
    // The zip is made first, so a failure never leaves an empty file in the person's downloads.
    LaunchedEffect(s.ready) { if (s.ready != null) create.launch(ExportWords.FILE_NAME) }
    Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
        FamText("Export my data", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
        FamText(ExportWords.INTRO, style = FamTextStyle.Hint, color = c.muted)
        FamText("What to include", weight = FontWeight.SemiBold)
        for ((id, label, hint) in ExportWords.choices) {
            FamChoice(label, id in s.picked, { model.toggle(id) })
            FamText(hint, style = FamTextStyle.Hint, color = c.muted)
        }
        FamDateTimeField("Tasks made from (optional)", s.from, model::typeFrom, dateOnly = true)
        FamDateTimeField("Tasks made up to (optional)", s.to, model::typeTo, dateOnly = true)
        if (s.error.isNotEmpty()) FamBanner(BannerKind.Error, s.error)
        s.preview?.let { p ->
            FamText("What the export holds", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            for (l in p.included) FamText(ExportWords.line(l))
            FamText("What it leaves out", weight = FontWeight.SemiBold, modifier = Modifier.semantics { heading() })
            for (x in p.excluded) FamText(x)
        }
        if (s.saved) FamBanner(BannerKind.Info, "The export was saved to your downloads.")
        if (s.saved && s.notIncluded > 0) FamBanner(BannerKind.Error, ExportWords.leftOut(s.notIncluded))
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("See what it holds", model::look, kind = ButtonKind.Secondary, busy = s.busy == "preview", enabled = model.canAsk(s))
            FamButton("Download", model::make, busy = s.busy == "make", enabled = model.canAsk(s))
        }
    }
}
