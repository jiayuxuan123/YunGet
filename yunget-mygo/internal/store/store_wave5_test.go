package store

import (
	"os"
	"path/filepath"
	"testing"
)

func TestWave5SettingsDefaultsAndCompatibility(t *testing.T) {
	dir := t.TempDir()
	// 写入旧版精简 state.json（无 Wave 5 新字段）
	oldJSON := `{
  "settings": {
    "downloadDir": "` + filepath.ToSlash(dir) + `",
    "globalThreads": 16,
    "maxConcurrentTasks": 2,
    "settingsSchemaVer": 3
  }
}`
	if err := os.WriteFile(filepath.Join(dir, "state.json"), []byte(oldJSON), 0o600); err != nil {
		t.Fatal(err)
	}

	s, err := Open(dir)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}
	cfg := s.Settings()
	if cfg.QuickThrottleMB != 2.0 {
		t.Fatalf("QuickThrottleMB = %v, want 2.0", cfg.QuickThrottleMB)
	}
	if cfg.ScheduleStartHour != 0 || cfg.ScheduleEndHour != 7 {
		t.Fatalf("Schedule hours = (%d, %d), want (0, 7)", cfg.ScheduleStartHour, cfg.ScheduleEndHour)
	}
	if cfg.AutoCategorizeDownloads || cfg.AutoExtractZip || cfg.AutoCaptureDirectLinks || cfg.QuickThrottleActive || cfg.ScheduleEnabled {
		t.Fatalf("expected Wave 5 bool toggles default false, got %+v", cfg)
	}

	// 验证新增枚举值与边界约束
	if err := s.UpdateSettings(func(st *Settings) {
		st.ConflictPolicy = ConflictOverwrite
		st.PostDownloadAction = PostActionSleep
		st.ScheduleStartHour = 25 // 越界应归零
		st.ScheduleEndHour = -1   // 越界应重置为 7
		st.QuickThrottleMB = 0    // <=0 应重置为 2.0
		st.AutoCategorizeDownloads = true
		st.AutoExtractZip = true
		st.AutoCaptureDirectLinks = true
		st.ScheduleEnabled = true
	}); err != nil {
		t.Fatalf("UpdateSettings failed: %v", err)
	}

	s2, err := Open(dir)
	if err != nil {
		t.Fatalf("re-Open failed: %v", err)
	}
	got := s2.Settings()
	if got.ConflictPolicy != ConflictOverwrite {
		t.Fatalf("ConflictPolicy = %q, want %q", got.ConflictPolicy, ConflictOverwrite)
	}
	if got.PostDownloadAction != PostActionSleep {
		t.Fatalf("PostDownloadAction = %q, want %q", got.PostDownloadAction, PostActionSleep)
	}
	if PostActionHibernate != "hibernate" || PostActionQuit != "quit" {
		t.Fatal("unexpected PostDownloadAction constants")
	}
	if got.ScheduleStartHour != 0 || got.ScheduleEndHour != 7 || got.QuickThrottleMB != 2.0 {
		t.Fatalf("unexpected clamped values: %+v", got)
	}
	if !got.AutoCategorizeDownloads || !got.AutoExtractZip || !got.AutoCaptureDirectLinks || !got.ScheduleEnabled {
		t.Fatalf("expected persisted Wave 5 booleans true, got %+v", got)
	}
}
