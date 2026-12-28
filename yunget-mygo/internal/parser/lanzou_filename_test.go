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

func TestLanzouFolderParamsAndNestedSubFolders(t *testing.T) {
	html := `
	<div class="pc-folderlink">
	  <a href="/b0via001" target="_blank">
	    <div class="foldername">Via美化版 &amp; 图标包</div>
	  </a>
	</div>
	<script>
	// data: { 'lx': 2, 'fid': 1, 't': 'DECOY', 'k': 'DECOY' }
	var ibs = '1766889900';
	var ihk = 'real_k_token_9988';
	var uid_val = '4133097';
	$.ajax({
		type: 'post',
		url: '/filemoreajax.php?file=9527123',
		data: { 'lx': 2, 'fid': 9527123, 'uid': uid_val, 'pg': pgs, 'rep': '0', 't': ibs, 'k': ihk, 'up': 1, 'ls': 1, 'pwd': pwd }
	});
	</script>`
	subs := parseLanzouSubFolders(html)
	if len(subs) != 1 || subs[0].fid != "b0via001" || subs[0].name != "Via美化版 & 图标包" {
		t.Fatalf("unexpected subfolders: %+v", subs)
	}
	p := extractLanzouFolderParams(html, "b0fallback")
	if p.fid != "9527123" || p.uid != "4133097" || p.t != "1766889900" || p.k != "real_k_token_9988" || p.ajaxPath != "/filemoreajax.php?file=9527123" {
		t.Fatalf("unexpected folder params: %+v", p)
	}
}
