package plugin

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/hex"
	"encoding/pem"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func TestMirrorCandidatesAndMarketRollback(t *testing.T) {
	cands := MirrorCandidates("https://raw.githubusercontent.com/jiayuxuan123/YunGet/main/plugins/plugins.json", "https://gh.dpik.top", "")
	if len(cands) != 2 || cands[0].Route != RouteGlobalGitHubMirror || cands[1].Route != RouteDirect {
		t.Fatalf("unexpected mirror candidates: %+v", cands)
	}

	idxJSON := `{"schemaVersion":1,"source":{"id":"official","name":"官方源","trustLevel":"official"},"plugins":[{"id":"demo.echo","name":"Demo","versions":[{"version":"1.0.0","scriptUrl":"https://example.com/a.js","sha256":"abc"},{"version":"1.2.0","scriptUrl":"https://example.com/b.js","sha256":"def"}]}]}`
	idx, err := ParseMarketIndex(idxJSON)
	if err != nil || len(idx.Plugins) != 1 || idx.Plugins[0].Latest().Version != "1.2.0" {
		t.Fatalf("unexpected market index: %+v err=%v", idx, err)
	}

	mgr := NewManager()
	repo, err := OpenRepository(t.TempDir(), mgr)
	if err != nil {
		t.Fatalf("OpenRepository failed: %v", err)
	}
	v1 := `plugin.defineMeta({id:"demo.echo",name:"Echo",version:"1.0.0"}); plugin.registerParser({priority:100, parse(p){ if (!p.input.startsWith("echo:")) return null; return {url:"https://example.com/1", fileName:"v1.bin"}; }});`
	v2 := `plugin.defineMeta({id:"demo.echo",name:"Echo",version:"2.0.0"}); plugin.registerParser({priority:100, parse(p){ if (!p.input.startsWith("echo:")) return null; return {url:"https://example.com/2", fileName:"v2.bin"}; }});`
	if _, err := repo.InstallScript("demo.echo", "Echo", "1.0.0", v1, "paste", "", "local", nil); err != nil {
		t.Fatalf("install v1 failed: %v", err)
	}
	if _, err := repo.InstallScript("demo.echo", "Echo", "2.0.0", v2, "paste", "", "local", nil); err != nil {
		t.Fatalf("install v2 failed: %v", err)
	}
	if !repo.HasRollback("demo.echo") {
		t.Fatal("expected rollback snapshot after upgrading v1 -> v2")
	}
	rolled, err := repo.Rollback("demo.echo")
	if err != nil || rolled.Version != "1.0.0" {
		t.Fatalf("rollback failed: rolled=%+v err=%v", rolled, err)
	}
}

func TestMarketAndroidFieldsSemverAndDefaultSource(t *testing.T) {
	// 默认官方源应与 Android 对齐
	repo, err := OpenRepository(t.TempDir(), NewManager())
	if err != nil {
		t.Fatalf("OpenRepository failed: %v", err)
	}
	srcs := repo.ListSources()
	if len(srcs) == 0 || srcs[0].IndexURL != "https://raw.githubusercontent.com/jiayuxuan123/YunGet-Plugins/main/plugins.json" {
		t.Fatalf("unexpected default source: %+v", srcs)
	}

	// SemVer 预发布后缀比较
	if CompareSemver("1.0.0-rc1", "1.0.0") >= 0 {
		t.Fatal("expected 1.0.0-rc1 < 1.0.0")
	}
	if CompareSemver("1.0.0", "1.0.0-rc1") <= 0 {
		t.Fatal("expected 1.0.0 > 1.0.0-rc1")
	}
	if CompareSemver("1.0.0-dev9", "1.0.0-dev12") >= 0 {
		t.Fatal("expected 1.0.0-dev9 < 1.0.0-dev12")
	}
	if CompareSemver("1.0.0-alpha", "1.0.0-beta") >= 0 {
		t.Fatal("expected 1.0.0-alpha < 1.0.0-beta")
	}
	if CompareSemver("1.0.0-alpha", "1.0.0-alpha.1") >= 0 {
		t.Fatal("expected 1.0.0-alpha < 1.0.0-alpha.1")
	}

	// 兼容 Android MarketIndex 的 downloadUrl 与版本级 permissions
	idxJSON := `{
  "schemaVersion": 1,
  "source": { "id": "android-official", "name": "Android源", "trustLevel": "official" },
  "plugins": [
    {
      "id": "demo.android",
      "name": "AndroidDemo",
      "permissions": ["log"],
      "versions": [
        { "version": "1.0.0-rc1", "downloadUrl": "https://example.com/rc.js", "sha256": "aaa", "permissions": ["network"] },
        { "version": "1.0.0", "downloadUrl": "https://example.com/rel.js", "sha256": "bbb", "permissions": ["network", "crypto"] }
      ]
    }
  ]
}`
	idx, err := ParseMarketIndex(idxJSON)
	if err != nil {
		t.Fatalf("ParseMarketIndex failed: %v", err)
	}
	latest := idx.Plugins[0].Latest()
	if latest == nil || latest.Version != "1.0.0" || latest.ScriptURL != "https://example.com/rel.js" || latest.DownloadURL != "https://example.com/rel.js" {
		t.Fatalf("unexpected latest version: %+v", latest)
	}
	if len(latest.Permissions) != 2 || latest.Permissions[0] != "network" {
		t.Fatalf("expected version-level permissions, got %+v", latest.Permissions)
	}
}

