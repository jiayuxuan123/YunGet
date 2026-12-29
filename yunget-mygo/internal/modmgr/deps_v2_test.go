package modmgr

import (
	"strings"
	"testing"
)

func TestOptionalDependenciesLoadAfterAndCycleDiagnostics(t *testing.T) {
	m, err := Open(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	_ = m.UpsertMod(ModEntry{
		ID:                   "mod.c",
		Name:                 "Mod C",
		Version:              "1.0.0",
		Enabled:              true,
		OptionalDependencies: map[string]string{"mod.opt": ">=1.0.0"},
		LoadAfter:            []string{"mod.a"},
	})
	_ = m.UpsertMod(ModEntry{
		ID:      "mod.a",
		Name:    "Mod A",
		Version: "1.0.0",
		Enabled: true,
	})
	_ = m.UpsertMod(ModEntry{
		ID:      "mod.opt",
		Name:    "Mod Opt",
		Version: "1.0.0",
		Enabled: true,
	})

	order, err := m.AutoSortByDependencies()
	if err != nil {
		t.Fatalf("AutoSortByDependencies failed: %v", err)
	}
	pos := map[string]int{}
	for i, id := range order {
		pos[id] = i
	}
	if pos["mod.a"] >= pos["mod.c"] || pos["mod.opt"] >= pos["mod.c"] {
		t.Fatalf("expected mod.a and mod.opt before mod.c, got order=%v", order)
	}

	// Cycle detection must report deterministic path A -> B -> A
	m2, _ := Open(t.TempDir())
	_ = m2.UpsertMod(ModEntry{ID: "cycle.a", Name: "A", Version: "1.0.0", Enabled: true, Dependencies: map[string]string{"cycle.b": ">=1.0.0"}})
	_ = m2.UpsertMod(ModEntry{ID: "cycle.b", Name: "B", Version: "1.0.0", Enabled: true, Dependencies: map[string]string{"cycle.a": ">=1.0.0"}})
	issues := m2.DiagnoseActive()
	foundCycle := false
	for _, iss := range issues {
		if iss.Kind == "cycle" && strings.Contains(iss.Message, "cycle.a -> cycle.b -> cycle.a") {
			foundCycle = true
		}
	}
	if !foundCycle {
		t.Fatalf("expected cycle path in diagnostics, got %+v", issues)
	}
}
