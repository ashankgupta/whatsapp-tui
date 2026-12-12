package tui

import (
	"strings"
	"testing"
)

func TestParsePoll(t *testing.T) {
	spec, err := parsePoll("Lunch? | Pizza | Sushi |  | Tacos")
	if err != nil || spec.question != "Lunch?" || strings.Join(spec.options, ",") != "Pizza,Sushi,Tacos" || spec.multi {
		t.Fatalf("spec = %+v, %v", spec, err)
	}
	spec, err = parsePoll("-m Which days? | Mon | Tue")
	if err != nil || !spec.multi || spec.question != "Which days?" {
		t.Errorf("multi = %+v, %v", spec, err)
	}
	for _, bad := range []string{"", "Only a question", "Q | one", "Q | a | A", " | a | b", "Q" + strings.Repeat(" | x", 13)} {
		if _, err := parsePoll(bad); err == nil {
			t.Errorf("parsePoll(%q) succeeded", bad)
		}
	}
	if _, err := parsePoll("Q | a | a"); err == nil || !strings.Contains(err.Error(), "twice") {
		t.Errorf("duplicate error = %v", err)
	}
}

func TestPollNeedsConnection(t *testing.T) {
	m := syntheticModel(100, 30, 1)
	if cmd := m.commandPoll("Q | a | b"); cmd != nil || m.statusMessage != "❌ Not connected" {
		t.Errorf("status = %q", m.statusMessage)
	}
	if m.commandPoll("Q"); !strings.HasPrefix(m.statusMessage, "⚠️ use /poll") {
		t.Errorf("usage status = %q", m.statusMessage)
	}
}
