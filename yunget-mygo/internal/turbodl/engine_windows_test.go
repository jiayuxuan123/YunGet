//go:build windows

package turbodl

import (
	"strings"
	"testing"
)

func TestWindowsNativeTurboDLZeroCGOZeroJVM(t *testing.T) {
	eng, err := Open(EngineOptions{
		CheckpointDir:       t.TempDir(),
		MaxActiveTasks:      2,
		MaxTotalConnections: 64,
		BufferBudgetBytes:   16 << 20,
	})
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	defer eng.Close()
	if !eng.NativeLoaded() {
		t.Fatalf("expected native turbodl_engine.dll to load, got fallback: %s", eng.BackendName())
	}
	caps := eng.Capabilities()
	if !strings.Contains(caps, "http") && len(caps) < 2 {
		t.Fatalf("unexpected capabilities: %q", caps)
	}
	t.Logf("Loaded %s | caps=%s", eng.BackendName(), caps)
}
