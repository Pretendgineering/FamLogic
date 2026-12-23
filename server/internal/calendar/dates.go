package calendar

import (
	"context"
	"sort"
	"time"
)

// BirthdaysLayer is the id of the derived layer of birthdays and other
// significant dates. It is not a stored calendar: nothing in it can be edited,
// invited to, exported or shared from here.
const BirthdaysLayer = "layer:birthdays"

// DaysLayer is the id of the derived layer of days with a kind set for a person (a holiday, a sick day, a
// custody swap). It is read-only and each viewer sees only the people they may read.
const DaysLayer = "layer:days"

// DayShown is one day of that layer.
type DayShown struct {
	Date       string // 2026-12-25
	Title      string // "Casey: Holiday"
	SubjectRef string
}

// DaySource supplies the layer of days with a kind set. The permission check stays with the source.
type DaySource interface {
	DaysShown(ctx context.Context, a Actor, from, to time.Time) ([]DayShown, error)
}

// dayInstances turns the layer's days into all-day showings.
func dayInstances(ds []DayShown) []Instance {
	var out []Instance
	for _, d := range ds {
		start, err := time.Parse("2006-01-02", d.Date)
		if err != nil {
			continue
		}
		out = append(out, Instance{CalendarID: DaysLayer, OccurrenceKey: start.Format("2006-01-02T15:04:05") + "/" + d.SubjectRef, Title: d.Title,
			Zone: "UTC", Start: start, End: start.AddDate(0, 0, 1), AllDay: true, Derived: true, SubjectRef: d.SubjectRef})
	}
	return out
}

// dayKindInstances asks the source for what this viewer may see; a failing source shows nothing.
func (s *Service) dayKindInstances(ctx context.Context, a Actor, from, to time.Time) []Instance {
	if s.Days == nil {
		return nil
	}
	ds, err := s.Days.DaysShown(ctx, a, from, to)
	if err != nil {
		return nil
	}
	return dayInstances(ds)
}

// SignificantDate is one date that repeats every year, as the profiles side
// reports it for one viewer.
type SignificantDate struct {
	Key        string // stable per person and date, so one person appears once
	Title      string
	Kind       string // "birthday", "anniversary", "adoption"
	Month, Day int
	Year       *int // set only when the viewer may know the year
	SubjectRef string
}

// DateSource supplies the significant dates a viewer may see. The permission
// check stays with the source: it returns only what that viewer may read.
type DateSource interface {
	SignificantDates(ctx context.Context, groupID, viewerMembershipID string) ([]SignificantDate, error)
}

// dateInstances turns the viewer's significant dates into all-day showings in
// [from, to). February 29 shows on February 28 in years that have no 29th.
func dateInstances(ds []SignificantDate, from, to time.Time) []Instance {
	var out []Instance
	seen := map[string]bool{}
	for y := from.Year() - 1; y <= to.Year()+1; y++ {
		for _, d := range ds {
			if d.Month < 1 || d.Month > 12 || d.Day < 1 || d.Day > 31 || seen[d.Key+"/"+itoa(y)] {
				continue
			}
			day := d.Day
			if d.Month == 2 && day == 29 && !leap(y) {
				day = 28
			}
			start := time.Date(y, time.Month(d.Month), day, 0, 0, 0, 0, time.UTC)
			if start.Month() != time.Month(d.Month) {
				continue // a day the month does not have
			}
			if d.Year != nil && y < *d.Year {
				continue
			}
			end := start.AddDate(0, 0, 1)
			if !start.Before(to) || !end.After(from) {
				continue
			}
			seen[d.Key+"/"+itoa(y)] = true
			out = append(out, Instance{CalendarID: BirthdaysLayer, OccurrenceKey: start.Format("2006-01-02T15:04:05"), Title: d.Title,
				Zone: "UTC", Start: start, End: end, AllDay: true, Recurring: true, Derived: true, SubjectRef: d.SubjectRef})
		}
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].Title < out[j].Title })
	return out
}

func leap(y int) bool { return y%4 == 0 && (y%100 != 0 || y%400 == 0) }

func itoa(n int) string {
	if n == 0 {
		return "0"
	}
	var b []byte
	for ; n > 0; n /= 10 {
		b = append([]byte{byte('0' + n%10)}, b...)
	}
	return string(b)
}

// birthdayInstances asks the source for what this viewer may see.
func (s *Service) birthdayInstances(ctx context.Context, a Actor, from, to time.Time) []Instance {
	if s.Dates == nil {
		return nil
	}
	me, err := s.membership(ctx, a)
	if err != nil {
		return nil
	}
	ds, err := s.Dates.SignificantDates(ctx, a.GroupID, me)
	if err != nil {
		return nil // a source that fails shows nothing rather than something wrong
	}
	return dateInstances(ds, from, to)
}
