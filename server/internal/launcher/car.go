package launcher

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"sort"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/records"
)

// CarFunctions are what a car screen can do. The parked-only ones can never be opened while driving; Safety and Calls
// never close. Every default is Proposed (the coordinator's strictest picks, 23 December 2026, not yet Taylor's).
var (
	carFunctions    = []string{"navigation", "calls", "media", "safety", "maintenance", "fuel", "driver_card", "rides", "settings"}
	carParkedOnly   = map[string]bool{"maintenance": true, "fuel": true, "driver_card": true}
	carAlwaysOpen   = []string{"calls", "safety"}
	carDefaultOpen  = []string{"navigation", "calls", "media", "safety"}
	maxCarDrivers   = 12
	maxCarVehicleID = 64
)

// CarDriver is a person who may be chosen as the driver on this car screen.
type CarDriver struct {
	MembershipID string `json:"membershipId"`
	Name         string `json:"name"`
}

// CarProfile is the car side of a Launcher device in car mode.
type CarProfile struct {
	VehicleID        string      `json:"vehicleId"`
	Drivers          []CarDriver `json:"drivers"`
	OpenWhileDriving []string    `json:"openWhileDriving"`
}

// CarInput is what a person with the right saves.
type CarInput struct {
	VehicleID        string
	Drivers          []string
	OpenWhileDriving []string
}

func (s *Service) carDevice(ctx context.Context, a records.Actor, deviceID string) (Device, error) {
	d, err := s.GetDevice(ctx, a, deviceID)
	if err != nil {
		return Device{}, err
	}
	if d.Mode != "car" {
		return Device{}, bad("only a device in car mode has a car profile")
	}
	return d, nil
}

// GetCar reads a car device's profile. Anyone who may see the device may; none saved means the strictest defaults.
func (s *Service) GetCar(ctx context.Context, a records.Actor, deviceID string) (CarProfile, error) {
	if _, err := s.carDevice(ctx, a, deviceID); err != nil {
		return CarProfile{}, err
	}
	out := CarProfile{Drivers: []CarDriver{}, OpenWhileDriving: append([]string{}, carDefaultOpen...)}
	var vehicle, drivers, open string
	err := s.DB.QueryRowContext(ctx, `SELECT vehicle_id, drivers, open_while_driving FROM launcher_car_profiles WHERE device_id = ?`, deviceID).Scan(&vehicle, &drivers, &open)
	if errors.Is(err, sql.ErrNoRows) {
		return out, nil
	}
	if err != nil {
		return CarProfile{}, err
	}
	out.VehicleID = vehicle
	var ids []string
	_ = json.Unmarshal([]byte(drivers), &ids)
	for _, id := range ids {
		var name string
		// A driver who has since left the group drops out of the list.
		if err := s.DB.QueryRowContext(ctx, `SELECT display_name FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, id, a.GroupID).Scan(&name); err == nil {
			out.Drivers = append(out.Drivers, CarDriver{MembershipID: id, Name: name})
		}
	}
	var fns []string
	if json.Unmarshal([]byte(open), &fns) == nil {
		out.OpenWhileDriving = cleanCarOpen(fns)
	}
	return out, nil
}

// cleanCarOpen is the rule every saved list passes: Safety and Calls always open, a parked-only screen never.
func cleanCarOpen(in []string) []string {
	set := map[string]bool{}
	for _, f := range in {
		if !carParkedOnly[f] {
			set[f] = true
		}
	}
	for _, f := range carAlwaysOpen {
		set[f] = true
	}
	out := []string{}
	for _, f := range carFunctions {
		if set[f] {
			out = append(out, f)
		}
	}
	return out
}

// SaveCar changes a car device's profile. Needs edit_shared, like the device's other settings.
func (s *Service) SaveCar(ctx context.Context, a records.Actor, deviceID string, in CarInput) (CarProfile, error) {
	me, err := s.member(ctx, a)
	if err != nil {
		return CarProfile{}, err
	}
	if _, err := s.carDevice(ctx, a, deviceID); err != nil {
		return CarProfile{}, err
	}
	if !s.may(ctx, a, "edit_shared") {
		return CarProfile{}, ErrNotAllowed
	}
	if len(in.VehicleID) > maxCarVehicleID {
		return CarProfile{}, bad("a vehicle id is at most %d characters", maxCarVehicleID)
	}
	known := map[string]bool{}
	for _, f := range carFunctions {
		known[f] = true
	}
	for _, f := range in.OpenWhileDriving {
		switch {
		case !known[f]:
			return CarProfile{}, bad("%q is not something a car screen does", f)
		case carParkedOnly[f]:
			return CarProfile{}, bad("%s can only be opened when parked", f)
		}
	}
	if len(in.Drivers) > maxCarDrivers {
		return CarProfile{}, bad("a car screen has up to %d drivers", maxCarDrivers)
	}
	seen := map[string]bool{}
	drivers := []string{}
	for _, id := range in.Drivers {
		if seen[id] {
			continue
		}
		seen[id] = true
		var n int
		if err := s.DB.QueryRowContext(ctx, `SELECT COUNT(*) FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, id, a.GroupID).Scan(&n); err != nil {
			return CarProfile{}, err
		}
		if n == 0 {
			return CarProfile{}, bad("a driver must be a member of this group")
		}
		drivers = append(drivers, id)
	}
	sort.Strings(drivers)
	dj, _ := json.Marshal(drivers)
	oj, _ := json.Marshal(cleanCarOpen(in.OpenWhileDriving))
	now := s.now().UTC().Format(time.RFC3339)
	if _, err := s.DB.ExecContext(ctx, `INSERT INTO launcher_car_profiles (device_id, vehicle_id, drivers, open_while_driving, updated_by, updated_at) VALUES (?, ?, ?, ?, ?, ?)
		ON CONFLICT(device_id) DO UPDATE SET vehicle_id = excluded.vehicle_id, drivers = excluded.drivers, open_while_driving = excluded.open_while_driving, updated_by = excluded.updated_by, updated_at = excluded.updated_at`,
		deviceID, in.VehicleID, string(dj), string(oj), me, now); err != nil {
		return CarProfile{}, err
	}
	return s.GetCar(ctx, a, deviceID)
}
