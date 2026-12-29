package catalog

import (
	"strings"
	"testing"
)

func TestDecodeStrictRejectsTypos(t *testing.T) {
	for _, raw := range []string{`[{"id":"x","basePrise":5}]`, `[] []`, `{}`} {
		if _, err := decodeStrict[[]ResourceDef]([]byte(raw)); err == nil {
			t.Errorf("accepted %s", raw)
		}
	}
}

func TestValidatePrereqs(t *testing.T) {
	loop := map[ResearchID]ResearchDef{"a": {Prereq: "b"}, "b": {Prereq: "a"}}
	if err := validatePrereqs(loop); err == nil || !strings.Contains(err.Error(), "itself") {
		t.Errorf("circular research: %v", err)
	}
	if err := validatePrereqs(map[ResearchID]ResearchDef{"a": {Prereq: "zz"}}); err == nil {
		t.Error("accepted a prerequisite that does not exist")
	}
}

func TestMissingRulesAreReported(t *testing.T) {
	broken := Rules
	broken.Fleet.MinerCycleSec = 0
	if err := requireNonZero(broken); err == nil || !strings.Contains(err.Error(), "fleet.minerCycleSec") {
		t.Errorf("missing rule: %v", err)
	}
	if err := validate(); err != nil {
		t.Errorf("shipped data: %v", err)
	}
}
