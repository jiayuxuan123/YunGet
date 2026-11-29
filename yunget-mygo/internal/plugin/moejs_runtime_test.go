package plugin

import (
	"context"
	"testing"
)

func TestMoeJSPluginSandboxCompatibility(t *testing.T) {
	mgr := NewManager()
	script := `
plugin.defineMeta({ id: "parser.demo", name: "moejs Demo 解析器", version: "1.0.0" });
plugin.requires({ permissions: ["crypto", "log", "time"], abiMajor: 1 });

plugin.registerParser({
  priority: 300,
  parse(payload) {
    if (!payload.input.startsWith("demo://")) return null;
    const sig = host.crypto.sha256(payload.input).slice(0, 8);
    host.log.info("parsed with sig=" + sig);
    return {
      url: "https://example.com/files/" + sig + ".bin",
      fileName: "demo_" + sig + ".bin",
      platform: "demo"
    };
  }
});
`
	lp, err := mgr.LoadScript("parser.demo", "inline:demo", script)
	if err != nil {
		t.Fatalf("LoadScript failed: %v", err)
	}
	if lp.Meta.Name != "moejs Demo 解析器" || lp.Parsers != 1 {
		t.Fatalf("unexpected plugin meta/parsers: %+v", lp)
	}
	items, name, err := mgr.Parse(context.Background(), "demo://hello")
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if name != "moejs Demo 解析器" || len(items) != 1 || items[0].FileName == "" {
		t.Fatalf("unexpected parse result: name=%q items=%+v", name, items)
	}
	if len(lp.Logs) == 0 {
		t.Fatalf("expected plugin log entry")
	}
}
