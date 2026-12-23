package org.famlogic.feature.tasks

import androidx.compose.foundation.layout.Arrangement
import androidx.compose.foundation.layout.Column
import androidx.compose.foundation.layout.ExperimentalLayoutApi
import androidx.compose.foundation.layout.FlowRow
import androidx.compose.foundation.layout.Row
import androidx.compose.runtime.Composable
import androidx.compose.runtime.getValue
import androidx.compose.runtime.mutableStateOf
import androidx.compose.runtime.remember
import androidx.compose.runtime.saveable.rememberSaveable
import androidx.compose.runtime.setValue
import androidx.compose.ui.Alignment
import androidx.compose.ui.Modifier
import androidx.compose.ui.text.font.FontWeight
import org.famlogic.core.api.models.Task
import org.famlogic.core.tasks.DraftItem
import org.famlogic.core.tasks.Editing
import org.famlogic.core.tasks.TaskDraft
import org.famlogic.core.tasks.TaskTime
import org.famlogic.core.tasks.TasksModel
import org.famlogic.core.tasks.TasksState
import org.famlogic.core.ui.BannerKind
import org.famlogic.core.ui.ButtonKind
import org.famlogic.core.calendar.reminderLabel
import org.famlogic.core.calendar.reminderOptions
import org.famlogic.core.calendar.toggleReminder
import org.famlogic.core.ui.Fam
import org.famlogic.core.ui.FamBanner
import org.famlogic.core.ui.FamButton
import org.famlogic.core.ui.FamCard
import org.famlogic.core.ui.FamCheckbox
import org.famlogic.core.ui.FamDateTimeField
import org.famlogic.core.ui.FamField
import org.famlogic.core.ui.FamText
import org.famlogic.core.ui.FamTextStyle

private val priorities = listOf(
    Task.Priority.low to "Low", Task.Priority.normal to "Normal", Task.Priority.high to "High", Task.Priority.urgent to "Urgent",
)

