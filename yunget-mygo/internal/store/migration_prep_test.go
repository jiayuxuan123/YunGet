package store

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestUpgradeSelfCheckAcrossLegacyVersions(t *testing.T) {
	versions := []string{"2.7.55", "2.8.0", "2.8.10", "2.8.13"}
	for _, ver := range versions {
		t.Run("from_"+ver, func(t *testing.T) {
			dir := t.TempDir()
			dlDir := filepath.Join(dir, "Downloads")
			if err := os.MkdirAll(dlDir, 0o755); err != nil {
				t.Fatal(err)
			}
			existingFile := filepath.Join(dlDir, "done.iso")
			if err := os.WriteFile(existingFile, []byte("payload"), 0o644); err != nil {
				t.Fatal(err)
			}
			missingFile := filepath.Join(dlDir, "moved.zip")

			legacyState := map[string]any{
				"settings": map[string]any{
					"downloadDir":        dlDir,
					"globalThreads":      16,
					"maxConcurrentTasks": 2,
					"settingsSchemaVer":  3,
				},
				"tasks": []map[string]any{
					{
						"id":       "t-active",
						"fileName": "active.bin",
						"url":      "https://example.com/active.bin",
						"platform": "direct",
						"savePath": filepath.Join(dlDir, "active.bin"),
						"state":    taskStateTransferring,
					},
					{
						"id":       "t-paused",
						"fileName": "paused.bin",
						"url":      "https://pan.quark.cn/s/abc",
						"platform": "quark",
						"savePath": filepath.Join(dlDir, "paused.bin"),
						"state":    taskStatePaused,
					},
					{
						"id":       "t-done-ok",
						"fileName": "done.iso",
						"url":      "https://example.com/done.iso",
						"platform": "direct",
						"savePath": existingFile,
						"state":    taskStateCompleted,
					},
					{
						"id":       "t-done-missing",
						"fileName": "moved.zip",
						"url":      "https://pan.baidu.com/s/xyz",
						"platform": "baidu",
						"savePath": missingFile,
						"state":    taskStateCompleted,
					},
				},
			}
			raw, err := json.Marshal(legacyState)
			if err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(filepath.Join(dir, "state.json"), raw, 0o600); err != nil {
				t.Fatal(err)
			}

			s, err := Open(dir)
			if err != nil {
				t.Fatalf("Open(%s) failed: %v", ver, err)
			}
			cfg := s.Settings()
			if cfg.UpdateCheckFrequency != "daily" || cfg.UpdateRemindWindow != "anytime" {
				t.Fatalf("expected default update freq/window (daily/anytime), got (%q/%q)", cfg.UpdateCheckFrequency, cfg.UpdateRemindWindow)
			}

			rep := s.RunUpgradeSelfCheck(ver)
			if rep.TotalTasks != 4 || rep.ActiveTasks != 1 || rep.PausedTasks != 1 || rep.CompletedTasks != 2 || rep.MissingFileTasks != 1 {
				t.Fatalf("unexpected counts for %s: %+v", ver, rep)
			}
			if !rep.DownloadDirHealthy {
				t.Fatalf("expected healthy download dir: %s", rep.DownloadDirSummary)
			}
			if rep.AvailableBytes == 0 {
				t.Fatalf("expected non-zero available disk bytes on Windows")
			}
			if len(rep.TaskRecords) != 4 {
				t.Fatalf("expected 4 task audit items, got %d", len(rep.TaskRecords))
			}
			var foundMissing bool
			for _, item := range rep.TaskRecords {
				if !strings.HasPrefix(item.StableID, "legacy-win-") {
					t.Fatalf("expected stable ID with legacy-win- prefix, got %q", item.StableID)
				}
				if item.TaskID == "t-done-missing" && item.NeedsReassociate && !item.FileExists && item.SourcePlatform == "baidu" {
					foundMissing = true
				}
			}
			if !foundMissing {
				t.Fatalf("missing task not flagged for reassociation: %+v", rep.TaskRecords)
			}
		})
	}
}

