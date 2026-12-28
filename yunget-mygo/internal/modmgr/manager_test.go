package modmgr

import (
	"testing"
)

func TestModManagerDepsConflictsProfilesAndCrashBreaker(t *testing.T) {
	dir := t.TempDir()
	mgr, err := Open(dir)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	_ = mgr.UpsertMod(ModEntry{ID: "core.utils", Name: "Utils", Version: "2.0.0", Enabled: true})
	_ = mgr.UpsertMod(ModEntry{
		ID:           "provider.quark",
		Name:         "Quark",
		Version:      "2.0.0",
		Enabled:      true,
		Dependencies: map[string]string{"core.utils": "1.5.0"},
		Conflicts:    []string{"provider.quark.legacy"},
	})
	_ = mgr.UpsertMod(ModEntry{ID: "provider.quark.legacy", Name: "Old Quark", Version: "1.0.0", Enabled: true})

	// Conflict detected
	_, issues := mgr.ResolveActivePlan()
	if len(issues) != 1 {
		t.Fatalf("expected 1 conflict issue, got %v", issues)
	}

	// Disable conflicting mod -> clean load order
	_ = mgr.SetEnabled("provider.quark.legacy", false)
	_ = mgr.SetLoadOrder([]string{"provider.quark", "core.utils"})
	plan, issues := mgr.ResolveActivePlan()
	if len(issues) != 0 || len(plan) != 2 || plan[0].ID != "provider.quark" {
		t.Fatalf("unexpected plan=%+v issues=%v", plan, issues)
	}

	// Save profile and switch
	_ = mgr.SaveProfile("clean")
	_ = mgr.SetEnabled("provider.quark", false)
	_ = mgr.SwitchProfile("clean")
	plan, _ = mgr.ResolveActivePlan()
	if len(plan) != 2 {
		t.Fatalf("profile switch should restore 2 enabled mods, got %d", len(plan))
	}

	// Crash circuit-breaker: 2 crashes quarantine the mod
	q1, _ := mgr.RecordCrash("provider.quark", "panic 1")
	if q1 {
		t.Fatalf("should not quarantine on first crash")
	}
	q2, _ := mgr.RecordCrash("provider.quark", "panic 2")
	if !q2 {
		t.Fatalf("must quarantine on second consecutive crash")
	}
	if err := mgr.SetEnabled("provider.quark", true); err == nil {
		t.Fatalf("quarantined mod must not be re-enabled without clearing quarantine")
	}

	// Safe Mode suppresses all mods
	_ = mgr.SetSafeMode(true)
	safePlan, _ := mgr.ResolveActivePlan()
	if len(safePlan) != 0 {
		t.Fatalf("SafeMode must return empty plan, got %d", len(safePlan))
	}

	// Dependency topological sort + SemVer range + profile rename/delete
	_ = mgr.SetSafeMode(false)
	_ = mgr.ClearQuarantine("provider.quark")
	_ = mgr.SetEnabled("provider.quark", true)
	_ = mgr.SetLoadOrder([]string{"provider.quark", "core.utils"})
	sorted, err := mgr.AutoSortByDependencies()
	if err != nil || len(sorted) < 2 || sorted[0] != "core.utils" {
		t.Fatalf("AutoSortByDependencies should place core.utils before provider.quark, got %v err=%v", sorted, err)
	}
	if !SatisfiesRange("2.3.1", "^2.0.0") || SatisfiesRange("3.0.0", "^2.0.0") || !SatisfiesRange("2.1.9", "~2.1.0") || SatisfiesRange("2.2.0", "~2.1.0") {
		t.Fatalf("SemVer range check failed")
	}
	if err := mgr.RenameProfile("clean", "主力方案"); err != nil {
		t.Fatalf("RenameProfile failed: %v", err)
	}
	if err := mgr.SwitchProfile("默认方案"); err != nil {
		t.Fatalf("SwitchProfile failed: %v", err)
	}
	if err := mgr.DeleteProfile("主力方案"); err != nil {
		t.Fatalf("DeleteProfile failed: %v", err)
	}
}
