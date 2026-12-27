package store

import (
	"testing"
)

func TestRestoreAndroidSnapshotUpdatesBookmarkTitleAndCustomCategory(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	// 先插入一条旧名称/旧分类的同链接书签
	st.AddBookmark("https://pan.quark.cn/s/abc123", "old-link-name", "quark", "1234", "未分类", "", false)

	// 模拟 Android 端编辑中文名称与自定义分类后通过 WebDAV 同步回来
	snap := []byte(`{
		"app": "yunget_auth_backup",
		"version": 1,
		"accounts": [],
		"bookmarks": [
			{
				"link": "https://pan.quark.cn/s/abc123",
				"title": "我的影视合集中文名",
				"platform": "quark",
				"pwd": "5678",
				"category": "自建影视分类",
				"homePinned": true,
				"homeLabel": "影视"
			}
		]
	}`)
	if err := st.restoreAndroidSnapshot(snap); err != nil {
		t.Fatalf("restoreAndroidSnapshot: %v", err)
	}
	bms := st.Bookmarks()
	if len(bms) != 1 {
		t.Fatalf("expected 1 deduplicated bookmark, got %d", len(bms))
	}
	if bms[0].Title != "我的影视合集中文名" {
		t.Fatalf("expected updated Chinese title, got %q", bms[0].Title)
	}
	if bms[0].Category != "自建影视分类" {
		t.Fatalf("expected custom category synced, got %q", bms[0].Category)
	}
	if bms[0].Password != "5678" || !bms[0].HomePinned || bms[0].HomeLabel != "影视" {
		t.Fatalf("expected updated metadata, got %+v", bms[0])
	}

	cats := CollectBookmarkCategories(bms)
	foundCustom := false
	for _, c := range cats {
		if c == "自建影视分类" {
			foundCustom = true
			break
		}
	}
	if !foundCustom {
		t.Fatalf("CollectBookmarkCategories missing custom category: %v", cats)
	}
}

func TestExportConfigStripsWebDAVBackupPassEnc(t *testing.T) {
	st, err := Open(t.TempDir())
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	if err := st.UpdateSettings(func(s *Settings) {
		s.WebDAVPasswordEnc = "ENC_WEBDAV_PASS"
		s.WebDAVBackupPassEnc = "ENC_BACKUP_PASSPHRASE"
	}); err != nil {
		t.Fatalf("UpdateSettings: %v", err)
	}
	exported, err := st.ExportConfigJSON()
	if err != nil {
		t.Fatalf("ExportConfigJSON: %v", err)
	}
	if containsAny(exported, "ENC_WEBDAV_PASS", "ENC_BACKUP_PASSPHRASE") {
		t.Fatalf("exported config leaked WebDAV secret: %s", exported)
	}
}

func containsAny(s string, subs ...string) bool {
	for _, sub := range subs {
		if len(sub) > 0 && len(s) >= len(sub) {
			for i := 0; i+len(sub) <= len(s); i++ {
				if s[i:i+len(sub)] == sub {
					return true
				}
			}
		}
	}
	return false
}
