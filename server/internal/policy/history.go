package policy

import "time"

// Record classes that 03D treats differently for people who join later.
const (
	ClassUpcomingEvent     = "upcoming_event"
	ClassPastEvent         = "past_event"
	ClassActiveTask        = "active_task"
	ClassCompletedTask     = "completed_task"
	ClassChatHistory       = "chat_history"
	ClassActiveBoardPost   = "active_board_post"
	ClassArchivedBoardPost = "archived_board_post"
	ClassMaintenanceRecord = "maintenance_history"
	ClassFinancialHistory  = "financial_history"
	ClassLocationHistory   = "location_history"
)

var historyDefault = map[string]bool{
	ClassUpcomingEvent: true, ClassActiveTask: true, ClassActiveBoardPost: true, ClassMaintenanceRecord: true,
	ClassPastEvent: false, ClassCompletedTask: false, ClassChatHistory: false, ClassArchivedBoardPost: false,
	ClassFinancialHistory: false, ClassLocationHistory: false,
}

// PreJoinVisible says whether a member may see a record made before they
// joined. It narrows access only: it never widens an audience, never exposes a
// private record, and Everyone does not override it (03D). overrides holds
// the Group Admin's per-member, per-class choices.
func PreJoinVisible(class string, recordAt, joinedAt time.Time, overrides map[string]bool) bool {
	if !recordAt.Before(joinedAt) {
		return true // made after joining: history rules do not apply
	}
	if v, ok := overrides[class]; ok {
		return v
	}
	return historyDefault[class] // unknown classes stay hidden
}
