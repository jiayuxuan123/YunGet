package main

import (
	"bufio"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"encoding/pem"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/enginehub"
	"github.com/jiayuxuan123/yunget-mygo/internal/modmgr"
	"github.com/jiayuxuan123/yunget-mygo/internal/modpack"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/provider"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/turbodl"
	"github.com/jiayuxuan123/yunget-mygo/internal/version"
)

const officialPubKeyPEM = `-----BEGIN PUBLIC KEY-----
MCowBQYDK2VwAyEAreoDyAm377RaS2C91NsidyEFwLO8KDjvW3WLkRx7DqE=
-----END PUBLIC KEY-----`

func officialPubKey() ed25519.PublicKey {
	block, _ := pem.Decode([]byte(officialPubKeyPEM))
	if block == nil {
		return nil
	}
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		return nil
	}
	ed, _ := pub.(ed25519.PublicKey)
	return ed
}

type runtimeEnv struct {
	dataDir string
	st      *store.Store
	pm      *plugin.Manager
	repo    *plugin.Repository
	mm      *modmgr.Manager
	vault   *provider.IsolatedAccountVault
}

func openEnv(dataDir string) (*runtimeEnv, error) {
	if strings.TrimSpace(dataDir) == "" {
		if envDir := strings.TrimSpace(os.Getenv("YUNGET_DATA_DIR")); envDir != "" {
			dataDir = envDir
		} else if appData := os.Getenv("APPDATA"); appData != "" {
			dataDir = filepath.Join(appData, "YunGet")
		}
	}
	st, err := store.Open(dataDir)
	if err != nil {
		return nil, err
	}
	pm := plugin.NewManagerMinimal()
	for _, g := range []string{"account", "strategy", "ui", "webview", "storage", "fs", "timer"} {
		pm.SetGrant(g, true)
	}
	var isoVault *provider.IsolatedAccountVault
	if mk, err := os.ReadFile(filepath.Join(st.DataDir(), ".master.key")); err == nil && len(mk) > 0 {
		h := sha256.Sum256(append([]byte("yunget-isolated-vault-v1:"), mk...))
		if iv, verr := provider.NewIsolatedAccountVault(filepath.Join(st.DataDir(), "accounts_isolated"), h[:]); verr == nil {
			isoVault = iv
		}
	}
	repo, err := plugin.OpenRepository(st.DataDir(), pm)
	if err != nil {
		return nil, err
	}
	mm, err := modmgr.Open(st.DataDir())
	if err != nil {
		return nil, err
	}
	e := &runtimeEnv{
		dataDir: st.DataDir(),
		st:      st,
		pm:      pm,
		repo:    repo,
		mm:      mm,
		vault:   isoVault,
	}
	e.reloadPlugins()
	return e, nil
}

func (e *runtimeEnv) reloadPlugins() {
	e.pm.UnloadAll()
	if e.mm != nil && e.mm.SafeMode() {
		return
	}
	instMap := map[string]plugin.InstalledRecord{}
	for _, rec := range e.repo.ListInstalled() {
		instMap[rec.ID] = rec
	}
	seen := map[string]bool{}
	var order []string
	if e.mm != nil {
		for _, m := range e.mm.ListMods() {
			seen[m.ID] = true
			if m.Enabled && !m.Quarantined {
				if _, ok := instMap[m.ID]; ok {
					order = append(order, m.ID)
				}
			}
		}
	}
	for id, rec := range instMap {
		if !seen[id] && rec.Enabled {
			order = append(order, id)
		}
	}
	for _, id := range order {
		rec := instMap[id]
		raw, err := os.ReadFile(rec.ScriptPath)
		if err != nil {
			continue
		}
		grants := append([]string{"http", "crypto", "log", "time"}, rec.ApprovedGrants...)
		for _, g := range grants {
			e.pm.SetGrant(g, true)
		}
		e.pm.SetPluginGrants(rec.ID, grants)
		_, _ = e.pm.LoadScriptWithGrants(rec.ID, "installed:"+rec.ID, string(raw), grants)
	}
}

