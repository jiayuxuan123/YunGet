package updater

import (
	"bytes"
	"crypto/sha256"
	"os"
	"path/filepath"
	"testing"
)

func TestDeltaPatchRoundTripAndCorruptionRejection(t *testing.T) {
	// 构造 256 KiB 模拟旧版可执行文件：大部分段保持不变，仅局部改动 4 KiB
	oldData := make([]byte, 256*1024)
	for i := range oldData {
		oldData[i] = byte((i*31 + (i >> 8)*17) & 0xFF)
	}
	newData := append([]byte(nil), oldData...)
	copy(newData[64*1024:], bytes.Repeat([]byte("YUNGET_V286_PATCHED_SECTION_"), 120))
	newData = append(newData, []byte("NEW_FOOTER_METADATA_2.8.6")...)

	patchBytes, err := CreateDeltaPatch(oldData, newData)
	if err != nil {
		t.Fatalf("CreateDeltaPatch failed: %v", err)
	}
	if len(patchBytes) >= len(newData)/4 {
		t.Fatalf("expected delta patch to be dramatically smaller than full binary: patch=%d full=%d", len(patchBytes), len(newData))
	}

	dir := t.TempDir()
	oldPath := filepath.Join(dir, "YunGet-old.exe")
	patchPath := filepath.Join(dir, "YunGet.ygdp")
	outPath := filepath.Join(dir, "YunGet-new.exe")
	if err := os.WriteFile(oldPath, oldData, 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(patchPath, patchBytes, 0o644); err != nil {
		t.Fatal(err)
	}

	if err := ApplyDeltaPatch(oldPath, patchPath, outPath); err != nil {
		t.Fatalf("ApplyDeltaPatch failed: %v", err)
	}
	got, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	if sha256.Sum256(got) != sha256.Sum256(newData) {
		t.Fatalf("merged output SHA-256 mismatch")
	}

	// 旧包被篡改时必须拒绝合并（触发客户端自动回退全量包）
	tamperedOld := append([]byte(nil), oldData...)
	tamperedOld[100] ^= 0xFF
	tamperedPath := filepath.Join(dir, "YunGet-tampered.exe")
	_ = os.WriteFile(tamperedPath, tamperedOld, 0o644)
	if err := ApplyDeltaPatch(tamperedPath, patchPath, filepath.Join(dir, "out-fail.exe")); err == nil {
		t.Fatalf("expected error when old base binary SHA-256 mismatches")
	}
}

func TestSelectWindowsDeltaAssetMatchesExactVersionPair(t *testing.T) {
	rel := ReleaseInfo{
		Tag:     "v2.8.6",
		Version: "2.8.6",
		Assets: []ReleaseAsset{
			{Name: "YunGet-2.8.6-x64-Setup.exe", Size: 15_000_000},
			{Name: "YunGet-2.8.5-to-2.8.6-windows-x64.exe.ygdp", Size: 2_100_000},
		},
	}
	got := SelectWindowsDeltaAsset(rel, "2.8.5", 15_000_000)
	if got == nil || got.Name != "YunGet-2.8.5-to-2.8.6-windows-x64.exe.ygdp" {
		t.Fatalf("unexpected delta asset: %+v", got)
	}
	if none := SelectWindowsDeltaAsset(rel, "2.8.3", 15_000_000); none != nil {
		t.Fatalf("expected nil for non-matching base version, got %+v", none)
	}
	// 补丁体积 >= 全量包的 80% 时必须自动放弃增量、回退全量包
	relOversized := ReleaseInfo{
		Tag:     "v2.8.6",
		Version: "2.8.6",
		Assets: []ReleaseAsset{
			{Name: "YunGet-2.8.6-x64-Setup.exe", Size: 15_000_000},
			{Name: "YunGet-2.8.5-to-2.8.6-windows-x64.exe.ygdp", Size: 12_500_000},
		},
	}
	if oversized := SelectWindowsDeltaAsset(relOversized, "2.8.5", 15_000_000); oversized != nil {
		t.Fatalf("expected oversized delta patch (>=80%%) to be rejected, got %+v", oversized)
	}
}
