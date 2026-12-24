package push

import (
	"context"
	"errors"
	"time"

	"github.com/pretendgineering/famlogic/server/internal/notify"
)

var urgency = map[string]string{notify.Normal: "low", notify.Important: "normal", notify.Urgent: "high"}

// Deliver sends the device's pending outbox rows as Web Push messages and
// confirms each one the push service accepted. The outbox rechecks the device,
// membership and permission first, so a revoked device or a member who lost
// access gets nothing. It returns how many were sent. A device with no
// subscription is left alone: its rows wait for another channel or expire.
func Deliver(ctx context.Context, out *notify.Service, p *Service, deviceID string) (int, error) {
	items, err := out.Next(ctx, deviceID, 50)
	if err != nil || len(items) == 0 {
		return 0, err
	}
	sent := 0
	var done []string
	for _, it := range items {
		err := p.Send(ctx, deviceID, PayloadFor(it.GroupID, it.Category, it.RecordRef, notify.PreviewOf(it.Category, it.Priority, it.Preview)), urgency[it.Priority])
		if errors.Is(err, ErrGone) {
			break
		}
		if err != nil {
			return sent, err
		}
		done = append(done, it.ID)
		sent++
	}
	if _, err := out.Confirm(ctx, deviceID, done); err != nil {
		return sent, err
	}
	return sent, nil
}

// Loop delivers pending rows to every subscribed device every interval until
// ctx ends. A failure for one device is reported and does not stop the others.
func Loop(ctx context.Context, out *notify.Service, p *Service, every time.Duration, report func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		rows, err := p.DB.QueryContext(ctx, `SELECT device_id FROM push_subscriptions`)
		if err == nil {
			var devs []string
			for rows.Next() {
				var d string
				if rows.Scan(&d) == nil {
					devs = append(devs, d)
				}
			}
			rows.Close()
			for _, d := range devs {
				if _, err := Deliver(ctx, out, p, d); err != nil && ctx.Err() == nil {
					report(err)
				}
			}
		} else if ctx.Err() == nil {
			report(err)
		}
		select {
		case <-ctx.Done():
			return
		case <-t.C:
		}
	}
}
