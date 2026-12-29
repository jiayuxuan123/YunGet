package uiapp

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/modpack"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
)

func TestV3_FullEndToEndHostAndStudioAndPairing(t *testing.T) {
	a := newTestApp(t)
	dataDir := a.store.DataDir()
	defer func() {
		a.stopPollLoop()
		if a.relaySrv != nil {
			a.relaySrv.Stop()
		}
		if a.engine != nil {
			_ = a.engine.Close()
		}
	}()

	// 1) 启动事务迁移守护必须落盘回执与只读旧备份
	if a.migrationReceipt == nil {
		t.Fatalf("expected migrationReceipt created at startup")
	}
	migDir := filepath.Dir(a.migrationReceipt.LegacyBackupDir)
	if _, err := os.Stat(filepath.Join(migDir, "migration_v3_receipt.json")); err != nil {
		t.Fatalf("missing migration_v3_receipt.json in %s: %v", migDir, err)
	}
	if _, err := os.Stat(a.migrationReceipt.LegacyBackupDir); err != nil {
		t.Fatalf("missing legacy backup dir %s: %v", a.migrationReceipt.LegacyBackupDir, err)
	}

	// 2) 模组制作工坊：生成网盘提供者模板 -> 沙盒校验+试跑 -> 安装并热加载 -> 验证插件全链路调用
	a.mu.Lock()
	a.ensureAuthorDefaultsLocked()
	a.authorTemplate = "cloudProvider"
	a.authorID = "provider.studio-test"
	a.authorName = "工坊实测网盘"
	a.authorVersion = "1.2.3"
	a.authorPerms = map[string]bool{"http": true, "crypto": true, "account": true, "ui": true}
	a.authorCode = generateAuthorTemplateJS("cloudProvider", a.authorID, a.authorName, a.authorVersion, "qa", a.authorPermListLocked())
	a.authorTestInput = "https://pan.example-cloud.com/s/test99"
	a.validateAndTestAuthorPluginLocked(true)
	if !strings.HasPrefix(a.authorStatus, "ABI v2 校验通过") {
		t.Fatalf("studio validation failed: %s", a.authorStatus)
	}
	if !strings.Contains(a.authorTestOut, "示例文件.zip") {
		t.Fatalf("studio sandbox test output unexpected: %s", a.authorTestOut)
	}
	grants := append([]string{"http", "crypto", "log", "time"}, a.authorPermListLocked()...)
	if _, err := a.pluginRepo.InstallScript(a.authorID, a.authorName, a.authorVersion, a.authorCode, "local-studio", "studio://local", "community", grants); err != nil {
		t.Fatalf("install authored plugin: %v", err)
	}
	syncInstalledToModMgr(a.pluginRepo, a.modMgr)
	a.reloadPluginsLocked()
	a.mu.Unlock()

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	nick, used, total, handled, err := a.verifyAccountViaPlugin(ctx, "studio-test", "demo_cookie_12345678")
	if !handled || err != nil || nick != "演示账号" || used <= 0 || total <= 0 {
		t.Fatalf("verifyAccountViaPlugin failed: handled=%v err=%v nick=%q used=%d total=%d", handled, err, nick, used, total)
	}
	a.saveAccountToPluginVault("studio-test", nick, "demo_cookie_12345678")
	dirItems, handled, err := a.listDriveDirViaPlugin(ctx, "studio-test", "", "", "")
	if !handled || err != nil || len(dirItems) != 1 || dirItems[0].Name != "示例资料.pdf" {
		t.Fatalf("listDriveDirViaPlugin failed: handled=%v err=%v items=%+v", handled, err, dirItems)
	}
	shareItems, label, handled, err := a.resolveShareViaPlugin(ctx, "https://pan.example-cloud.com/s/test99", "")
	if !handled || err != nil || len(shareItems) != 1 || !strings.Contains(label, "工坊实测网盘") {
		t.Fatalf("resolveShareViaPlugin failed: handled=%v err=%v label=%q items=%+v", handled, err, label, shareItems)
	}
	dlURL, _, err := a.resolveDownloadLinkViaPlugin(ctx, parser.ResolvedItem{ID: "file-1", Platform: "studio-test"}, "")
	if err != nil || dlURL != "https://example.com/demo.zip" {
		t.Fatalf("resolveDownloadLinkViaPlugin failed: err=%v url=%q", err, dlURL)
	}

	// 3) 整合包制作器：勾选已装插件导出自定义 .ygpack -> Inspect 校验 SHA-256 与无凭证
	a.mu.Lock()
	a.ensureModpackBuilderDefaultsLocked()
	a.mpExportName = "实测自定义整合包"
	a.mpExportID = "qa.custom.pack"
	a.mpExportVersion = "2.0.0"
	a.mpSelectedIDs = map[string]bool{"provider.studio-test": true}
	a.mpIncludeTheme = true
	a.mpIncludeDLConfig = true
	a.mpIncludeModOrder = true
	customPack := filepath.Join(dataDir, "modpacks", "custom-qa.ygpack")
	a.modpackPathInput = customPack
	a.exportCustomModpackLocked()
	a.mu.Unlock()
	rep, err := modpack.Inspect(customPack, "windows", officialModpackPublicKey())
	if err != nil || len(rep.CompatibleIDs) != 1 || rep.CompatibleIDs[0] != "provider.studio-test" {
		t.Fatalf("custom exported modpack Inspect failed: err=%v rep=%+v", err, rep)
	}

	// 4) 官方全量 23 插件签名整合包：验签预览 -> 导入热加载 -> 安全模式瞬时卸载 -> 恢复 -> 完整回滚
	allPack := `c:\Users\38476\Desktop\yunluo\YunGet-Plugins\packs\all-cloud-drives.ygpack`
	if _, statErr := os.Stat(allPack); statErr == nil {
		a.mu.Lock()
		a.inspectModpackLocked(allPack)
		if a.mpInspectReport == nil || !a.mpInspectReport.SignatureValid || len(a.mpInspectReport.CompatibleIDs) < 23 {
			t.Fatalf("official all-cloud-drives inspect failed: status=%s rep=%+v", a.modpackStatusText, a.mpInspectReport)
		}
		a.importModpackLocked(allPack)
		if got := len(a.plugins.CloudProviders()); got < 17 {
			t.Fatalf("expected >= 17 CloudProviders live after hot-reload import, got %d (status=%s)", got, a.modpackStatusText)
		}
		// 验证整合包导入保留真实中文名称（不退化为 ID）
		for _, rec := range a.pluginRepo.ListInstalled() {
			if rec.ID == "provider.xunlei" && rec.Name != "迅雷云盘" {
				t.Fatalf("expected Chinese name for provider.xunlei, got %q", rec.Name)
			}
		}
		// 验证 YunUI 面板开关事件分发：aria2 (fieldId) 与 quark (actionId) 均能真实切换开关状态
		ctxPanel := context.Background()
		renderPanelSync := func(pluginID, panelID string) []YunIRNode {
			raw, err := a.plugins.RenderUiPanel(ctxPanel, pluginID, panelID, map[string]any{})
			if err != nil {
				t.Fatalf("RenderUiPanel(%s, %s) failed: %v", pluginID, panelID, err)
			}
			nodes, err := DecodeYunIR(string(raw))
			if err != nil {
				t.Fatalf("DecodeYunIR(%s, %s) failed: %v", pluginID, panelID, err)
			}
			return nodes
		}
		ariaNodes := renderPanelSync("engine.aria2-bridge", "config")
		var ariaSwID string
		for _, n := range ariaNodes {
			if n.Type == "switch" {
				ariaSwID = n.EventID()
				break
			}
		}
		if ariaSwID != "enabled" {
			t.Fatalf("expected aria2 switch EventID=enabled, got %q", ariaSwID)
		}
		if _, err := a.plugins.DispatchUiAction(ctxPanel, "engine.aria2-bridge", "config", map[string]any{
			"eventId": ariaSwID, "actionId": ariaSwID, "fieldId": ariaSwID, "action": "change", "payload": true, "value": true, "checked": true,
		}); err != nil {
			t.Fatalf("aria2 switch dispatch failed: %v", err)
		}
		ariaNodes2 := renderPanelSync("engine.aria2-bridge", "config")
		ariaChecked := false
		for _, n := range ariaNodes2 {
			if n.Type == "switch" && n.EventID() == "enabled" {
				ariaChecked, _ = n.Props["checked"].(bool)
			}
		}
		if !ariaChecked {
			t.Fatalf("expected aria2 switch checked=true after DispatchUiAction")
		}
		quarkNodes := renderPanelSync("provider.quark", "provider.quark.panel")
		var quarkSwID string
		var quarkBefore bool
		for _, n := range quarkNodes {
			if n.Type == "switch" {
				quarkSwID = n.EventID()
				quarkBefore, _ = n.Props["checked"].(bool)
				break
			}
		}
		if quarkSwID != "toggle_no_save" {
			t.Fatalf("expected quark switch EventID=toggle_no_save, got %q", quarkSwID)
		}
		if _, err := a.plugins.DispatchUiAction(ctxPanel, "provider.quark", "provider.quark.panel", map[string]any{
			"eventId": quarkSwID, "actionId": quarkSwID, "fieldId": quarkSwID, "action": "change", "payload": !quarkBefore, "value": !quarkBefore, "checked": !quarkBefore,
		}); err != nil {
			t.Fatalf("quark switch dispatch failed: %v", err)
		}
		quarkNodes2 := renderPanelSync("provider.quark", "provider.quark.panel")
		quarkAfter := quarkBefore
		for _, n := range quarkNodes2 {
			if n.Type == "switch" && n.EventID() == quarkSwID {
				quarkAfter, _ = n.Props["checked"].(bool)
			}
		}
		if quarkAfter == quarkBefore {
			t.Fatalf("expected quark switch to flip from %v to %v", quarkBefore, !quarkBefore)
		}
		// 安全模式开启：必须立刻卸载所有运行中插件
		_ = a.modMgr.SetSafeMode(true)
		a.reloadPluginsLocked()
		if got := len(a.plugins.CloudProviders()); got != 0 {
			t.Fatalf("SafeMode ON should unload all CloudProviders, got %d", got)
		}
		// 安全模式关闭：必须立刻按序恢复
		_ = a.modMgr.SetSafeMode(false)
		a.reloadPluginsLocked()
		if got := len(a.plugins.CloudProviders()); got < 17 {
			t.Fatalf("SafeMode OFF should restore >= 17 CloudProviders, got %d", got)
		}
		// 完整回滚上次整合包导入：仅保留原先的 provider.studio-test
		a.rollbackModpackLocked()
		if got := len(a.plugins.CloudProviders()); got != 1 {
			t.Fatalf("after modpack rollback expected only 1 prior CloudProvider, got %d", got)
		}
		a.mu.Unlock()
	}

	// 5) 跨设备配对 + 推送回执 + 局域网 Range 取回真文件
	a.mu.Lock()
	ch := a.generatePairingChallengeLocked()
	a.mu.Unlock()
	dev, err := a.pairingMgr.CompletePair(ch.Code, "qa-phone-1", "实测安卓机")
	if err != nil || dev.Token == "" {
		t.Fatalf("CompletePair failed: %v", err)
	}
	payloadFile := filepath.Join(dataDir, "delivered_sample.bin")
	sampleBytes := []byte("YunGet-3.0-Cross-Device-LAN-Fetch-Verified-Payload-Bytes-0123456789!")
	if err := os.WriteFile(payloadFile, sampleBytes, 0o644); err != nil {
		t.Fatal(err)
	}
	a.pairingMgr.RegisterDelivery("del-e2e-1", dev.ID, "测试回执文件", "delivered_sample.bin")
	a.pairingMgr.UpdateReceipt("del-e2e-1", "completed", 100, int64(len(sampleBytes)), payloadFile, "")

	req := httptest.NewRequest(http.MethodGet, "/api/v1/fetch?deliveryId=del-e2e-1", nil)
	req.Header.Set("Authorization", "Bearer "+dev.Token)
	req.Header.Set("Range", "bytes=0-15")
	rec := httptest.NewRecorder()
	a.pairingMgr.ServeFetch(rec, req)
	if rec.Code != http.StatusPartialContent || rec.Body.String() != string(sampleBytes[:16]) {
		t.Fatalf("ServeFetch Range failed: code=%d body=%q", rec.Code, rec.Body.String())
	}
}