func driveAliases(raw string) []string {
	low := strings.ToLower(strings.TrimSpace(raw))
	base := strings.TrimPrefix(low, "provider.")
	out := []string{low, base, "provider." + base}
	aliasMap := map[string][]string{
		"123": {"pan123", "provider.pan123"}, "pan123": {"123", "provider.pan123"},
		"115": {"pan115", "provider.pan115"}, "pan115": {"115", "provider.pan115"},
		"c139": {"mobile139", "provider.mobile139"}, "mobile139": {"c139", "provider.mobile139"},
		"189": {"tianyi", "provider.tianyi"}, "tianyi": {"189", "provider.tianyi"},
		"ali": {"aliyun", "provider.aliyun"}, "aliyun": {"ali", "provider.aliyun"},
		"ilanzou": {"lanzou", "provider.lanzou"}, "lanzou": {"ilanzou", "provider.lanzou"},
	}
	if extra, ok := aliasMap[base]; ok {
		out = append(out, extra...)
	}
	return out
}

func (e *runtimeEnv) findProvider(idOrAlias string) (plugin.CloudProviderSpec, bool) {
	al := map[string]bool{}
	for _, k := range driveAliases(idOrAlias) {
		al[k] = true
	}
	for _, spec := range e.pm.CloudProviders() {
		if al[strings.ToLower(spec.ID)] || al[strings.ToLower(spec.PluginID)] {
			return spec, true
		}
	}
	return plugin.CloudProviderSpec{}, false
}

func (e *runtimeEnv) secretFor(idOrAlias string) string {
	for _, k := range driveAliases(idOrAlias) {
		if _, sec, ok := e.st.AccountSecret(k); ok && strings.TrimSpace(sec) != "" {
			return strings.TrimSpace(sec)
		}
	}
	return ""
}

func writeJSON(v any) {
	b, _ := json.MarshalIndent(v, "", "  ")
	fmt.Println(string(b))
}

func printUsage() {
	fmt.Print(`YunGet CLI & MCP Server (` + version.Current + `)

用法：
  yunget-cli [--data-dir <dir>] <command> [args...]

子命令：
  mcp                                   启动标准 stdio MCP Server（供 AI IDE / Agent 直接调用）
  plugin list                           列出已安装与已加载的插件及 CloudProvider
  plugin validate <file.js>             在独立沙盒校验插件语法、ABI v2 与扩展点
  plugin install <file.js>              安装并授权单个本地 JS 插件
  plugin enable|disable|uninstall <id>  启用、停用或卸载插件
  plugin safe-mode on|off               开启或关闭安全模式
  plugin verify <provider>              使用本机已保存账号调用插件 verifyAccount
  plugin drive-list <provider> [dirId]  使用插件 listDir 列举个人网盘目录
  plugin drive-dl <provider> <fileId>   使用插件 getDownloadLink 获取个人盘文件直链
  plugin resolve <url> [passcode]       使用匹配插件 resolveShare 解析分享链接
  plugin test-all                       全面检查所有已装插件加载、回调矩阵与 RenderIR 面板
  plugin scaffold <kind> <id> <outDir>  生成完整插件工程目录（cloudProvider|linkParser|strategyLayer|postProcess|webViewScript|uiPanel）
  modpack inspect <file.ygpack>         校验 .ygpack 的 Ed25519 签名、SHA-256 与插件清单
  modpack import <file.ygpack>          验签并导入 .ygpack 整合包（含全部权限与加载顺序）
  modpack export <out.ygpack> <id1,id2> 打包指定已装插件为 .ygpack（自动剥离所有凭证）
  engine list                           列出已配置下载引擎及健康状态
`)
}

