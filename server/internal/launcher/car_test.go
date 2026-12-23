package launcher

import (
	"errors"
	"reflect"
	"testing"
)

func carDevice(f *fx, mode string) DeviceInput {
	return DeviceInput{Name: "Family van", Mode: mode, Zone: "UTC", Level: "launch"}
}

func TestACarProfileStartsStrictAndOnlyGuardiansChangeIt(t *testing.T) {
	f, ctx := newFx(t)
	d, err := f.c.SaveDevice(ctx, f.robin, carDevice(f, "car"))
	if err != nil {
		t.Fatal(err)
	}
	p, err := f.c.GetCar(ctx, f.casey, d.ID)
	if err != nil || len(p.Drivers) != 0 || !reflect.DeepEqual(p.OpenWhileDriving, []string{"navigation", "calls", "media", "safety"}) {
		t.Fatalf("strict defaults: %+v %v", p, err)
	}
	if _, err := f.c.SaveCar(ctx, f.casey, d.ID, CarInput{Drivers: []string{f.caseyMem}}); !errors.Is(err, ErrNotAllowed) {
		t.Fatalf("a child cannot change a car screen: %v", err)
	}
	got, err := f.c.SaveCar(ctx, f.robin, d.ID, CarInput{VehicleID: "veh_van", Drivers: []string{f.robinMem, f.julesMem, f.robinMem}, OpenWhileDriving: []string{"media", "settings"}})
	if err != nil || got.VehicleID != "veh_van" || len(got.Drivers) != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	// Calls and Safety are always kept open, in the one fixed order.
	if !reflect.DeepEqual(got.OpenWhileDriving, []string{"calls", "media", "safety", "settings"}) {
		t.Fatalf("%v", got.OpenWhileDriving)
	}
}

func TestACarProfileRefusesWhatCouldLoosenTheRules(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDevice(ctx, f.robin, carDevice(f, "car"))
	for _, open := range [][]string{{"fuel"}, {"maintenance"}, {"driver_card"}, {"warp_drive"}} {
		if _, err := f.c.SaveCar(ctx, f.robin, d.ID, CarInput{OpenWhileDriving: open}); !errors.Is(err, ErrBad) {
			t.Fatalf("%v should be refused: %v", open, err)
		}
	}
	if _, err := f.c.SaveCar(ctx, f.robin, d.ID, CarInput{Drivers: []string{"mem_stranger"}}); !errors.Is(err, ErrBad) {
		t.Fatalf("a driver outside the group: %v", err)
	}
	long := make([]byte, 65)
	if _, err := f.c.SaveCar(ctx, f.robin, d.ID, CarInput{VehicleID: string(long)}); !errors.Is(err, ErrBad) {
		t.Fatalf("a long vehicle id: %v", err)
	}
}

func TestOnlyACarDeviceHasACarProfile(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDevice(ctx, f.robin, carDevice(f, "standard"))
	if _, err := f.c.GetCar(ctx, f.robin, d.ID); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if _, err := f.c.SaveCar(ctx, f.robin, d.ID, CarInput{}); !errors.Is(err, ErrBad) {
		t.Fatalf("%v", err)
	}
	if _, err := f.c.GetCar(ctx, f.robin, "dev_nope"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("%v", err)
	}
}

func TestADriverWhoLeavesTheGroupDropsOut(t *testing.T) {
	f, ctx := newFx(t)
	d, _ := f.c.SaveDevice(ctx, f.robin, carDevice(f, "car"))
	f.c.SaveCar(ctx, f.robin, d.ID, CarInput{Drivers: []string{f.robinMem, f.caseyMem}})
	f.db.Exec(`UPDATE memberships SET removed_at = 'x' WHERE id = ?`, f.caseyMem)
	p, _ := f.c.GetCar(ctx, f.robin, d.ID)
	if len(p.Drivers) != 1 || p.Drivers[0].MembershipID != f.robinMem {
		t.Fatalf("%+v", p.Drivers)
	}
}
