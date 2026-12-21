package uiapp

import (
	"strings"
	"testing"

	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func TestManualUpdateClickEscalatesInFlightStartupCheck(t *testing.T) {
	st, err := store.Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	a := &App{
		store:          st,
		checkingUpdate: true,
	}

	a.checkUpdateInternalLocked(true)

	if !a.manualCheckPending {
		t.Fatalf("expected manualCheckPending=true when clicking check-update during an in-flight startup check")
	}
	if !strings.Contains(a.updateStatus, "正在检查最新版本") {
		t.Fatalf("expected visible checking status, got %q", a.updateStatus)
	}
	if !strings.Contains(a.toastText, "正在检查更新") {
		t.Fatalf("expected immediate toast feedback, got %q", a.toastText)
	}
}
