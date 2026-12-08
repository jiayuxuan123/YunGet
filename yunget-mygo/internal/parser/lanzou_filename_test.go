package parser

import "testing"

func TestLanzouFilenameExtractionSkipsGenericPlaceholders(t *testing.T) {
	html := `<html><head><title>文件 - 蓝奏云</title></head><body><div class="b">YunGet_2.8.6.1_arm64.apk</div></body></html>`
	if got := extractLanzouHTMLFileName(html); got != "YunGet_2.8.6.1_arm64.apk" {
		t.Fatalf("extractLanzouHTMLFileName got %q, want YunGet_2.8.6.1_arm64.apk", got)
	}

	genericHTML := `<html><head><title>文件 - 蓝奏云</title></head><body></body></html>`
	if got := extractLanzouHTMLFileName(genericHTML); got != "" {
		t.Fatalf("expected empty for generic title, got %q", got)
	}

	if got := pickBestLanzouName("iAbc123", "文件.zip", "文件", "0", "RealTool_v2.zip"); got != "RealTool_v2.zip" {
		t.Fatalf("pickBestLanzouName got %q, want RealTool_v2.zip", got)
	}

	cd := `attachment; filename*=UTF-8''%E4%B8%AD%E6%96%87%E5%8C%85.7z`
	if got := extractLanzouNameFromHeaderOrURL(cd, ""); got != "中文包.7z" {
		t.Fatalf("extractLanzouNameFromHeaderOrURL(CD) got %q, want 中文包.7z", got)
	}

	if got := extractLanzouNameFromHeaderOrURL("", "https://cdn.example.com/down?fn=Patch_1.0.exe&t=1"); got != "Patch_1.0.exe" {
		t.Fatalf("extractLanzouNameFromHeaderOrURL(URL fn) got %q, want Patch_1.0.exe", got)
	}

	if got := extractLanzouNameFromHeaderOrURL(`attachment; filename="文件.apk"`, ""); got != "" {
		t.Fatalf("expected generic CD filename to be ignored, got %q", got)
	}
}
