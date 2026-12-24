package main

import (
	"context"
	"database/sql"
	"errors"

	"github.com/pretendgineering/famlogic/server/internal/records"
	"github.com/pretendgineering/famlogic/server/internal/tasks"
)

// billTasks makes and closes the chores that bills ask for (S28). It acts as the member who made the bill, so
// the task follows that person's own permissions: with no assignees it is private to them. A member who has
// left makes none, and a task that is gone or already done is not an error when closing.
type billTasks struct {
	DB    *sql.DB
	Tasks *tasks.Service
}

func (b billTasks) actor(ctx context.Context, group, membership string) (records.Actor, error) {
	var account string
	if err := b.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, membership, group).Scan(&account); err != nil {
		return records.Actor{}, err
	}
	return records.Actor{AccountID: account, GroupID: group}, nil
}

func (b billTasks) MakeTask(ctx context.Context, group, asMembership, title, due string, assignees []string, changeID string) (string, error) {
	a, err := b.actor(ctx, group, asMembership)
	if err != nil {
		return "", err
	}
	t, err := b.Tasks.Create(ctx, a, tasks.CreateInput{Title: title, Due: due, Assignees: assignees, ChangeID: changeID})
	if err != nil {
		return "", err
	}
	return t.ID, nil
}

func (b billTasks) CloseTask(ctx context.Context, group, asMembership, taskID string) error {
	a, err := b.actor(ctx, group, asMembership)
	if err != nil {
		return nil // the person has left; nobody is left to close it for
	}
	t, err := b.Tasks.Get(ctx, a, taskID)
	if err != nil || t.Status == "done" {
		return nil
	}
	if _, err := b.Tasks.Complete(ctx, a, taskID, t.Revision, "bill-chore-close:"+taskID); err != nil && !errors.Is(err, tasks.ErrNotFound) {
		return nil
	}
	return nil
}
