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

func TestValidateResearch(t *testing.T) {
	def := func(needs ...ResearchID) ResearchDef {
		return ResearchDef{Name: "x", Branch: "industry", Tier: 1, CostCredits: 1, Seconds: 1, Data: map[ResourceID]int{ResourceData: 1}, Requires: needs}
	}
	if err := validateResearch(map[ResearchID]ResearchDef{"a": def(), "b": def("a")}); err != nil {
		t.Errorf("good research: %v", err)
	}
	loop := map[ResearchID]ResearchDef{"a": def("b"), "b": def("a")}
	if err := validateResearch(loop); err == nil || !strings.Contains(err.Error(), "itself") {
		t.Errorf("circular research: %v", err)
	}
	if err := validateResearch(map[ResearchID]ResearchDef{"a": def("zz")}); err == nil {
		t.Error("accepted a prerequisite that does not exist")
	}
}

func TestMissingRulesAreReported(t *testing.T) {
	broken := Rules
	broken.Fleet.MinerCycleSec = 0
	if err := requireNonZero(broken); err == nil || !strings.Contains(err.Error(), "fleet.minerCycleSec") {
		t.Errorf("missing rule: %v", err)
	}
	typo := ResearchTree[ResearchFleetAI]
	typo.Effects = map[string]float64{"minning": 1.1}
	if err := validateResearch(map[ResearchID]ResearchDef{"a": typo}); err == nil {
		t.Error("accepted an unknown effect")
	}
	if err := validate(); err != nil {
		t.Errorf("shipped data: %v", err)
	}
}