func TestExportSnapshotZeroCredentialsIdempotentLowSpaceAndInterrupted(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccount("quark", "主号", "SECRET_QUARK_COOKIE_999"); err != nil {
		t.Fatal(err)
	}
	if err := s.UpdateSettings(func(st *Settings) {
		st.DownloadDir = filepath.Join(dir, "dl")
		st.SFTPPassword = "SECRET_SFTP_PASSWORD_888"
		st.SFTPPrivateKey = "SECRET_PRIVATE_KEY_777"
		st.WebDAVPasswordEnc = "SECRET_WEBDAV_ENC_666"
		st.RelayToken = "SECRET_RELAY_TOKEN_555"
		st.PCPushToken = "SECRET_PCPUSH_TOKEN_444"
		st.GlobalThreads = 24
		st.UpdateCheckFrequency = "weekly"
		st.UpdateRemindWindow = "evening"
	}); err != nil {
		t.Fatal(err)
	}
	if err := s.SaveTasks([]DownloadRecord{
		{
			ID:         "task-1",
			FileName:   "secret-doc.pdf",
			URL:        "https://cdn.example.com/files/doc.pdf?token=SIG_TOKEN_111&expires=9999#frag",
			Platform:   "direct",
			SavePath:   filepath.Join(dir, "dl", "secret-doc.pdf"),
			Headers:    map[string]string{"Cookie": "SECRET_HDR_COOKIE_222", "Authorization": "Bearer SECRET_BEARER_333"},
			TotalBytes: 1024,
			Downloaded: 512,
			State:      taskStatePaused,
			AccountID:  "quark",
		},
	}); err != nil {
		t.Fatal(err)
	}

	outDir := filepath.Join(dir, "snapshots")

	// 低空间中止保护（YG-2.8.15-016）：使用极大阈值触发
	lowRes := s.ExportLocalSnapshot("2.8.15", "mig-low", outDir, ^uint64(0))
	if lowRes.OK || !lowRes.LowSpace {
		t.Fatalf("expected low-space abort, got %+v", lowRes)
	}
	if s.Settings().PendingMigrationID != "" {
		t.Fatalf("low-space abort must not leave pending migration marker")
	}

	// 正常导出
	exp := s.ExportLocalSnapshot("2.8.15", "mig-batch-001", outDir, DefaultMinFreeBytes)
	if !exp.OK || exp.Skipped || exp.Path == "" || exp.SHA256 == "" {
		t.Fatalf("ExportLocalSnapshot failed: %+v", exp)
	}
	rawBytes, err := os.ReadFile(exp.Path)
	if err != nil {
		t.Fatal(err)
	}
	raw := string(rawBytes)

	// 严格零凭证泄漏验证（YG-2.8.15-020）
	forbidden := []string{
		"SECRET_QUARK_COOKIE_999",
		"SECRET_SFTP_PASSWORD_888",
		"SECRET_PRIVATE_KEY_777",
		"SECRET_WEBDAV_ENC_666",
		"SECRET_RELAY_TOKEN_555",
		"SECRET_PCPUSH_TOKEN_444",
		"SECRET_HDR_COOKIE_222",
		"SECRET_BEARER_333",
		"SIG_TOKEN_111",
		"secretEnc",
		"webdavPasswordEnc",
		"sftpPassword",
		"sftpPrivateKey",
		"relayToken",
		"pcPushToken",
		"\"headers\"",
		"\"Cookie\"",
		"\"Authorization\"",
	}
	for _, needle := range forbidden {
		if strings.Contains(raw, needle) {
			t.Fatalf("credential/sensitive marker %q leaked into snapshot:\n%s", needle, raw)
		}
	}
	if !strings.Contains(raw, "https://cdn.example.com/files/doc.pdf") {
		t.Fatalf("expected sanitized URL without query string in snapshot: %s", raw)
	}
	if _, err := os.Stat(exp.Path + ".tmp"); !os.IsNotExist(err) {
		t.Fatalf("expected temp file cleaned up after atomic rename")
	}

	// 重复导出幂等跳过（YG-2.8.15-019）
	exp2 := s.ExportLocalSnapshot("2.8.15", "mig-batch-001", outDir, DefaultMinFreeBytes)
	if !exp2.OK || !exp2.Skipped || exp2.Path != exp.Path {
		t.Fatalf("expected idempotent skip on repeated export, got %+v", exp2)
	}

	// 自检应展示上次批次摘要，且无未完成标记
	rep := s.RunUpgradeSelfCheck("2.8.15")
	if rep.InterruptedMigrationID != "" {
		t.Fatalf("expected empty interruptedMigrationId, got %q", rep.InterruptedMigrationID)
	}
	if !strings.Contains(rep.LastBatchSummary, "mig-batch-001") {
		t.Fatalf("expected batch summary to include migration ID, got %q", rep.LastBatchSummary)
	}

	// 模拟未完成迁移中断标记识别（YG-2.8.15-017）
	if err := s.UpdateSettings(func(st *Settings) {
		st.PendingMigrationID = "mig-crashed-999"
	}); err != nil {
		t.Fatal(err)
	}
	repInterrupted := s.RunUpgradeSelfCheck("2.8.15")
	if repInterrupted.InterruptedMigrationID != "mig-crashed-999" {
		t.Fatalf("expected interrupted migration ID mig-crashed-999, got %q", repInterrupted.InterruptedMigrationID)
	}
}

