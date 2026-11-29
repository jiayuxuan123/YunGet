package plugin

import (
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