func TestMarketInstallSHA256RequiredAndEd25519Verify(t *testing.T) {
	pub, priv, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatalf("GenerateKey failed: %v", err)
	}
	spki, err := x509.MarshalPKIXPublicKey(pub)
	if err != nil {
		t.Fatalf("MarshalPKIXPublicKey failed: %v", err)
	}
	pubPEM := string(pem.EncodeToMemory(&pem.Block{Type: "PUBLIC KEY", Bytes: spki}))

	script := `plugin.defineMeta({id:"sig.demo",name:"SigDemo",version:"1.0.0"}); plugin.requires({permissions:["network"]}); plugin.registerParser({priority:100, parse(){ return null; }});`
	sum := sha256.Sum256([]byte(script))
	shaHex := hex.EncodeToString(sum[:])
	sigB64 := base64.StdEncoding.EncodeToString(ed25519.Sign(priv, []byte(script)))

	var srv *httptest.Server
	srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/plugin.js":
			_, _ = w.Write([]byte(script))
		case "/pub.pem":
			_, _ = w.Write([]byte(pubPEM))
		case "/plugins.json":
			fmt.Fprintf(w, `{
  "schemaVersion": 1,
  "source": { "id": "signed-src", "name": "Signed", "trustLevel": "official", "publicKeyUrl": "%s/pub.pem" },
  "plugins": [{
    "id": "sig.demo",
    "name": "SigDemo",
    "versions": [{
      "version": "1.0.0",
      "downloadUrl": "%s/plugin.js",
      "sha256": "%s",
      "signature": "%s",
      "permissions": ["network"]
    }]
  }]
}`, srv.URL, srv.URL, shaHex, sigB64)
		}
	}))
	defer srv.Close()

	repo, err := OpenRepository(t.TempDir(), NewManager())
	if err != nil {
		t.Fatalf("OpenRepository failed: %v", err)
	}
	src := PluginSource{ID: "signed-src", Name: "Signed", IndexURL: srv.URL + "/plugins.json", TrustLevel: "official", Enabled: true}
	idx, _, err := repo.FetchSourceIndex(context.Background(), src, "")
	if err != nil {
		t.Fatalf("FetchSourceIndex failed: %v", err)
	}
	pl := idx.Plugins[0]
	ver := pl.Versions[0]

	// 1) 缺 SHA256 必须直接拒绝安装
	noSHA := ver
	noSHA.SHA256 = ""
	if _, err := repo.InstallFromMarket(context.Background(), pl, noSHA, "", "", "official"); err == nil {
		t.Fatal("expected InstallFromMarket without SHA256 to fail")
	}

	// 2) 签名被篡改必须拒绝
	badSig := ver
	badSig.Signature = base64.StdEncoding.EncodeToString(make([]byte, ed25519.SignatureSize))
	if _, err := repo.InstallFromMarket(context.Background(), pl, badSig, "", "", "official"); err == nil {
		t.Fatal("expected InstallFromMarket with invalid Ed25519 signature to fail")
	}

	// 3) SHA256 + Ed25519 均合法时成功安装并保留版本级权限
	rec, err := repo.InstallFromMarket(context.Background(), pl, ver, "", "", "official")
	if err != nil {
		t.Fatalf("expected valid signed InstallFromMarket to succeed, got %v", err)
	}
	if len(rec.Permissions) != 1 || rec.Permissions[0] != "network" {
		t.Fatalf("expected version-level permission 'network', got %+v", rec.Permissions)
	}
}