func TestRestoreSnapshotRollbackResetAndReassociate(t *testing.T) {
	dir := t.TempDir()
	s, err := Open(dir)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveAccount("baidu", "百度测试", "baidu-secret-abc"); err != nil {
		t.Fatal(err)
	}
	s.RecordHistory("https://pan.baidu.com/s/demo", "1234", "demo", "百度网盘")
	if err := s.UpdateSettings(func(st *Settings) {
		st.GlobalThreads = 32
		st.MaxConcurrentTasks = 4
		st.UpdateCheckFrequency = "weekly"
		st.UpdateRemindWindow = "daytime"
	}); err != nil {
		t.Fatal(err)
	}

	exp := s.ExportLocalSnapshot("2.8.15", "mig-restore-1", filepath.Join(dir, "snaps"), DefaultMinFreeBytes)
	if !exp.OK {
		t.Fatalf("export failed: %+v", exp)
	}
	snapBytes, err := os.ReadFile(exp.Path)
	if err != nil {
		t.Fatal(err)
	}

	// 修改当前设置后验证损坏快照被拒绝且不改动当前设置
	if err := s.UpdateSettings(func(st *Settings) {
		st.GlobalThreads = 8
	}); err != nil {
		t.Fatal(err)
	}
	corrupted := strings.Replace(string(snapBytes), `"globalThreads": 32`, `"globalThreads": 64`, 1)
	badRes := s.RestoreSettingsFromSnapshot(corrupted)
	if badRes.OK || !badRes.RolledBack {
		t.Fatalf("expected corrupted snapshot rejection + rollback flag, got %+v", badRes)
	}
	if got := s.Settings().GlobalThreads; got != 8 {
		t.Fatalf("expected GlobalThreads untouched at 8 after rejected snapshot, got %d", got)
	}

	// 未知未来 schemaVersion 应被拒绝
	var parsed map[string]any
	if err := json.Unmarshal(snapBytes, &parsed); err != nil {
		t.Fatal(err)
	}
	parsed["schemaVersion"] = MigrationSchemaVersion + 99
	futureRaw, _ := json.Marshal(parsed)
	if res := s.RestoreSettingsFromSnapshot(string(futureRaw)); res.OK {
		t.Fatalf("expected future schemaVersion to be rejected")
	}

	// 正常快照恢复
	okRes := s.RestoreSettingsFromSnapshot(string(snapBytes))
	if !okRes.OK || okRes.SchemaVersion != MigrationSchemaVersion {
		t.Fatalf("expected valid snapshot restore, got %+v", okRes)
	}
	if cfg := s.Settings(); cfg.GlobalThreads != 32 || cfg.UpdateCheckFrequency != "weekly" || cfg.UpdateRemindWindow != "daytime" {
		t.Fatalf("unexpected restored settings: %+v", cfg)
	}

	// 重置安全设置：恢复默认值但绝不动账号与历史记录
	if err := s.ResetSafeSettingsToDefault(); err != nil {
		t.Fatal(err)
	}
	if cfg := s.Settings(); cfg.GlobalThreads != 16 || cfg.UpdateCheckFrequency != "daily" || cfg.UpdateRemindWindow != "anytime" {
		t.Fatalf("expected default safe settings after reset, got %+v", cfg)
	}
	if _, sec, ok := s.AccountSecret("baidu"); !ok || sec != "baidu-secret-abc" {
		t.Fatalf("ResetSafeSettingsToDefault touched account data: ok=%v sec=%q", ok, sec)
	}
	if len(s.History()) != 1 {
		t.Fatalf("ResetSafeSettingsToDefault touched history: %+v", s.History())
	}

	// 单任务重新关联（YG-2.8.15-007）
	if err := s.SaveTasks([]DownloadRecord{{ID: "t-reassoc", FileName: "a.bin", State: taskStateCompleted, SavePath: filepath.Join(dir, "old.bin")}}); err != nil {
		t.Fatal(err)
	}
	newPath := filepath.Join(dir, "relocated", "a.bin")
	if err := s.ReassociateTaskFile("t-reassoc", newPath); err != nil {
		t.Fatalf("ReassociateTaskFile failed: %v", err)
	}
	if got := s.Tasks()[0].SavePath; got != newPath {
		t.Fatalf("SavePath = %q, want %q", got, newPath)
	}
	if err := s.ReassociateTaskFile("non-existent", newPath); err == nil {
		t.Fatalf("expected error for unknown taskID")
	}
}