/** Add or change one task. Only the title is needed; the rest is on demand. */
@OptIn(ExperimentalLayoutApi::class)
@Composable
fun TaskEditor(state: TasksState, model: TasksModel, editing: Editing) {
    val task = (editing as? Editing.Existing)?.task
    val init = remember(editing) { task?.let(TaskDraft::of) ?: TaskDraft() }
    var title by rememberSaveable(editing) { mutableStateOf(init.title) }
    var notes by rememberSaveable(editing) { mutableStateOf(init.notes) }
    var priority by rememberSaveable(editing) { mutableStateOf(init.priority.value) }
    var due by rememberSaveable(editing) { mutableStateOf(TaskTime.toLocalInput(init.due)) }
    var more by rememberSaveable(editing) { mutableStateOf(task != null) }
    var dueError by rememberSaveable(editing) { mutableStateOf("") }
    val items = remember(editing) { mutableStateOf(init.items.ifEmpty { emptyList() }) }
    var assignees by remember(editing) { mutableStateOf(init.assignees) }
    var prerequisites by remember(editing) { mutableStateOf(init.prerequisites) }
    var reminders by remember(editing) { mutableStateOf(init.reminders) }
    var onlyKinds by remember(editing) { mutableStateOf(init.onlyKinds) }
    var exceptKinds by remember(editing) { mutableStateOf(init.exceptKinds) }
    val others = state.all.filter { it.id != task?.id && it.status == Task.Status.open }

    fun toggle(list: List<String>, id: String) = if (id in list) list - id else list + id

    FamCard(title = if (task == null) "New task" else "Change task") {
        if (state.editorError.isNotEmpty()) FamBanner(BannerKind.Error, state.editorError)
        FamField("Title", title, { title = it })
        if (!more) {
            FamButton("More options", { more = true }, kind = ButtonKind.Secondary)
        } else {
            FamField("Notes", notes, { notes = it }, singleLine = false)
            FamText("Priority", weight = FontWeight.SemiBold)
            FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(2)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                for ((p, label) in priorities) FamButton(label, { priority = p.value }, kind = if (priority == p.value) ButtonKind.Primary else ButtonKind.Secondary)
            }
            FamDateTimeField("Due", due, { due = it; dueError = "" }, error = dueError)
            if (due.isNotBlank()) {
                FamText("Remind before it is due", weight = FontWeight.SemiBold)
                for (m in reminderOptions(reminders)) CheckRow(reminderLabel(m), m in reminders, "Remind $m minutes before") { reminders = toggleReminder(reminders, m, m !in reminders) }
                if (reminders.isNotEmpty() && state.dayKinds.isNotEmpty()) {
                    FamText("Only remind people on these kinds of day (none ticked means every day):", style = FamTextStyle.Hint, color = Fam.colors.muted)
                    for ((id, name) in state.dayKinds) CheckRow(name, id in onlyKinds, "Only remind on $name") { onlyKinds = toggle(onlyKinds, id) }
                    FamText("Do not remind people on these kinds of day:", style = FamTextStyle.Hint, color = Fam.colors.muted)
                    for ((id, name) in state.dayKinds) CheckRow(name, id in exceptKinds, "Do not remind on $name") { exceptKinds = toggle(exceptKinds, id) }
                    FamText("Someone whose kind of day is not known is still reminded.", style = FamTextStyle.Hint, color = Fam.colors.muted)
                }
                if (state.held.isNotEmpty()) FamText("Held for you because of your kind of day: ${state.held.joinToString(", ") { it.take(10) }}.", style = FamTextStyle.Hint, color = Fam.colors.muted)
            }
            FamText("Items", weight = FontWeight.SemiBold)
            Column(verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                items.value.forEachIndexed { i, it ->
                    Row(verticalAlignment = Alignment.CenterVertically, horizontalArrangement = Arrangement.spacedBy(Fam.space(2))) {
                        FamField("Item ${i + 1}", it.text, { t -> items.value = items.value.toMutableList().also { l -> l[i] = it.copy(text = t) } }, modifier = Modifier.weight(1f))
                        FamButton("Remove", { items.value = items.value.filterIndexed { j, _ -> j != i } }, kind = ButtonKind.Secondary)
                    }
                }
                FamButton("Add item", { items.value = items.value + DraftItem(null, "", false) }, kind = ButtonKind.Secondary)
            }
            if (state.members.isNotEmpty()) {
                FamText("For", weight = FontWeight.SemiBold)
                for (m in state.members) CheckRow(m.displayName, m.membershipId in assignees) { assignees = toggle(assignees, m.membershipId) }
            }
            if (others.isNotEmpty()) {
                FamText("Waits on", weight = FontWeight.SemiBold)
                for (o in others) CheckRow(o.title, o.id in prerequisites) { prerequisites = toggle(prerequisites, o.id) }
            }
        }
        FlowRow(horizontalArrangement = Arrangement.spacedBy(Fam.space(3)), verticalArrangement = Arrangement.spacedBy(Fam.space(2))) {
            FamButton("Save", {
                val server = TaskTime.toServer(due)
                if (server == null) { dueError = "Write the due time like 2026-12-24 18:00, or leave it empty."; return@FamButton }
                model.save(
                    TaskDraft(
                        title, notes, Task.Priority.entries.first { it.value == priority }, server,
                        items.value, assignees, prerequisites, reminders = if (server.isEmpty()) emptyList() else reminders, onlyKinds = onlyKinds, exceptKinds = exceptKinds,
                    ),
                )
            }, busy = state.saving)
            FamButton("Cancel", { model.edit(null) }, kind = ButtonKind.Secondary)
            if (task != null) FamButton("Convert to…", { model.startConvert(task) }, kind = ButtonKind.Secondary)
            if (task != null) FamButton("Delete", { model.edit(null); model.askDelete(task) }, kind = ButtonKind.Danger)
        }
    }
}

@Composable
private fun CheckRow(label: String, checked: Boolean, description: String = label, onToggle: () -> Unit) {
    Row(verticalAlignment = Alignment.CenterVertically) {
        FamCheckbox(checked, { onToggle() }, label = description)
        FamText(label, modifier = Modifier.weight(1f))
    }
}