func main() {
	var dataDir string
	fs := flag.NewFlagSet("yunget-cli", flag.ContinueOnError)
	fs.StringVar(&dataDir, "data-dir", "", "YunGet 数据目录（默认 %APPDATA%\\YunGet）")
	if err := fs.Parse(os.Args[1:]); err != nil {
		os.Exit(2)
	}
	args := fs.Args()
	if len(args) == 0 || args[0] == "help" || args[0] == "-h" || args[0] == "--help" {
		printUsage()
		return
	}

	if args[0] == "mcp" {
		runMCPServer(dataDir)
		return
	}

	env, err := openEnv(dataDir)
	if err != nil {
		fmt.Fprintf(os.Stderr, "初始化失败: %v\n", err)
		os.Exit(1)
	}

	switch args[0] {
	case "plugin":
		if err := handlePluginCmd(env, args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
			os.Exit(1)
		}
	case "modpack":
		if err := handleModpackCmd(env, args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
			os.Exit(1)
		}
	case "engine":
		if err := handleEngineCmd(env, args[1:]); err != nil {
			fmt.Fprintf(os.Stderr, "ERROR: %v\n", err)
			os.Exit(1)
		}
	default:
		printUsage()
		os.Exit(2)
	}
}

func handlePluginCmd(env *runtimeEnv, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("缺少 plugin 子命令")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	switch args[0] {
	case "list":
		writeJSON(map[string]any{
			"dataDir":        env.dataDir,
			"safeMode":       env.mm.SafeMode(),
			"installedCount": len(env.repo.ListInstalled()),
			"loadedCount":    len(env.pm.List()),
			"cloudProviders": env.pm.CloudProviders(),
			"uiPanels":       env.pm.UiPanels(""),
		})
		return nil

	case "validate":
		if len(args) < 2 {
			return fmt.Errorf("用法: plugin validate <file.js>")
		}
		raw, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		id := strings.TrimSuffix(filepath.Base(args[1]), ".js")
		sb := plugin.NewManagerMinimal()
		all := []string{"http", "crypto", "log", "time", "account", "strategy", "ui", "webview", "storage", "fs", "timer"}
		for _, g := range all {
			sb.SetGrant(g, true)
		}
		lp, err := sb.LoadScriptWithGrants(id, args[1], string(raw), all)
		if err != nil {
			return err
		}
		writeJSON(map[string]any{
			"ok":             true,
			"id":             lp.ID,
			"name":           lp.Meta.Name,
			"version":        lp.Meta.Version,
			"permissions":    lp.Permissions,
			"cloudProviders": lp.CloudProviders,
			"parsers":        lp.Parsers,
			"strategyHooks":  lp.StrategyHooks,
			"webViewScripts": lp.WebViewScripts,
			"uiPanels":       lp.UiPanels,
		})
		return nil

	case "install":
		if len(args) < 2 {
			return fmt.Errorf("用法: plugin install <file.js>")
		}
		raw, err := os.ReadFile(args[1])
		if err != nil {
			return err
		}
		id := strings.TrimSuffix(filepath.Base(args[1]), ".js")
		grants := []string{"http", "crypto", "log", "time", "account", "strategy", "ui", "webview", "storage", "fs"}
		rec, err := env.repo.InstallScript(id, "", "", string(raw), "local-studio", args[1], "community", grants)
		if err != nil {
			return err
		}
		_ = env.mm.UpsertMod(modmgr.ModEntry{ID: rec.ID, Name: rec.Name, Version: rec.Version, Category: "provider", Enabled: true, TrustLevel: "community"})
		writeJSON(rec)
		return nil

	case "enable", "disable", "uninstall":
		if len(args) < 2 {
			return fmt.Errorf("缺少插件 ID")
		}
		id := args[1]
		switch args[0] {
		case "enable":
			if err := env.repo.SetEnabled(id, true); err != nil {
				return err
			}
			_ = env.mm.SetEnabled(id, true)
		case "disable":
			if err := env.repo.SetEnabled(id, false); err != nil {
				return err
			}
			_ = env.mm.SetEnabled(id, false)
		case "uninstall":
			env.repo.Uninstall(id)
			_ = env.mm.RemoveMod(id)
		}
		writeJSON(map[string]any{"ok": true, "action": args[0], "id": id})
		return nil

	case "safe-mode":
		if len(args) < 2 {
			return fmt.Errorf("用法: plugin safe-mode on|off")
		}
		on := strings.EqualFold(args[1], "on") || args[1] == "true" || args[1] == "1"
		if err := env.mm.SetSafeMode(on); err != nil {
			return err
		}
		writeJSON(map[string]any{"ok": true, "safeMode": on})
		return nil

	case "verify":
		if len(args) < 2 {
			return fmt.Errorf("用法: plugin verify <provider>")
		}
		spec, ok := env.findProvider(args[1])
		if !ok {
			return fmt.Errorf("未找到已加载网盘插件: %s", args[1])
		}
		sec := env.secretFor(args[1])
		raw, err := env.pm.CloudVerifyAccount(ctx, spec.ID, map[string]any{"cookie": sec, "token": sec, "secret": sec})
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
		return nil

	case "drive-list":
		if len(args) < 2 {
			return fmt.Errorf("用法: plugin drive-list <provider> [dirId]")
		}
		spec, ok := env.findProvider(args[1])
		if !ok {
			return fmt.Errorf("未找到已加载网盘插件: %s", args[1])
		}
		dirId := ""
		if len(args) >= 3 {
			dirId = args[2]
		}
		sec := env.secretFor(args[1])
		raw, err := env.pm.CloudListDir(ctx, spec.ID, map[string]any{"dirId": dirId, "parentId": dirId, "path": dirId, "cookie": sec, "token": sec, "secret": sec})
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
		return nil

	case "drive-dl":
		if len(args) < 3 {
			return fmt.Errorf("用法: plugin drive-dl <provider> <fileId>")
		}
		spec, ok := env.findProvider(args[1])
		if !ok {
			return fmt.Errorf("未找到已加载网盘插件: %s", args[1])
		}
		sec := env.secretFor(args[1])
		raw, err := env.pm.CloudGetDownloadLink(ctx, spec.ID, map[string]any{"id": args[2], "fileId": args[2], "fid": args[2], "cookie": sec, "token": sec, "secret": sec})
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
		return nil

	case "resolve":
		if len(args) < 2 {
			return fmt.Errorf("用法: plugin resolve <url> [passcode]")
		}
		pwd := ""
		if len(args) >= 3 {
			pwd = args[2]
		}
		spec := env.pm.MatchCloudProvider(args[1])
		if spec == nil {
			descs, pname, err := env.pm.Parse(ctx, args[1])
			if err != nil {
				return err
			}
			writeJSON(map[string]any{"parser": pname, "descriptors": descs})
			return nil
		}
		sec := env.secretFor(spec.ID)
		raw, err := env.pm.CloudResolveShare(ctx, spec.ID, map[string]any{"url": args[1], "input": args[1], "password": pwd, "pwd": pwd, "cookie": sec, "token": sec, "secret": sec})
		if err != nil {
			return err
		}
		fmt.Println(string(raw))
		return nil

	case "test-all":
		providers := env.pm.CloudProviders()
		report := make([]map[string]any, 0, len(providers))
		for _, spec := range providers {
			methods := map[string]bool{}
			for _, m := range []string{"resolveShare", "getDownloadLink", "verifyAccount", "fetchQuota", "listDir", "createFolder", "renameItem", "moveItems", "deleteItems"} {
				methods[m] = env.pm.CloudProviderHasMethod(spec.ID, m)
			}
			report = append(report, map[string]any{
				"id":          spec.ID,
				"pluginId":    spec.PluginID,
				"name":        spec.Name,
				"hasAccount":  env.secretFor(spec.ID) != "",
				"methods":     methods,
			})
		}
		writeJSON(map[string]any{
			"loadedPlugins":  len(env.pm.List()),
			"cloudProviders": len(providers),
			"uiPanels":       len(env.pm.UiPanels("")),
			"matrix":         report,
		})
		return nil

	case "scaffold":
		if len(args) < 4 {
			return fmt.Errorf("用法: plugin scaffold <kind> <id> <outDir>")
		}
		kind, id, outDir := args[1], args[2], args[3]
		if err := os.MkdirAll(outDir, 0o755); err != nil {
			return err
		}
		js := buildScaffoldJS(kind, id)
		jsPath := filepath.Join(outDir, id+".js")
		if err := os.WriteFile(jsPath, []byte(js), 0o644); err != nil {
			return err
		}
		sum := sha256.Sum256([]byte(js))
		mf, _ := json.MarshalIndent(map[string]any{
			"schemaVersion": 2,
			"id":            id,
			"name":          id,
			"version":       "1.0.0",
			"author":        "local",
			"abiMajor":      2,
			"entry":         map[string]string{"language": "js", "pluginClass": id + ".js"},
			"sha256":        hex.EncodeToString(sum[:]),
		}, "", "  ")
		_ = os.WriteFile(filepath.Join(outDir, "turbodl-plugin.json"), mf, 0o644)
		writeJSON(map[string]any{"ok": true, "dir": outDir, "script": jsPath})
		return nil
	default:
		return fmt.Errorf("未知 plugin 子命令: %s", args[0])
	}
}