func TestUpdateCheckFrequencyWindowAndSkippedVersion(t *testing.T) {
	base := time.Date(2026, 12, 20, 14, 0, 0, 0, time.Local) // 14:00 daytime
	evening := time.Date(2026, 12, 20, 20, 0, 0, 0, time.Local)
	night := time.Date(2026, 12, 20, 2, 0, 0, 0, time.Local)

	cfg := Settings{
		AutoCheckUpdate:      true,
		UpdateCheckFrequency: "daily",
		UpdateRemindWindow:   "anytime",
		LastUpdateCheckUnix:  base.Add(-25 * time.Hour).Unix(),
	}
	if !ShouldAutoCheckUpdate(cfg, base) {
		t.Fatal("expected daily due after 25h")
	}
	cfg.LastUpdateCheckUnix = base.Add(-2 * time.Hour).Unix()
	if ShouldAutoCheckUpdate(cfg, base) {
		t.Fatal("expected daily NOT due after 2h")
	}
	cfg.UpdateCheckFrequency = "startup"
	if !ShouldAutoCheckUpdate(cfg, base) {
		t.Fatal("expected startup due regardless of elapsed")
	}
	cfg.UpdateCheckFrequency = "manual"
	if ShouldAutoCheckUpdate(cfg, base) {
		t.Fatal("expected manual never auto-check")
	}
	cfg.UpdateCheckFrequency = "weekly"
	cfg.LastUpdateCheckUnix = base.Add(-6 * 24 * time.Hour).Unix()
	if ShouldAutoCheckUpdate(cfg, base) {
		t.Fatal("expected weekly NOT due after 6d")
	}
	cfg.LastUpdateCheckUnix = base.Add(-8 * 24 * time.Hour).Unix()
	if !ShouldAutoCheckUpdate(cfg, base) {
		t.Fatal("expected weekly due after 8d")
	}

	cfg.UpdateCheckFrequency = "startup"
	cfg.UpdateRemindWindow = "daytime"
	if !ShouldAutoCheckUpdate(cfg, base) || ShouldAutoCheckUpdate(cfg, evening) || ShouldAutoCheckUpdate(cfg, night) {
		t.Fatal("daytime window mismatch")
	}
	cfg.UpdateRemindWindow = "evening"
	if ShouldAutoCheckUpdate(cfg, base) || !ShouldAutoCheckUpdate(cfg, evening) || ShouldAutoCheckUpdate(cfg, night) {
		t.Fatal("evening window mismatch")
	}

	cfg.AutoCheckUpdate = false
	cfg.UpdateRemindWindow = "anytime"
	if ShouldAutoCheckUpdate(cfg, base) {
		t.Fatal("expected disabled AutoCheckUpdate to return false")
	}

	if !IsVersionSkipped("v2.8.15", "2.8.15") {
		t.Fatal("expected v2.8.15 == 2.8.15")
	}
	if !IsVersionSkipped("  V2.8.15-beta.1 ", "v2.8.15-BETA.1") {
		t.Fatal("expected case-insensitive prefix-trimmed match")
	}
	if IsVersionSkipped("v2.8.16", "2.8.15") {
		t.Fatal("expected different versions not skipped")
	}
	if IsVersionSkipped("", "") || IsVersionSkipped("v2.8.15", "") {
		t.Fatal("expected empty skipped never matches")
	}
}