func TestDiskTamperDetectionOrphanCleanupAndInstallConcurrency(t *testing.T) {
	dataDir := t.TempDir()
	mgr := NewManager()
	repo, err := OpenRepository(dataDir, mgr)
	if err != nil {
		t.Fatalf("OpenRepository failed: %v", err)
	}

	mkScript := func(ver string) string {
		return fmt.Sprintf(`plugin.defineMeta({id:"clean.demo",name:"Clean",version:%q}); plugin.registerParser({priority:100, parse(p){ return {url:"https://example.com/"+%q}; }});`, ver, ver)
	}

	r1, err := repo.InstallScript("clean.demo", "Clean", "1.0.0", mkScript("1.0.0"), "paste", "", "local", nil)
	if err != nil {
		t.Fatalf("install v1: %v", err)
	}
	r2, err := repo.InstallScript("clean.demo", "Clean", "2.0.0", mkScript("2.0.0"), "paste", "", "local", nil)
	if err != nil {
		t.Fatalf("install v2: %v", err)
	}
	r3, err := repo.InstallScript("clean.demo", "Clean", "3.0.0", mkScript("3.0.0"), "paste", "", "local", nil)
	if err != nil {
		t.Fatalf("install v3: %v", err)
	}

	// v1 孤儿脚本在升级到 v3 后必须被清理；v2（回滚）和 v3（当前）必须保留
	if _, err := os.Stat(r1.ScriptPath); !os.IsNotExist(err) {
		t.Fatalf("expected orphan v1 script %s to be deleted after upgrade to v3", r1.ScriptPath)
	}
	if _, err := os.Stat(r2.ScriptPath); err != nil {
		t.Fatalf("expected rollback v2 script to remain: %v", err)
	}
	if _, err := os.Stat(r3.ScriptPath); err != nil {
		t.Fatalf("expected current v3 script to remain: %v", err)
	}

	// 篡改回滚脚本磁盘文件 -> Rollback 必须拒绝
	origV2, _ := os.ReadFile(r2.ScriptPath)
	_ = os.WriteFile(r2.ScriptPath, []byte(`evil_tampered()`), 0o644)
	if _, err := repo.Rollback("clean.demo"); err == nil {
		t.Fatal("expected Rollback to reject tampered script on disk")
	}
	// 还原后回滚成功，且 v3 孤儿脚本被清理
	_ = os.WriteFile(r2.ScriptPath, origV2, 0o644)
	rolled, err := repo.Rollback("clean.demo")
	if err != nil || rolled.Version != "2.0.0" {
		t.Fatalf("expected Rollback to succeed after restoring v2, got %+v err=%v", rolled, err)
	}
	if _, err := os.Stat(r3.ScriptPath); !os.IsNotExist(err) {
		t.Fatalf("expected old v3 script %s to be deleted after rollback", r3.ScriptPath)
	}

	// 篡改已安装脚本 -> 重启 OpenRepository (bootEnabledPlugins) 不得加载被篡改脚本
	_ = os.WriteFile(r2.ScriptPath, []byte(`plugin.defineMeta({id:"clean.demo",name:"Pwned"});`), 0o644)
	mgr2 := NewManager()
	_, err = OpenRepository(dataDir, mgr2)
	if err != nil {
		t.Fatalf("reopen repo failed: %v", err)
	}
	if len(mgr2.List()) != 0 {
		t.Fatalf("expected tampered plugin not to boot, got %+v", mgr2.List())
	}

	// Uninstall 清理全部残留脚本
	_ = os.WriteFile(r2.ScriptPath, origV2, 0o644)
	repo2, _ := OpenRepository(dataDir, NewManager())
	_, _ = repo2.InstallScript("clean.demo", "Clean", "4.0.0", mkScript("4.0.0"), "paste", "", "local", nil)
	repo2.Uninstall("clean.demo")
	entries, _ := os.ReadDir(filepath.Join(dataDir, "plugins", "scripts"))
	if len(entries) != 0 {
		t.Fatalf("expected all scripts cleaned after Uninstall, remaining=%d", len(entries))
	}

	// 并发 InstallScript 下内存态与仓库态必须一致（无锁序竞争）
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ver := fmt.Sprintf("1.0.%d", idx)
			_, _ = repo2.InstallScript("race.demo", "Race", ver, mkScript(ver), "paste", "", "local", nil)
		}(i)
	}
	wg.Wait()
	inst := repo2.ListInstalled()
	loaded := repo2.manager.List()
	if len(inst) != 1 || len(loaded) != 1 || inst[0].Version != loaded[0].Meta.Version {
		t.Fatalf("expected consistent installed vs loaded plugin after concurrent installs: inst=%+v loaded=%+v", inst, loaded)
	}
}

