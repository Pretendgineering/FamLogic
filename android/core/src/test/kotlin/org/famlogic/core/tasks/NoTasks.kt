package org.famlogic.core.tasks

import org.famlogic.core.api.models.Member
import org.famlogic.core.api.models.Task

/** For tests that never open Tasks. */
object NoTasks : TasksBackend {
    override suspend fun list(groupId: String, tab: TaskTab): List<Task> = emptyList()
    override suspend fun members(groupId: String): List<Member> = emptyList()
    override suspend fun create(groupId: String, draft: TaskDraft): Task = error("not used")
    override suspend fun edit(groupId: String, current: Task, draft: TaskDraft): Task = error("not used")
    override suspend fun setDone(groupId: String, task: Task, done: Boolean): Task = error("not used")
    override suspend fun setItem(groupId: String, task: Task, itemId: String, done: Boolean): Task = error("not used")
    override suspend fun convert(groupId: String, task: Task, to: Task.Kind, rule: String, addItems: List<String>, preview: Boolean, confirmed: Boolean): org.famlogic.core.api.models.ConvertTaskResult = error("not used")
    override suspend fun delete(groupId: String, taskId: String) = error("not used")
}