func handleModpackCmd(env *runtimeEnv, args []string) error {
	if len(args) == 0 {
		return fmt.Errorf("缺少 modpack 子命令")
	}
	switch args[0] {
	case "inspect":
		if len(args) < 2 {
			return fmt.Errorf("用法: modpack inspect <file.ygpack>")
		}
		rep, err := modpack.Inspect(args[1], "windows", officialPubKey())
		if err != nil {
			return err
		}
		writeJSON(rep)
		return nil
	case "import":
		if len(args) < 2 {
			return fmt.Errorf("用法: modpack import <file.ygpack>")
		}
		packPath := args[1]
		targetDir := filepath.Join(env.dataDir, "modpacks", "staged")
		res, err := modpack.VerifyAndInstall(packPath, targetDir, "windows", officialPubKey(), false)
		if err != nil {
			return err
		}
		installed := 0
		for _, id := range res.InstalledIDs {
			clean := strings.Map(func(r rune) rune {
				if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '.' || r == '-' || r == '_' {
					return r
				}
				return '_'
			}, id)
			raw, err := os.ReadFile(filepath.Join(targetDir, clean+".js"))
			if err != nil {
				continue
			}
			caps := []string{"http", "crypto", "log", "time", "ui", "account", "strategy", "webview", "fs", "storage"}
			if rec, err := env.repo.InstallScript(id, "", res.Manifest.Version, string(raw), "modpack", packPath, string(res.Manifest.TrustTier), caps); err == nil {
				_ = env.mm.UpsertMod(modmgr.ModEntry{ID: rec.ID, Name: rec.Name, Version: rec.Version, Category: "provider", Enabled: true, TrustLevel: string(res.Manifest.TrustTier)})
				installed++
			}
		}
		writeJSON(map[string]any{"ok": true, "signatureValid": res.SignatureValid, "installed": installed, "skipped": len(res.SkippedIDs)})
		return nil
	case "export":
		if len(args) < 3 {
			return fmt.Errorf("用法: modpack export <out.ygpack> <id1,id2,...>")
		}
		want := map[string]bool{}
		for _, s := range strings.Split(args[2], ",") {
			if t := strings.TrimSpace(s); t != "" {
				want[t] = true
			}
		}
		var plugs []modpack.ExportPlugin
		for _, rec := range env.repo.ListInstalled() {
			if !want[rec.ID] && !want["all"] {
				continue
			}
			raw, err := os.ReadFile(rec.ScriptPath)
			if err != nil {
				continue
			}
			plugs = append(plugs, modpack.ExportPlugin{
				ID:           rec.ID,
				Version:      rec.Version,
				Platforms:    []string{"windows", "android"},
				Capabilities: rec.ApprovedGrants,
				Content:      raw,
			})
		}
		err := modpack.Export(args[1], modpack.ExportInput{
			Manifest: modpack.Manifest{
				ID:          "yunget.cli.pack",
				Name:        "YunGet CLI 整合包",
				Version:     "1.0.0",
				Author:      "cli",
				Description: "通过 yunget-cli 导出（不含任何账号凭证与 Cookie）",
				TrustTier:   modpack.TrustCommunity,
				Platforms:   []string{"windows", "android"},
			},
			Plugins: plugs,
		})
		if err != nil {
			return err
		}
		writeJSON(map[string]any{"ok": true, "out": args[1], "count": len(plugs)})
		return nil
	default:
		return fmt.Errorf("未知 modpack 子命令: %s", args[0])
	}
}

