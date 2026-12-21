package org.famlogic.core.session

import org.famlogic.core.api.models.GroupMembership

/** Which group to show, and why a group cannot be used. The same rules as the web client. */
object GroupRules {
    /** A group someone can use right now: not suspended, not archived, not being deleted. */
    fun usable(g: GroupMembership): Boolean =
        !g.suspended && !g.archived && g.deletionState == GroupMembership.DeletionState.DeletionNone

    /** The remembered group if it is still there and usable, else the first usable one. */
    fun chooseActive(groups: List<GroupMembership>, remembered: String?): GroupMembership? {
        val live = groups.filter(::usable)
        return live.firstOrNull { it.groupId == remembered } ?: live.firstOrNull()
    }

    /** Plain words for why a group cannot be used, or null when it can. */
    fun whyUnavailable(g: GroupMembership): String? = when {
        g.suspended -> "Your membership is suspended by a group admin."
        g.deletionState == GroupMembership.DeletionState.DeletionRequested -> "Waiting for a second admin to approve deleting this group."
        g.deletionState == GroupMembership.DeletionState.DeletionRecovering -> "This group was deleted and can still be restored."
        g.archived -> "This group is archived. It is read-only until an admin reactivates it."
        else -> null
    }
}
