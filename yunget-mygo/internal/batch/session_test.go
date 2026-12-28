package batch

import "testing"

func TestMixedBatchExtractionDedupCollisionAndUnblock(t *testing.T) {
	if !IsSingleFastPath("https://pan.quark.cn/s/abc123 提取码：9988") {
		t.Fatalf("single link must stay on fast path")
	}
	if IsSingleFastPath("https://a.example.com/1.zip\nhttps://b.example.com/2.zip") {
		t.Fatalf("multi link must enter batch path")
	}

	raw := `
		群聊分享：https://pan.quark.cn/s/share001
		提取码：xy78
		重复粘贴：https://pan.quark.cn/s/share001
		镜1：https://m1.example.com/lesson.mp4
		镜2：https://m2.example.com/lesson.mp4
		插件盘：https://custom.drive.example/f/42
		非法内网：http://127.0.0.1/a.bin
	`
	plan := BuildPlan(
		raw,
		[]PluginPatternRule{{PluginID: "provider.custom", DisplayName: "自定义盘", MatchPatterns: []string{"https://custom.drive.example/*"}}},
		1<<30, // 1 GB
		map[string]int64{
			"https://m1.example.com/lesson.mp4": 600 << 20,
			"https://m2.example.com/lesson.mp4": 600 << 20,
		},
		"测试批次",
	)
	if len(plan.Items) != 6 {
		t.Fatalf("expected 6 items, got %d", len(plan.Items))
	}
	if plan.Items[0].ExtractCode != "xy78" {
		t.Fatalf("expected cross-line code xy78, got %q", plan.Items[0].ExtractCode)
	}
	if plan.Items[1].Status != StatusDuplicateSkipped {
		t.Fatalf("expected duplicate skipped, got %s", plan.Items[1].Status)
	}
	if plan.Items[2].ResolvedSaveName != "lesson.mp4" || plan.Items[3].ResolvedSaveName != "lesson (2).mp4" {
		t.Fatalf("expected disambiguated filenames, got %q and %q", plan.Items[2].ResolvedSaveName, plan.Items[3].ResolvedSaveName)
	}
	if plan.Items[4].SourceKind != SourcePluginCustom {
		t.Fatalf("expected plugin custom source, got %s", plan.Items[4].SourceKind)
	}
	if plan.Items[5].Status != StatusInvalid {
		t.Fatalf("expected loopback invalid, got %s", plan.Items[5].Status)
	}
	if plan.Space.Sufficient {
		t.Fatalf("expected insufficient space warning")
	}

	picked := PickNextUnblocked(plan.Items, map[string]bool{"quark": true})
	if picked == nil || picked.ProviderID == "quark" {
		t.Fatalf("expected non-blocked provider to be picked, got %+v", picked)
	}

	lock := NewTargetPathLock()
	if !lock.TryAcquire("C:/dl/a.zip") || lock.TryAcquire("c:/dl/a.zip") {
		t.Fatalf("target path lock collision guard failed")
	}
	lock.Release("C:/dl/a.zip")
	if !lock.TryAcquire("C:/dl/a.zip") {
		t.Fatalf("target path lock did not release")
	}
}
