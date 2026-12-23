package calendar

import (
	"context"
	"time"
)

// EventWindow tells the Bulletin Board when an event happens, so a notice linked to it can expire
// with it (spec 06O, IDEA-069). It answers for the first occurrence that has not ended by since
// (the whole series for a one-off), follows reschedules because it reads the event as it is now,
// and reports gone when the event was removed or every occurrence is cancelled or past. It
// returns only times, never the event's details, so it does not depend on who is asking.
func (s *Service) EventWindow(ctx context.Context, groupID, eventID string, since time.Time) (start, end time.Time, gone bool, err error) {
	recs, err := s.Records.ListUnfiltered(ctx, groupID, Family)
	if err != nil {
		return time.Time{}, time.Time{}, false, err
	}
	for _, r := range recs {
		if r.ID != eventID || str(r.Payload, "kind") != kindEvent || r.Deleted {
			continue
		}
		ev := eventOf(r)
		ins, err := ev.instances(since.Add(-24*time.Hour), since.Add(366*24*time.Hour))
		if err != nil {
			return time.Time{}, time.Time{}, false, err
		}
		found := false
		for _, in := range ins {
			if !(in.End.After(since) || (in.End.Equal(in.Start) && !in.Start.Before(since))) {
				continue
			}
			if !found || in.Start.Before(start) {
				start, end, found = in.Start, in.End, true
			}
		}
		return start, end, !found, nil
	}
	return time.Time{}, time.Time{}, true, nil
}

// EventVisible says whether the actor may see the event, for linking a notice to it.
func (s *Service) EventVisible(ctx context.Context, a Actor, eventID string) (bool, error) {
	if _, err := s.GetEvent(ctx, a, eventID); err != nil {
		return false, nil
	}
	return true, nil
}
