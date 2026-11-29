package desktopapi

import (
	"testing"
)

func TestServiceBootstrapAndSettingsRoundTrip(t *testing.T) {
	svc, err := NewService(t.TempDir())
	if err != nil {
		t.Fatalf("NewService: %v", err)
	}
	defer svc.Close()

	boot := svc.GetBootstrap()
	if boot.Version != AppVersion {
		t.Fatalf("Version = %q, want %q", boot.Version, AppVersion)
	}
	if len(boot.Drives) < 10 {
		t.Fatalf("expected >=10 drives, got %d", len(boot.Drives))
	}
	if len(boot.WebDrives) != 6 {
		t.Fatalf("expected 6 web drives, got %d", len(boot.WebDrives))
	}
	if boot.CommunityURL != "https://community.yunget.yunl.us.ci" {
		t.Fatalf("unexpected CommunityURL: %q", boot.CommunityURL)
	}

	next := boot.Settings
	next.GlobalThreads = 32
	next.MaxConcurrentTasks = 3
	updated, err := svc.UpdateSettings(next)
	if err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	if updated.GlobalThreads != 32 || updated.MaxConcurrentTasks != 3 {
		t.Fatalf("settings did not persist: %+v", updated)
	}

	bm := svc.AddBookmark("https://pan.quark.cn/s/demo123", "测试资源", "quark", "abcd", "软件", "测试", true)
	if bm.ID == "" {
		t.Fatalf("expected bookmark id")
	}
	if len(svc.GetBootstrap().Bookmarks) != 1 {
		t.Fatalf("expected 1 bookmark")
	}
	svc.DeleteBookmark(bm.ID)
	if len(svc.GetBootstrap().Bookmarks) != 0 {
		t.Fatalf("expected 0 bookmarks after delete")
	}
}
