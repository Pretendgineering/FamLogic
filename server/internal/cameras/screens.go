package cameras

import (
	"context"
	"database/sql"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// A shared screen shows a camera only when an admin has granted that one screen that one
// camera. Nobody's own viewing grant, and no setting on the screen, stands in for it, and a
// screen that was never granted a camera is told the camera does not exist.

// ScreenCamera is a camera as a shared screen is shown it: its name and nothing else.
type ScreenCamera struct {
	ID   string
	Name string
}

func (s *Service) displayInGroup(ctx context.Context, groupID, displayID string) error {
	var n int
	if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM displays WHERE id = ? AND group_id = ? AND retired_at IS NULL`, displayID, groupID).Scan(&n); err != nil {
		return err
	}
	if n == 0 {
		return ErrNotFound
	}
	return nil
}

// GrantDisplay lets one shared screen show one camera. Only an admin may.
func (s *Service) GrantDisplay(ctx context.Context, a records.Actor, cameraID, displayID string) error {
	if !s.isAdmin(ctx, a) {
		return ErrNotAllowed
	}
	if err := s.cameraInGroup(ctx, a.GroupID, cameraID); err != nil {
		return err
	}
	if err := s.displayInGroup(ctx, a.GroupID, displayID); err != nil {
		return err
	}
	by, err := s.member(ctx, a)
	if err != nil {
		return err
	}
	_, err = s.DB.ExecContext(ctx, `INSERT INTO camera_display_grants (camera_id, display_id, granted_by, granted_at) VALUES (?, ?, ?, ?)
		ON CONFLICT(camera_id, display_id) DO NOTHING`, cameraID, displayID, by, s.now().UTC().Format(time.RFC3339Nano))
	return err
}

// RevokeDisplay takes the grant back. The screen's next picture is refused.
func (s *Service) RevokeDisplay(ctx context.Context, a records.Actor, cameraID, displayID string) error {
	if !s.isAdmin(ctx, a) {
		return ErrNotAllowed
	}
	if err := s.cameraInGroup(ctx, a.GroupID, cameraID); err != nil {
		return err
	}
	_, err := s.DB.ExecContext(ctx, `DELETE FROM camera_display_grants WHERE camera_id = ? AND display_id = ?`, cameraID, displayID)
	return err
}

// DisplayGrants lists the shared screens allowed to show a camera. Only an admin may ask.
func (s *Service) DisplayGrants(ctx context.Context, a records.Actor, cameraID string) ([]string, error) {
	if !s.isAdmin(ctx, a) {
		return nil, ErrNotAllowed
	}
	if err := s.cameraInGroup(ctx, a.GroupID, cameraID); err != nil {
		return nil, err
	}
	rows, err := s.DB.QueryContext(ctx, `SELECT display_id FROM camera_display_grants WHERE camera_id = ? ORDER BY granted_at, display_id`, cameraID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out = append(out, id)
	}
	return out, rows.Err()
}

// ScreenCameras lists the cameras one shared screen may show. The group and screen come from the
// screen's own sign-in, never from the request.
func (s *Service) ScreenCameras(ctx context.Context, groupID, displayID string) ([]ScreenCamera, error) {
	rows, err := s.DB.QueryContext(ctx, `SELECT c.id, c.name FROM cameras c
		JOIN camera_display_grants g ON g.camera_id = c.id AND g.display_id = ?
		WHERE c.group_id = ? ORDER BY c.created_at, c.id`, displayID, groupID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []ScreenCamera{}
	for rows.Next() {
		var c ScreenCamera
		if err := rows.Scan(&c.ID, &c.Name); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ScreenSnapshot reads a picture for a shared screen that was granted this camera. Any other
// screen is told "not found", and a grant taken back while the camera was answering still
// stops the picture.
func (s *Service) ScreenSnapshot(ctx context.Context, groupID, displayID, cameraID string) (Snapshot, error) {
	var address string
	var sealed []byte
	err := s.DB.QueryRowContext(ctx, `SELECT c.snapshot_url, c.sealed_login FROM cameras c
		JOIN camera_display_grants g ON g.camera_id = c.id AND g.display_id = ?
		JOIN displays d ON d.id = g.display_id AND d.group_id = c.group_id AND d.retired_at IS NULL
		WHERE c.id = ? AND c.group_id = ?`, displayID, cameraID, groupID).Scan(&address, &sealed)
	if errors.Is(err, sql.ErrNoRows) {
		return Snapshot{}, ErrNotFound
	}
	if err != nil {
		return Snapshot{}, err
	}
	return s.fetch(ctx, groupID, cameraID, address, sealed, func() (bool, error) {
		var n int
		err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM camera_display_grants WHERE camera_id = ? AND display_id = ?`, cameraID, displayID).Scan(&n)
		return n > 0, err
	})
}
