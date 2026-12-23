package api

import (
	"strings"
	"testing"
	"unicode"

	"github.com/pretendgineering/famlogic/server/internal/launcher"
	"github.com/pretendgineering/famlogic/server/internal/meetings"
	"github.com/pretendgineering/famlogic/server/internal/progress"
	"github.com/pretendgineering/famlogic/server/internal/timelines"
	"github.com/pretendgineering/famlogic/server/internal/timers"
	"github.com/pretendgineering/famlogic/server/internal/wakeclock"
)

// docs/agents/Copy.md: a line the person reads starts with a capital and ends with a full stop. The
// refusal a client shows when a tool was switched off under an open editor is the server's own words.
func TestToolOffRefusalsFollowTheCopyRules(t *testing.T) {
	for _, err := range []error{timers.ErrOff, timelines.ErrOff, meetings.ErrOff, progress.ErrOff, wakeclock.ErrOff, launcher.ErrOff} {
		m := err.Error()
		if r := []rune(m)[0]; !unicode.IsUpper(r) || !strings.HasSuffix(m, ".") || !strings.Contains(m, "switched off") {
			t.Errorf("%q should start with a capital and end with a full stop", m)
		}
	}
}