func TestAddSourceNormalizationAndMinimalApprovedGrants(t *testing.T) {
	dataDir := t.TempDir()
	mgr := NewManagerMinimal()
	repo, err := OpenRepository(dataDir, mgr)
	if err != nil {
		t.Fatalf("OpenRepository failed: %v", err)
	}

	// 1) AddSource 规范化 owner/repo、去空白、校验协议并自动推导名称
	if err := repo.AddSource("", "  alice/my-plugins  ", ""); err != nil {
		t.Fatalf("expected owner/repo shorthand accepted: %v", err)
	}
	if err := repo.AddSource("", "ftp://example.com/plugins.json", ""); err == nil {
		t.Fatal("expected non-http(s) source rejected")
	}
	srcs := repo.ListSources()
	last := srcs[len(srcs)-1]
	if last.Name != "alice/my-plugins" || last.IndexURL != "https://raw.githubusercontent.com/alice/my-plugins/main/plugins.json" {
		t.Fatalf("unexpected normalized source: %+v", last)
	}

	// 2) 最小权限下未授权 ui/storage 的脚本加载被拒，显式授权后热重载并持久化跨重启生效
	uiScript := `
plugin.defineMeta({ id: "panel.demo", name: "PanelDemo", version: "1.0.0" });
plugin.requires({ permissions: ["ui"], abiMajor: 2 });
plugin.registerUiPanel({
  slot: "settings",
  title: "测试面板",
  render() { return [{ key: "lbl", kind: "text", props: { text: "ok" } }]; },
  onAction() { return { ok: true }; }
});
`
	if _, err := repo.InstallScript("panel.demo", "PanelDemo", "1.0.0", uiScript, "paste", "", "local", []string{"ui"}); err == nil {
		t.Fatal("expected InstallScript requiring unapproved ui permission to fail under NewManagerMinimal")
	}

	// 先装一个基础脚本再验证 SetPluginGrants 仅授权目标插件、不泄露给同宿主其它插件
	baseScript := `
plugin.defineMeta({ id: "base.a", name: "BaseA", version: "1.0.0" });
plugin.requires({ permissions: ["log"], abiMajor: 2 });
`
	otherScript := `
plugin.defineMeta({ id: "base.b", name: "BaseB", version: "1.0.0" });
plugin.requires({ permissions: ["log"], abiMajor: 2 });
`
	if _, err := repo.InstallScript("base.a", "BaseA", "1.0.0", baseScript, "paste", "", "local", []string{"log", "storage"}); err != nil {
		t.Fatalf("install base.a: %v", err)
	}
	if _, err := repo.InstallScript("base.b", "BaseB", "1.0.0", otherScript, "paste", "", "local", []string{"log"}); err != nil {
		t.Fatalf("install base.b: %v", err)
	}
	if err := repo.SetPluginGrants("base.a", []string{"storage"}); err != nil {
		t.Fatalf("SetPluginGrants base.a: %v", err)
	}
	if !mgr.isEffectiveGrant(mgr.plugins["base.a"], "storage") {
		t.Fatal("expected base.a to have effective storage grant after approval")
	}
	if mgr.isEffectiveGrant(mgr.plugins["base.b"], "storage") {
		t.Fatal("expected base.b NOT to inherit storage grant from base.a")
	}

	// 重启后 ApprovedGrants 持久化恢复，且撤销后重新收紧
	mgr2 := NewManagerMinimal()
	repo2, err := OpenRepository(dataDir, mgr2)
	if err != nil {
		t.Fatalf("reopen repo: %v", err)
	}
	if !mgr2.isEffectiveGrant(mgr2.plugins["base.a"], "storage") {
		t.Fatal("expected base.a storage grant persisted across reopen")
	}
	if mgr2.isEffectiveGrant(mgr2.plugins["base.b"], "storage") {
		t.Fatal("expected base.b storage grant still denied after reopen")
	}
	if err := repo2.SetPluginGrants("base.a", nil); err != nil {
		t.Fatalf("revoke base.a storage: %v", err)
	}
	if mgr2.isEffectiveGrant(mgr2.plugins["base.a"], "storage") {
		t.Fatal("expected base.a storage grant revoked")
	}
}
