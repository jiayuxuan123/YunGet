package extkernel

import (
	"crypto/ed25519"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"time"
)

const SafeModeFlagFile = "safe_mode.flag"

// SafeModeStatus describes why cold-start safe mode is active.
type SafeModeStatus struct {
	Active bool   `json:"active"`
	Reason string `json:"reason,omitempty"`
}

// DetectSafeMode checks CLI flags (--safe-mode), env var (YUNGET_SAFE_MODE=1),
// and persisted safe_mode.flag inside dataDir.
func DetectSafeMode(args []string, dataDir string) SafeModeStatus {
	for _, a := range args {
		trimmed := strings.TrimSpace(a)
		if trimmed == "--safe-mode" || trimmed == "-safe-mode" {
			return SafeModeStatus{Active: true, Reason: "cli:--safe-mode"}
		}
	}
	if v := strings.TrimSpace(os.Getenv("YUNGET_SAFE_MODE")); v == "1" || strings.EqualFold(v, "true") {
		return SafeModeStatus{Active: true, Reason: "env:YUNGET_SAFE_MODE"}
	}
	if strings.TrimSpace(dataDir) != "" {
		flagPath := filepath.Join(dataDir, SafeModeFlagFile)
		if raw, err := os.ReadFile(flagPath); err == nil {
			reason := strings.TrimSpace(string(raw))
			if reason == "" {
				reason = "flag:safe_mode.flag"
			}
			return SafeModeStatus{Active: true, Reason: reason}
		}
	}
	return SafeModeStatus{}
}

// EnableSafeModeFlag persists safe_mode.flag so the next cold start enters safe mode.
func EnableSafeModeFlag(dataDir, reason string) error {
	if err := os.MkdirAll(dataDir, 0o755); err != nil {
		return err
	}
	payload, _ := json.Marshal(map[string]any{
		"reason":    strings.TrimSpace(reason),
		"createdAt": time.Now().UTC().Format(time.RFC3339),
	})
	return writeSyncFile(filepath.Join(dataDir, SafeModeFlagFile), payload, 0o644)
}

// ClearSafeModeFlag removes safe_mode.flag after the user leaves safe mode.
func ClearSafeModeFlag(dataDir string) error {
	err := os.Remove(filepath.Join(dataDir, SafeModeFlagFile))
	if os.IsNotExist(err) {
		return nil
	}
	return err
}

// Kernel is the unified Extension Kernel v3 facade coordinating CAS storage,
// parameter-level grants, signed revocations, non-inheriting aliases, Fiber lifecycle,
// and .ygpack v2 registry state.
type Kernel struct {
	RootDir     string
	SafeMode    SafeModeStatus
	CAS         *CasStore
	Granter     *CapabilityGranter
	Revocations *RevocationStore
	Aliases     *AliasRegistry
	Fibers      *FiberRuntime
	Packs       *PackRegistry
}

func Open(dataDir string, args []string, trustedRevocationKeys map[string]ed25519.PublicKey) (*Kernel, error) {
	root := filepath.Join(dataDir, "extkernel")
	sm := DetectSafeMode(args, dataDir)
	cas, err := OpenCasStore(root)
	if err != nil {
		return nil, err
	}
	rev := NewRevocationStore(trustedRevocationKeys)
	packs, err := OpenPackRegistry(root, cas, rev)
	if err != nil {
		return nil, err
	}
	return &Kernel{
		RootDir:     root,
		SafeMode:    sm,
		CAS:         cas,
		Granter:     NewCapabilityGranter(),
		Revocations: rev,
		Aliases:     NewAliasRegistry(),
		Fibers:      NewFiberRuntime(sm.Active),
		Packs:       packs,
	}, nil
}
