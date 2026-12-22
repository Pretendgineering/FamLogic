package maintenance

import (
	"context"
	"database/sql"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// TaskCreator makes reminder tasks through the tasks service, as the member who
// planned the job, so the task follows that person's own permissions. A person
// who has left the group makes none; people who have left are dropped from the
// assignees.
type TaskCreator struct {
	DB    *sql.DB
	Tasks *tasks.Service
}

// MakeTask implements TaskMaker.
func (c TaskCreator) MakeTask(ctx context.Context, group, asMembership, title, notes, due string, assignees []string, changeID string) error {
	var account string
	if err := c.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, asMembership, group).Scan(&account); err != nil {
		return err
	}
	var live []string
	for _, a := range assignees {
		var n int
		if err := c.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, a, group).Scan(&n); err == nil && n == 1 {
			live = append(live, a)
		}
	}
	_, err := c.Tasks.Create(ctx, records.Actor{AccountID: account, GroupID: group}, tasks.CreateInput{Title: title, Notes: notes, Due: due, Assignees: live, ChangeID: changeID})
	return err
}