func handleEngineCmd(env *runtimeEnv, args []string) error {
	opts := turbodl.EngineOptions{CheckpointDir: filepath.Join(env.dataDir, "checkpoints"), MaxActiveTasks: 2}
	eng, _ := turbodl.Open(opts)
	hub := enginehub.NewHub(enginehub.NewBuiltinProvider(eng, version.Current), env.dataDir, opts)
	defer hub.Close()
	writeJSON(hub.Statuses())
	return nil
}

func buildScaffoldJS(kind, id string) string {
	shortID := strings.TrimPrefix(id, "provider.")
	switch kind {
	case "uiPanel":
		return fmt.Sprintf(`plugin.requires({ abiMajor: 2, permissions: ['ui', 'time', 'log'] });
plugin.defineMeta({ id: %q, name: %q, version: '1.0.0', author: 'local' });
var panelState = { enabled: true };
plugin.registerUiPanel({
  id: %q + '.panel',
  slot: 'settings',
  title: %q,
  render: function () {
    return [
      { key: 'h1', kind: 'heading', props: { text: %q } },
      { key: 'sw1', kind: 'switch', props: { label: '启用选项', checked: panelState.enabled, actionId: 'toggle' } }
    ];
  },
  onAction: function (ev) {
    if (ev && ev.actionId === 'toggle') panelState.enabled = !panelState.enabled;
    return { enabled: panelState.enabled };
  }
});
`, id, id, id, id, id)
	default:
		return fmt.Sprintf(`plugin.requires({ abiMajor: 2, permissions: ['http', 'crypto', 'time', 'log'] });
plugin.defineMeta({ id: %q, name: %q, version: '1.0.0', author: 'local' });
plugin.registerCloudProvider({
  id: %q,
  name: %q,
  matchPatterns: ['*://*.example.com/*'],
  capabilities: ['share', 'drive', 'account'],
  verifyAccount: function (args) { return { ok: true, nickname: 'demo', usedBytes: 0, totalBytes: 0 }; },
  fetchQuota: function (args) { return { usedBytes: 0, totalBytes: 0 }; },
  listDir: function (args) { return { items: [] }; },
  resolveShare: function (args) { return { title: 'demo', items: [] }; },
  getDownloadUrl: function (args) { return { url: 'https://example.com/file.bin', headers: {} }; }
});
`, id, id, shortID, id)
	}
}

