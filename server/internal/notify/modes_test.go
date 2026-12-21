package notify

import (
	"testing"
	"time"
)

var noon = time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)

func TestDecideModes(t *testing.T) {
	cases := []struct {
		name     string
		p        Prefs
		priority string
		want     Outcome
	}{
		{"all alerts", Prefs{Mode: "all"}, Normal, Alert},
		{"default is all", Prefs{}, Normal, Alert},
		{"important only counts ordinary", Prefs{Mode: "important"}, Normal, CountOnly},
		{"important only alerts important", Prefs{Mode: "important"}, Important, Alert},
		{"important only alerts urgent", Prefs{Mode: "important"}, Urgent, Alert},
		{"silent counts", Prefs{Mode: "silent"}, Important, CountOnly},
		{"muted does nothing", Prefs{Mode: "muted"}, Normal, Nothing},
		{"urgent breaks through a mute", Prefs{Mode: "muted"}, Urgent, Alert},
		{"urgent breaks through silent", Prefs{Mode: "silent"}, Urgent, Alert},
		{"important does not break through a mute", Prefs{Mode: "muted"}, Important, Nothing},
	}
	for _, c := range cases {
		got, err := Decide(c.p, c.priority, noon)
		if err != nil || got != c.want {
			t.Errorf("%s: %v %v", c.name, got, err)
		}
	}
}

func TestTemporaryMute(t *testing.T) {
	p := Prefs{Mode: "all", MuteUntil: noon.Add(time.Hour).Format(time.RFC3339)}
	if got, _ := Decide(p, Important, noon); got != Nothing {
		t.Fatalf("running mute: %v", got)
	}
	if got, _ := Decide(p, Urgent, noon); got != Alert {
		t.Fatalf("urgent during a temporary mute: %v", got)
	}
	if got, _ := Decide(p, Important, noon.Add(2*time.Hour)); got != Alert {
		t.Fatalf("ended mute: %v", got)
	}
	if _, err := Decide(Prefs{MuteUntil: "tomorrow"}, Normal, noon); err == nil {
		t.Fatal("a bad mute time is an error")
	}
}

func TestQuietHours(t *testing.T) {
	p := Prefs{Mode: "all", QuietEnabled: true, QuietStart: "22:00", QuietEnd: "07:00", Timezone: "America/Chicago"}
	// 12:00 UTC is 06:00 in Chicago in December: still quiet across midnight.
	if got, _ := Decide(p, Normal, noon); got != CountOnly {
		t.Fatalf("quiet across midnight: %v", got)
	}
	if got, _ := Decide(p, Urgent, noon); got != Alert {
		t.Fatalf("urgent is never held: %v", got)
	}
	if got, _ := Decide(p, Normal, noon.Add(2*time.Hour)); got != Alert {
		t.Fatalf("after quiet hours: %v", got)
	}
	same := Prefs{QuietEnabled: true, QuietStart: "08:00", QuietEnd: "08:00"}
	if got, _ := Decide(same, Normal, noon); got != Alert {
		t.Fatalf("equal start and end is no quiet time: %v", got)
	}
	if _, err := Decide(Prefs{QuietEnabled: true, QuietStart: "x", QuietEnd: "07:00"}, Normal, noon); err == nil {
		t.Fatal("bad time is an error")
	}
}
