package profiles

import (
	"context"
	"database/sql"
	"errors"
	"sort"
	"strconv"
	"strings"
)

// SignificantDate is a date the calendar can show as a yearly layer (IDEA-084).
// The calendar turns these into read-only all-day occurrences; none is stored
// as an event, so a date disappears for a viewer the moment this stops
// returning it.
type SignificantDate struct {
	// Key is stable for a person and date, so someone who is both a profile card
	// and a contact appears once.
	Key        string
	Title      string
	Kind       string // "birthday"
	Month, Day int
	// Year is the birth year, or nil when the card gives only month and day.
	Year       *int
	SubjectRef string // the profile or contact id the date came from
}

// SignificantDates returns the dates the viewer may see: birthdays on cards they
// can read (people, and pets that are not memorials) and on contacts they can
// read. The permission check is the same one the card or contact uses to show
// the date to that person, never wider. A memorial pet and a card the viewer
// cannot read return nothing.
func (s *Service) SignificantDates(ctx context.Context, groupID, viewerMembershipID string) ([]SignificantDate, error) {
	var account string
	err := s.DB.QueryRowContext(ctx, `SELECT account_id FROM memberships WHERE id = ? AND group_id = ? AND removed_at IS NULL`, viewerMembershipID, groupID).Scan(&account)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	a := Actor{AccountID: account, GroupID: groupID}
	cards, err := s.List(ctx, a)
	if err != nil {
		return nil, err
	}
	var out []SignificantDate
	seen := map[string]bool{}
	add := func(name, birthday, ref string) {
		m, d, y, ok := splitBirthday(birthday)
		if !ok {
			return
		}
		key := "birthday:" + strings.ToLower(strings.Join(strings.Fields(name), " ")) + ":" + pad(m) + "-" + pad(d)
		if seen[key] {
			return
		}
		seen[key] = true
		sd := SignificantDate{Key: key, Title: name + "'s birthday", Kind: "birthday", Month: m, Day: d, SubjectRef: ref}
		if y != 0 {
			sd.Year = &y
		}
		out = append(out, sd)
	}
	for _, c := range cards {
		if c.Memorial {
			continue
		}
		add(shownNameOf(c), c.Birthday, c.ID)
	}
	if contacts, err := s.Contacts(ctx, a); err == nil {
		for _, c := range contacts {
			add(c.Name, c.Birthday, c.ID)
		}
	} else if !errors.Is(err, ErrNotAllowed) {
		return nil, err
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Key < out[j].Key })
	return out, nil
}

func pad(n int) string {
	if n < 10 {
		return "0" + strconv.Itoa(n)
	}
	return strconv.Itoa(n)
}

// splitBirthday reads "2016-04-09" or "--04-09".
func splitBirthday(b string) (month, day, year int, ok bool) {
	var ms, ds, ys string
	switch {
	case len(b) == 10 && b[4] == '-' && b[7] == '-':
		ys, ms, ds = b[:4], b[5:7], b[8:]
	case len(b) == 7 && strings.HasPrefix(b, "--") && b[4] == '-':
		ms, ds = b[2:4], b[5:]
	default:
		return 0, 0, 0, false
	}
	m, e1 := strconv.Atoi(ms)
	d, e2 := strconv.Atoi(ds)
	if e1 != nil || e2 != nil || m < 1 || m > 12 || d < 1 || d > 31 {
		return 0, 0, 0, false
	}
	if ys != "" {
		y, err := strconv.Atoi(ys)
		if err != nil {
			return 0, 0, 0, false
		}
		year = y
	}
	return m, d, year, true
}
