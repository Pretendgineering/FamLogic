package quickadd

import (
	"reflect"
	"testing"
	"time"
)

// Wednesday 23 December 2026, mid-morning.
var now = time.Date(2026, 12, 23, 10, 0, 0, 0, time.UTC)

var cedar = []Member{{"m-robin", "Robin Cedar"}, {"m-jules", "Jules Cedar"}, {"m-jo", "Jo Lake"}, {"m-jon", "Jon Lake"}, {"m-jo2", "Jo Cedar"}}

func TestParse(t *testing.T) {
	cases := []struct {
		in                            string
		dest, title, date, tm, repeat string
		people                        []string
		questions                     []string
	}{
		{"buy milk tomorrow", "task", "Buy milk", "2026-12-24", "", "", nil, nil},
		{"Dentist Friday at 3pm", "event", "Dentist", "2026-12-25", "15:00", "", nil, nil},
		{"dentist next friday 3:30 pm", "event", "Dentist", "2027-01-01", "15:30", "", nil, nil},
		{"pay rent on Jan 1", "task", "Pay rent", "2027-01-01", "", "", nil, nil},
		{"party 28 Dec at 18:00", "event", "Party", "2026-12-28", "18:00", "", nil, nil},
		{"call grandma in 2 weeks", "task", "Call grandma", "2027-01-06", "", "", nil, nil},
		{"take out bins every monday for Jules", "task", "Take out bins", "2026-12-28", "", "FREQ=WEEKLY;BYDAY=MO", []string{"m-jules"}, nil},
		{"water plants daily", "task", "Water plants", "2026-12-23", "", "FREQ=DAILY", nil, []string{"date"}},
		{"lunch noon 12/30", "event", "Lunch", "2026-12-30", "12:00", "", nil, nil},
		{"meeting at 3", "event", "Meeting", "", "", "", nil, []string{"time", "date"}},
		{"school play 4/5", "task", "School play", "", "", "", nil, []string{"date"}},
		{"homework for Jo", "task", "Homework", "", "", "", nil, []string{"person"}},
		{"homework assign to Jon", "task", "Homework", "", "", "", []string{"m-jon"}, nil},
		{"homework for dinner", "task", "Homework for dinner", "", "", "", nil, nil},
		{"homework for Jul", "task", "Homework", "", "", "", []string{"m-jules"}, nil},
		{"homework for Sam assign to Sam", "task", "Homework", "", "", "", nil, []string{"person"}},
		{"feb 30 taxes", "task", "Taxes", "", "", "", nil, []string{"date"}},
		{"movie tonight", "task", "Movie", "2026-12-23", "19:00", "", nil, []string{"time"}},
	}
	for _, c := range cases {
		p := Parse(c.in, now, cedar)
		var qs []string
		for _, q := range p.Questions {
			qs = append(qs, q.Field)
		}
		if p.Title != c.title || p.Date != c.date || p.Time != c.tm || p.Repeat != c.repeat || !reflect.DeepEqual(p.People, c.people) || !reflect.DeepEqual(qs, c.questions) {
			t.Errorf("%q\n got %+v %v\nwant dest=%s title=%q date=%s time=%s repeat=%s people=%v q=%v", c.in, p, qs, c.dest, c.title, c.date, c.tm, c.repeat, c.people, c.questions)
		}
	}
}

func TestNeverFallsBackToEveryone(t *testing.T) {
	p := Parse("clean room for Zed", now, cedar)
	if len(p.People) != 0 || p.Ready() {
		t.Fatalf("an unknown person must stop the preview: %+v", p)
	}
}

func TestReadyOnlyWithoutQuestions(t *testing.T) {
	if !Parse("buy milk tomorrow", now, cedar).Ready() {
		t.Fatal("clear line not ready")
	}
	if Parse("", now, cedar).Ready() {
		t.Fatal("empty line ready")
	}
}
