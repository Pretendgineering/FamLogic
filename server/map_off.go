package main

import "time"

// Map switched off: nobody's whereabouts are taken in, shown or acted on. What was there stays
// saved and is back when Map is. The one exception is an SOS: while it's on, the family sees
// where that person is.

const sosFixAge = 30 * time.Minute // with Map off, an older fix would send help to the wrong place

func (s *Store) mapOnLocked() bool { return s.modulesLocked().Enabled["thereabouts"] }

// sosFix: m has an SOS on, and a location from around then or since.
func sosFix(m *Member) bool {
	return m.SOSSince != 0 && m.Loc != nil && m.Loc.Time >= m.SOSSince-sosFixAge.Milliseconds()
}

// withoutWhereabouts takes where someone is, and has been, out of a copy of them.
func withoutWhereabouts(m *Member) {
	if !sosFix(m) {
		m.Loc = nil
	}
	m.TrailHours, m.TripDays, m.Presence = 0, 0, nil
}

// mapTimeline are the timeline's items that belong to Map.
var mapTimeline = map[string]bool{EventArrived: true, EventLeft: true, EventCheckIn: true, EventTrip: true, EventDriveStart: true}