// ---------- Stdio MCP Server (JSON-RPC 2.0) ----------

func runMCPServer(dataDir string) {
	reader := bufio.NewReader(os.Stdin)
	enc := json.NewEncoder(os.Stdout)
	for {
		line, err := reader.ReadBytes('\n')
		if err != nil {
			if err == io.EOF {
				return
			}
			continue
		}
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      any             `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if json.Unmarshal(line, &req) != nil || req.Method == "" {
			continue
		}
		reply := func(result any, errObj any) {
			if req.ID == nil {
				return
			}
			resp := map[string]any{"jsonrpc": "2.0", "id": req.ID}
			if errObj != nil {
				resp["error"] = errObj
			} else {
				resp["result"] = result
			}
			_ = enc.Encode(resp)
		}

		switch req.Method {
		case "initialize":
			reply(map[string]any{
				"protocolVersion": "2024-11-05",
				"serverInfo":      map[string]any{"name": "yunget-mcp", "version": version.Current},
				"capabilities":    map[string]any{"tools": map[string]any{}},
			}, nil)
		case "notifications/initialized":
		case "tools/list":
			reply(map[string]any{"tools": mcpToolsSchema()}, nil)
		case "tools/call":
			var p struct {
				Name      string         `json:"name"`
				Arguments map[string]any `json:"arguments"`
			}
			_ = json.Unmarshal(req.Params, &p)
			res, callErr := dispatchMCPTool(dataDir, p.Name, p.Arguments)
			if callErr != nil {
				reply(map[string]any{
					"isError": true,
					"content": []map[string]any{{"type": "text", "text": callErr.Error()}},
				}, nil)
			} else {
				b, _ := json.MarshalIndent(res, "", "  ")
				reply(map[string]any{
					"content": []map[string]any{{"type": "text", "text": string(b)}},
				}, nil)
			}
		default:
			reply(nil, map[string]any{"code": -32601, "message": "method not found: " + req.Method})
		}
	}
}

func mcpToolsSchema() []map[string]any {
	obj := func(props map[string]any, req ...string) map[string]any {
		return map[string]any{"type": "object", "properties": props, "required": req}
	}
	str := func(desc string) map[string]any { return map[string]any{"type": "string", "description": desc} }
	return []map[string]any{
		{"name": "yunget_plugin_list", "description": "列出 YunGet 已安装与已加载的全部插件、网盘提供者与 UI 面板", "inputSchema": obj(map[string]any{})},
		{"name": "yunget_plugin_validate", "description": "在独立隔离沙盒校验一段 ABI v2 插件 JS 代码或本地路径", "inputSchema": obj(map[string]any{"id": str("插件 ID"), "script": str("JS 源码")}, "id", "script")},
		{"name": "yunget_plugin_install", "description": "将校验通过的插件 JS 源码安装进 YunGet 并启用", "inputSchema": obj(map[string]any{"id": str("插件 ID"), "name": str("插件名称"), "version": str("版本号"), "script": str("JS 源码")}, "id", "script")},
		{"name": "yunget_plugin_verify_account", "description": "调用已安装网盘插件的 verifyAccount 验证本机已保存的账号凭证", "inputSchema": obj(map[string]any{"provider": str("网盘标识，如 quark / mobile139 / baidu / lanzou")}, "provider")},
		{"name": "yunget_plugin_list_dir", "description": "调用已安装网盘插件的 listDir 列举个人网盘目录", "inputSchema": obj(map[string]any{"provider": str("网盘标识"), "dirId": str("目录 ID，留空列根目录")}, "provider")},
		{"name": "yunget_plugin_get_download_url", "description": "调用已安装网盘插件的 getDownloadLink 获取文件高速直链", "inputSchema": obj(map[string]any{"provider": str("网盘标识"), "fileId": str("文件 ID")}, "provider", "fileId")},
		{"name": "yunget_plugin_resolve_share", "description": "调用匹配的网盘插件 resolveShare 解析分享链接", "inputSchema": obj(map[string]any{"url": str("分享链接或文本"), "passcode": str("提取码（可选）")}, "url")},
		{"name": "yunget_modpack_inspect", "description": "检查并验证 .ygpack 整合包的 Ed25519 签名、SHA-256 与插件列表", "inputSchema": obj(map[string]any{"path": str(".ygpack 文件路径")}, "path")},
		{"name": "yunget_modpack_export", "description": "将指定已安装插件打包导出为不含凭证的 .ygpack 整合包", "inputSchema": obj(map[string]any{"outPath": str("输出 .ygpack 路径"), "pluginIds": str("逗号分隔的插件 ID，或 all")}, "outPath", "pluginIds")},
	}
}

func dispatchMCPTool(dataDir, name string, args map[string]any) (any, error) {
	strArg := func(k string) string {
		if v, ok := args[k]; ok && v != nil {
			return strings.TrimSpace(fmt.Sprint(v))
		}
		return ""
	}
	env, err := openEnv(dataDir)
	if err != nil {
		return nil, err
	}
	if !env.st.Settings().MCPEnabled && os.Getenv("YUNGET_MCP_ALLOW") != "1" {
		return nil, fmt.Errorf("本机 MCP 服务未开启：请先在云取桌面端「插件与模组 → AI 与 MCP」打开「启用 MCP」开关")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()

	switch name {
	case "yunget_plugin_list":
		return map[string]any{
			"safeMode":       env.mm.SafeMode(),
			"installed":      env.repo.ListInstalled(),
			"cloudProviders": env.pm.CloudProviders(),
			"uiPanels":       env.pm.UiPanels(""),
		}, nil
	case "yunget_plugin_validate":
		sb := plugin.NewManagerMinimal()
		all := []string{"http", "crypto", "log", "time", "account", "strategy", "ui", "webview", "storage", "fs", "timer"}
		for _, g := range all {
			sb.SetGrant(g, true)
		}
		lp, err := sb.LoadScriptWithGrants(strArg("id"), "mcp:validate", strArg("script"), all)
		if err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "id": lp.ID, "name": lp.Meta.Name, "version": lp.Meta.Version, "cloudProviders": lp.CloudProviders, "uiPanels": lp.UiPanels}, nil
	case "yunget_plugin_install":
		id := strArg("id")
		pName := strArg("name")
		if pName == "" {
			pName = id
		}
		ver := strArg("version")
		if ver == "" {
			ver = "1.0.0"
		}
		grants := []string{"http", "crypto", "log", "time", "account", "strategy", "ui", "webview", "storage", "fs"}
		rec, err := env.repo.InstallScript(id, pName, ver, strArg("script"), "local-studio", "mcp://install", "community", grants)
		if err != nil {
			return nil, err
		}
		_ = env.mm.UpsertMod(modmgr.ModEntry{ID: rec.ID, Name: rec.Name, Version: rec.Version, Category: "provider", Enabled: true, TrustLevel: "community"})
		return rec, nil
	case "yunget_plugin_verify_account":
		prov := strArg("provider")
		spec, ok := env.findProvider(prov)
		if !ok {
			return nil, fmt.Errorf("未找到网盘插件: %s", prov)
		}
		sec := env.secretFor(prov)
		raw, err := env.pm.CloudVerifyAccount(ctx, spec.ID, map[string]any{"cookie": sec, "token": sec, "secret": sec})
		if err != nil {
			return nil, err
		}
		var out any
		_ = json.Unmarshal(raw, &out)
		return out, nil
	case "yunget_plugin_list_dir":
		prov := strArg("provider")
		spec, ok := env.findProvider(prov)
		if !ok {
			return nil, fmt.Errorf("未找到网盘插件: %s", prov)
		}
		sec := env.secretFor(prov)
		dirId := strArg("dirId")
		raw, err := env.pm.CloudListDir(ctx, spec.ID, map[string]any{"dirId": dirId, "parentId": dirId, "path": dirId, "cookie": sec, "token": sec, "secret": sec})
		if err != nil {
			return nil, err
		}
		var out any
		_ = json.Unmarshal(raw, &out)
		return out, nil
	case "yunget_plugin_get_download_url":
		prov := strArg("provider")
		spec, ok := env.findProvider(prov)
		if !ok {
			return nil, fmt.Errorf("未找到网盘插件: %s", prov)
		}
		sec := env.secretFor(prov)
		fid := strArg("fileId")
		raw, err := env.pm.CloudGetDownloadLink(ctx, spec.ID, map[string]any{"id": fid, "fileId": fid, "fid": fid, "cookie": sec, "token": sec, "secret": sec})
		if err != nil {
			return nil, err
		}
		var out any
		_ = json.Unmarshal(raw, &out)
		return out, nil
	case "yunget_plugin_resolve_share":
		u := strArg("url")
		pwd := strArg("passcode")
		spec := env.pm.MatchCloudProvider(u)
		if spec == nil {
			return nil, fmt.Errorf("未找到匹配该链接的已安装网盘插件")
		}
		sec := env.secretFor(spec.ID)
		raw, err := env.pm.CloudResolveShare(ctx, spec.ID, map[string]any{"url": u, "input": u, "password": pwd, "pwd": pwd, "cookie": sec, "token": sec, "secret": sec})
		if err != nil {
			return nil, err
		}
		var out any
		_ = json.Unmarshal(raw, &out)
		return out, nil
	case "yunget_modpack_inspect":
		return modpack.Inspect(strArg("path"), "windows", officialPubKey())
	case "yunget_modpack_export":
		outPath := strArg("outPath")
		if err := handleModpackCmd(env, []string{"export", outPath, strArg("pluginIds")}); err != nil {
			return nil, err
		}
		return map[string]any{"ok": true, "outPath": outPath}, nil
	default:
		return nil, fmt.Errorf("未知 MCP 工具: %s", name)
	}
}
