package uiapp

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
	"github.com/jiayuxuan123/yunget-mygo/internal/parser"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
	"github.com/jiayuxuan123/yunget-mygo/internal/provider"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
	"github.com/jiayuxuan123/yunget-mygo/internal/wasmrt"
)

// reloadPluginsLocked 统一按 modMgr 安全模式、加载顺序、隔离状态与分项授权重载 Goja 运行态插件，
// 并同步已加载的 CloudProvider 到 provider.Registry，确保启动、安全模式、方案切换、排序调整、
// 整合包导入与回滚全部实时生效。
func (a *App) reloadPluginsLocked() {
	if a.plugins == nil {
		return
	}
	a.plugins.UnloadAll()
	if a.providers != nil {
		a.providers = provider.NewRegistry()
	}

	if a.wasmSanitizerMod != nil {
		ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
		_ = a.wasmSanitizerMod.Close(ctx)
		cancel()
		a.wasmSanitizerMod = nil
	}

	// 安全模式开启时，强制停用全部第三方/已安装插件
	if a.modMgr != nil && a.modMgr.SafeMode() {
		if a.store != nil {
			a.store.AddLog("INFO", "plugin", "安全模式已开启：所有已安装插件已从运行时卸载")
		}
		return
	}

	// 收集已安装插件元数据与脚本路径
	installedMap := map[string]plugin.InstalledRecord{}
	if a.pluginRepo != nil {
		for _, rec := range a.pluginRepo.ListInstalled() {
			installedMap[rec.ID] = rec
		}
	}

	// 严格按 modMgr.ListMods() 的加载顺序加载（未在 modMgr 记录的补在尾部）
	orderedIDs := make([]string, 0, len(installedMap))
	seen := map[string]bool{}
	if a.modMgr != nil {
		for _, m := range a.modMgr.ListMods() {
			if m.Quarantined || !m.Enabled {
				seen[m.ID] = true
				continue
			}
			if _, ok := installedMap[m.ID]; ok {
				orderedIDs = append(orderedIDs, m.ID)
				seen[m.ID] = true
			}
		}
	}
	for id, rec := range installedMap {
		if seen[id] || !rec.Enabled {
			continue
		}
		orderedIDs = append(orderedIDs, id)
	}

	loadedCount := 0
	for _, id := range orderedIDs {
		raw, rec, err := a.pluginRepo.ReadVerifiedScript(id)
		if err != nil || len(raw) == 0 {
			if a.store != nil && err != nil {
				a.store.AddLog("ERROR", "plugin", fmt.Sprintf("跳过未通过完整性校验的插件 [%s]: %v", id, err))
			}
			continue
		}
		if plugin.IsWasmRecord(rec) || plugin.IsWasmBinary(raw) {
			if rec.ID == "wasm.filename-sanitizer" {
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
				mod, werr := wasmrt.LoadModule(ctx, rec.ID, raw, extkernel.NewCapabilityGranter(), nil, wasmrt.Config{})
				cancel()
				if werr != nil {
					if a.store != nil {
						a.store.AddLog("ERROR", "plugin", fmt.Sprintf("WASM 模块加载失败 [%s]: %v", rec.ID, werr))
					}
				} else {
					a.wasmSanitizerMod = mod
					loadedCount++
				}
			} else {
				loadedCount++
			}
			continue
		}
		grants := append([]string{"http", "crypto", "log", "time"}, rec.ApprovedGrants...)
		for _, g := range grants {
			a.plugins.SetGrant(g, true)
		}
		a.plugins.SetPluginGrants(rec.ID, grants)
		if _, err := a.plugins.LoadScriptWithGrants(rec.ID, "installed:"+rec.ID, string(raw), grants); err != nil {
			if a.modMgr != nil {
				_, _ = a.modMgr.RecordCrash(rec.ID, err.Error())
			}
			if a.store != nil {
				a.store.AddLog("ERROR", "plugin", fmt.Sprintf("加载插件失败 [%s]: %v", rec.ID, err))
			}
			continue
		}
		loadedCount++
	}

	// 非纯宿主且未装任何插件时保留内置示例解析器，方便演示（安全模式下不加载）
	if !provider.PureHostBuild && loadedCount == 0 {
		_, _ = a.plugins.LoadScriptWithGrants("parser.custom.demo", "builtin:demo", sampleMoeJSPlugin, []string{"http", "crypto", "log", "time"})
	}

	if a.store != nil {
		a.store.AddLog("INFO", "plugin", fmt.Sprintf("运行时已按序加载 %d 个插件（CloudProvider %d 个，UiPanel %d 个）",
			loadedCount, len(a.plugins.CloudProviders()), len(a.plugins.UiPanels(""))))
	}
}

// canonicalDriveAliases 将短网盘标识（如 quark / baidu / 123 / 115 / c139）与插件 ID（provider.quark 等）互相映射。
func canonicalDriveAliases(raw string) []string {
	low := strings.ToLower(strings.TrimSpace(raw))
	if low == "" {
		return nil
	}
	base := strings.TrimPrefix(low, "provider.")
	out := []string{low, base, "provider." + base}
	aliasMap := map[string][]string{
		"123":        {"pan123", "provider.pan123", "123pan"},
		"pan123":     {"123", "provider.pan123", "123pan"},
		"115":        {"pan115", "provider.pan115"},
		"pan115":     {"115", "provider.pan115"},
		"c139":       {"mobile139", "provider.mobile139", "139"},
		"mobile139":  {"c139", "provider.mobile139", "139"},
		"189":        {"tianyi", "provider.tianyi"},
		"tianyi":     {"189", "provider.tianyi"},
		"ali":        {"aliyun", "provider.aliyun"},
		"aliyun":     {"ali", "provider.aliyun"},
		"ilanzou":    {"provider.ilanzou"},
		"lanzou":     {"provider.lanzou"},
		"feijipan":   {"provider.feijipan"},
		"weiyun":     {"provider.weiyun"},
		"wopan":      {"provider.wopan"},
		"ctfile":     {"provider.ctfile"},
		"google":     {"gdrive", "provider.gdrive"},
		"gdrive":     {"google", "provider.gdrive"},
		"jianguo":    {"jianguoyun", "provider.jianguoyun"},
		"jianguoyun": {"jianguo", "provider.jianguoyun"},
	}
	if extra, ok := aliasMap[base]; ok {
		out = append(out, extra...)
	}
	return out
}

// findCloudProviderSpec 根据平台短名或 providerID 查找已加载的 JS CloudProvider。
func (a *App) findCloudProviderSpec(platformOrID string) (plugin.CloudProviderSpec, bool) {
	if a.plugins == nil {
		return plugin.CloudProviderSpec{}, false
	}
	aliases := canonicalDriveAliases(platformOrID)
	if len(aliases) == 0 {
		return plugin.CloudProviderSpec{}, false
	}
	aliasSet := make(map[string]bool, len(aliases))
	for _, k := range aliases {
		aliasSet[strings.ToLower(k)] = true
	}
	for _, spec := range a.plugins.CloudProviders() {
		if aliasSet[strings.ToLower(spec.ID)] || aliasSet[strings.ToLower(spec.PluginID)] {
			return spec, true
		}
	}
	return plugin.CloudProviderSpec{}, false
}

// accountSecretByAliases 按全部规范别名查找已保存的网盘账号凭证（如 mobile139 <-> c139、pan123 <-> 123、pan115 <-> 115）。
func (a *App) accountSecretByAliases(platformOrID string) (string, string, bool) {
	if a.store == nil {
		return "", "", false
	}
	if nick, sec, ok := a.store.AccountSecret(platformOrID); ok && strings.TrimSpace(sec) != "" {
		return nick, sec, true
	}
	for _, al := range canonicalDriveAliases(platformOrID) {
		if nick, sec, ok := a.store.AccountSecret(al); ok && strings.TrimSpace(sec) != "" {
			return nick, sec, true
		}
	}
	return "", "", false
}

// resolvePluginSecret 优先从插件隔离凭证库读取活跃账号凭证，缺失时回落传入或主库按别名查到的 legacy secret（兼容迁移期）。
func (a *App) resolvePluginSecret(pluginID, fallbackSecret string) string {
	if a.isolatedVault != nil && strings.TrimSpace(pluginID) != "" {
		if active, err := a.isolatedVault.GetActive(pluginID); err == nil && active != nil {
			for _, key := range []string{"cookie", "token", "accessToken", "secret"} {
				if val, ok, _ := a.isolatedVault.GetSecret(pluginID, active.ID, key); ok && strings.TrimSpace(val) != "" {
					return strings.TrimSpace(val)
				}
			}
		}
	}
	if strings.TrimSpace(fallbackSecret) != "" {
		return strings.TrimSpace(fallbackSecret)
	}
	if _, sec, ok := a.accountSecretByAliases(pluginID); ok {
		return strings.TrimSpace(sec)
	}
	return ""
}

// saveAccountToPluginVault 将用户在 UI 登录的账号凭证同步存入该插件专属的隔离加密凭证库，
// 使 JS 插件在调用 host.account.getActive() / getSecret() 时能立即拿到隔离凭证。
func (a *App) saveAccountToPluginVault(platformOrID, nickname, secret string) {
	if a.isolatedVault == nil || strings.TrimSpace(secret) == "" {
		return
	}
	spec, ok := a.findCloudProviderSpec(platformOrID)
	if !ok || spec.PluginID == "" {
		return
	}
	sec := strings.TrimSpace(secret)
	secrets := map[string]string{
		"cookie": sec,
		"token":  sec,
		"secret": sec,
	}
	meta := map[string]any{
		"nickname": strings.TrimSpace(nickname),
		"platform": spec.ID,
		"updated":  time.Now().Unix(),
	}
	_ = a.isolatedVault.SaveAccount(spec.PluginID, "default", meta, secrets)
}

// accountsOfByAliases 按规范别名聚合去重返回全部已保存账号，避免 pan123/123、c139/mobile139 切换列表漏项。
func (a *App) accountsOfByAliases(platformOrID string) []store.Account {
	if a.store == nil {
		return nil
	}
	seen := map[string]bool{}
	var out []store.Account
	addList := func(list []store.Account) {
		for _, ac := range list {
			if seen[ac.ID] {
				continue
			}
			seen[ac.ID] = true
			out = append(out, ac)
		}
	}
	addList(a.store.AccountsOf(platformOrID))
	for _, al := range canonicalDriveAliases(platformOrID) {
		addList(a.store.AccountsOf(al))
	}
	return out
}

// primaryAccountByAliases 按规范别名查找已登录的主账号（解决 pan123/123、c139/mobile139 等别名展示不一致）。
func (a *App) primaryAccountByAliases(platformOrID string) (store.Account, bool) {
	if a.store == nil {
		return store.Account{}, false
	}
	if acc, ok := a.store.PrimaryAccount(platformOrID); ok {
		return acc, true
	}
	for _, al := range canonicalDriveAliases(platformOrID) {
		if acc, ok := a.store.PrimaryAccount(al); ok {
			return acc, true
		}
	}
	return store.Account{}, false
}

// resolveDriveSecretWithPlugin 统一按规范别名与插件隔离凭证库获取网盘密钥。
func (a *App) resolveDriveSecretWithPlugin(drv string) (string, bool) {
	_, sec, ok := a.accountSecretByAliases(drv)
	if spec, found := a.findCloudProviderSpec(drv); found {
		if vsec := a.resolvePluginSecret(spec.PluginID, sec); vsec != "" {
			return vsec, true
		}
	}
	return strings.TrimSpace(sec), ok && strings.TrimSpace(sec) != ""
}

// listShareDirViaPlugin 尝试通过已安装的 JS CloudProvider 插件展开分享子目录。
func (a *App) listShareDirViaPlugin(ctx context.Context, dir parser.ResolvedItem) ([]parser.ResolvedItem, bool, error) {
	spec, ok := a.findCloudProviderSpec(dir.Platform)
	if !ok {
		return nil, false, nil
	}
	method := ""
	if a.plugins.CloudProviderHasMethod(spec.ID, "listShareDir") {
		method = "listShareDir"
	} else if a.plugins.CloudProviderHasMethod(spec.ID, "resolveShare") && strings.TrimSpace(dir.ShareID) != "" {
		method = "resolveShare"
	}
	if method == "" {
		return nil, false, nil
	}
	sec, _ := a.resolveDriveSecretWithPlugin(spec.ID)
	pwd := strings.TrimSpace(a.passcode)
	payload := map[string]any{
		"url":        dir.URL,
		"input":      dir.URL,
		"dirId":      dir.ID,
		"parentId":   dir.ID,
		"fid":        dir.ID,
		"path":       dir.Path,
		"shareId":    dir.ShareID,
		"shareToken": dir.ShareToken,
		"stoken":     dir.ShareToken,
		"password":   pwd,
		"passcode":   pwd,
		"pwd":        pwd,
		"fidToken":   dir.FIDToken,
		"userId":     dir.UserID,
		"cookie":     sec,
		"token":      sec,
		"secret":     sec,
	}
	var raw json.RawMessage
	var err error
	if method == "listShareDir" {
		raw, err = a.plugins.CallCloudProvider(ctx, spec.ID, "listShareDir", payload)
	} else {
		raw, err = a.plugins.CloudResolveShare(ctx, spec.ID, payload)
	}
	if err != nil {
		return nil, true, err
	}
	items, _, decErr := decodePluginResolvedItems(raw, spec.ID)
	return items, true, decErr
}

// availableDriveEntriesLocked 返回「我的网盘」侧栏显示的网盘列表：
//   - 已加载的 JS CloudProvider 始终优先展示（带「插件」标记）
//   - 纯净宿主编译模式（-tags purehost）下仅展示已安装的网盘插件，绝不列出内置网盘
func (a *App) availableDriveEntriesLocked() []struct {
	ID       string
	Name     string
	IsPlugin bool
	PluginID string
} {
	type entry struct {
		ID       string
		Name     string
		IsPlugin bool
		PluginID string
	}
	var out []entry
	covered := map[string]bool{}
	if a.plugins != nil {
		for _, spec := range a.plugins.CloudProviders() {
			out = append(out, entry{
				ID:       spec.ID,
				Name:     spec.Name,
				IsPlugin: true,
				PluginID: spec.PluginID,
			})
			for _, al := range canonicalDriveAliases(spec.ID) {
				covered[al] = true
			}
			for _, al := range canonicalDriveAliases(spec.PluginID) {
				covered[al] = true
			}
		}
	}
	if !provider.PureHostBuild {
		for _, k := range AllDriveKinds {
			if !k.SupportsPersonalDrive {
				continue
			}
			if covered[strings.ToLower(k.Key)] {
				continue
			}
			out = append(out, entry{
				ID:       k.Key,
				Name:     k.DisplayName,
				IsPlugin: false,
			})
		}
	}
	res := make([]struct {
		ID       string
		Name     string
		IsPlugin bool
		PluginID string
	}, len(out))
	for i, e := range out {
		res[i].ID = e.ID
		res[i].Name = e.Name
		res[i].IsPlugin = e.IsPlugin
		res[i].PluginID = e.PluginID
	}
	return res
}

func decodePluginResolvedItems(raw json.RawMessage, defaultPlatform string) ([]parser.ResolvedItem, string, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, "", nil
	}
	var obj struct {
		Title string `json:"title"`
		Items []struct {
			ID         string            `json:"id"`
			FileID     string            `json:"fileId"`
			FID        string            `json:"fid"`
			Name       string            `json:"name"`
			FileName   string            `json:"fileName"`
			Size       int64             `json:"size"`
			IsDir      bool              `json:"isDir"`
			Dir        bool              `json:"dir"`
			URL        string            `json:"url"`
			Download   string            `json:"downloadUrl"`
			Platform   string            `json:"platform"`
			Path       string            `json:"path"`
			ModTime    string            `json:"modTime"`
			Headers    map[string]string `json:"headers"`
			FIDToken   string            `json:"fidToken"`
			ShareID    string            `json:"shareId"`
			ShareToken string            `json:"shareToken"`
			UserID     string            `json:"userId"`
		} `json:"items"`
		Files []struct {
			ID         string            `json:"id"`
			FileID     string            `json:"fileId"`
			FID        string            `json:"fid"`
			Name       string            `json:"name"`
			FileName   string            `json:"fileName"`
			Size       int64             `json:"size"`
			IsDir      bool              `json:"isDir"`
			Dir        bool              `json:"dir"`
			URL        string            `json:"url"`
			Download   string            `json:"downloadUrl"`
			Platform   string            `json:"platform"`
			Path       string            `json:"path"`
			ModTime    string            `json:"modTime"`
			Headers    map[string]string `json:"headers"`
			FIDToken   string            `json:"fidToken"`
			ShareID    string            `json:"shareId"`
			ShareToken string            `json:"shareToken"`
			UserID     string            `json:"userId"`
		} `json:"files"`
	}
	if err := json.Unmarshal(raw, &obj); err != nil {
		return nil, "", err
	}
	src := obj.Items
	if len(src) == 0 {
		src = obj.Files
	}
	out := make([]parser.ResolvedItem, 0, len(src))
	for _, it := range src {
		id := strings.TrimSpace(it.ID)
		if id == "" {
			id = strings.TrimSpace(it.FileID)
		}
		if id == "" {
			id = strings.TrimSpace(it.FID)
		}
		name := strings.TrimSpace(it.Name)
		if name == "" {
			name = strings.TrimSpace(it.FileName)
		}
		u := strings.TrimSpace(it.URL)
		if u == "" {
			u = strings.TrimSpace(it.Download)
		}
		plat := strings.TrimSpace(it.Platform)
		if plat == "" {
			plat = defaultPlatform
		}
		out = append(out, parser.ResolvedItem{
			ID:         id,
			Name:       name,
			Size:       it.Size,
			IsDir:      it.IsDir || it.Dir,
			URL:        u,
			Platform:   plat,
			Path:       it.Path,
			ModTime:    it.ModTime,
			Headers:    it.Headers,
			FIDToken:   it.FIDToken,
			ShareID:    it.ShareID,
			ShareToken: it.ShareToken,
			UserID:     it.UserID,
		})
	}
	return out, strings.TrimSpace(obj.Title), nil
}

// resolveShareViaPlugin 使用匹配的 JS CloudProvider 插件执行分享解析（优先于内置解析器）。
// 返回 handled=true 表示已命中对应插件（无论成功还是插件自身报错，都不再悄悄回落内置代码掩盖问题）。
func (a *App) resolveShareViaPlugin(ctx context.Context, rawInput, passcode string) (items []parser.ResolvedItem, pluginLabel string, handled bool, err error) {
	if a.plugins == nil {
		return nil, "", false, nil
	}
	spec := a.plugins.MatchCloudProvider(rawInput)
	if spec == nil || !a.plugins.CloudProviderHasMethod(spec.ID, "resolveShare") {
		return nil, "", false, nil
	}
	_, legacySec, _ := a.accountSecretByAliases(spec.ID)
	sec := a.resolvePluginSecret(spec.PluginID, legacySec)
	payload := map[string]any{
		"url":      rawInput,
		"input":    rawInput,
		"password": strings.TrimSpace(passcode),
		"pwd":      strings.TrimSpace(passcode),
		"cookie":   sec,
		"token":    sec,
		"secret":   sec,
	}
	raw, callErr := a.plugins.CloudResolveShare(ctx, spec.ID, payload)
	if callErr != nil {
		return nil, spec.Name + "（插件）", true, callErr
	}
	items, _, decErr := decodePluginResolvedItems(raw, spec.ID)
	if decErr != nil {
		return nil, spec.Name + "（插件）", true, decErr
	}
	return items, spec.Name + "（插件）", true, nil
}

// resolveDownloadLinkViaPlugin 通过已安装的 JS CloudProvider 插件换取文件直链。
func (a *App) resolveDownloadLinkViaPlugin(ctx context.Context, it parser.ResolvedItem, fallbackSecret string) (string, map[string]string, error) {
	spec, ok := a.findCloudProviderSpec(it.Platform)
	if !ok || !a.plugins.CloudProviderHasMethod(spec.ID, "getDownloadLink") {
		return "", nil, fmt.Errorf("未安装 %s 的网盘插件或插件未实现取链接口", it.Platform)
	}
	sec := a.resolvePluginSecret(spec.PluginID, fallbackSecret)
	payload := map[string]any{
		"id":         it.ID,
		"fileId":     it.ID,
		"fid":        it.ID,
		"name":       it.Name,
		"path":       it.Path,
		"size":       it.Size,
		"fidToken":   it.FIDToken,
		"shareId":    it.ShareID,
		"shareToken": it.ShareToken,
		"userId":     it.UserID,
		"cookie":     sec,
		"token":      sec,
		"secret":     sec,
	}
	raw, err := a.plugins.CloudGetDownloadLink(ctx, spec.ID, payload)
	if err != nil {
		return "", nil, err
	}
	var res struct {
		URL         string            `json:"url"`
		DownloadURL string            `json:"downloadUrl"`
		Headers     map[string]string `json:"headers"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", nil, err
	}
	u := strings.TrimSpace(res.URL)
	if u == "" {
		u = strings.TrimSpace(res.DownloadURL)
	}
	if u == "" {
		return "", nil, fmt.Errorf("插件 %s 未返回有效下载直链", spec.ID)
	}
	return u, res.Headers, nil
}

// listDriveDirViaPlugin 通过已安装的 JS CloudProvider 插件列举个人网盘目录。
func (a *App) listDriveDirViaPlugin(ctx context.Context, drv, fallbackSecret, parentID, keyword string) ([]parser.ResolvedItem, bool, error) {
	spec, ok := a.findCloudProviderSpec(drv)
	if !ok || !a.plugins.CloudProviderHasMethod(spec.ID, "listDir") {
		return nil, false, nil
	}
	sec := a.resolvePluginSecret(spec.PluginID, fallbackSecret)
	payload := map[string]any{
		"dirId":    parentID,
		"parentId": parentID,
		"path":     parentID,
		"keyword":  keyword,
		"cookie":   sec,
		"token":    sec,
		"secret":   sec,
	}
	raw, err := a.plugins.CloudListDir(ctx, spec.ID, payload)
	if err != nil {
		return nil, true, err
	}
	items, _, decErr := decodePluginResolvedItems(raw, spec.ID)
	return items, true, decErr
}

// verifyAccountViaPlugin 通过已安装的 JS CloudProvider 插件验证账号凭证并读取用户信息与容量。
func (a *App) verifyAccountViaPlugin(ctx context.Context, drv, secret string) (nickname string, used int64, total int64, handled bool, err error) {
	spec, ok := a.findCloudProviderSpec(drv)
	if !ok || !a.plugins.CloudProviderHasMethod(spec.ID, "verifyAccount") {
		return "", 0, 0, false, nil
	}
	payload := map[string]any{
		"cookie": strings.TrimSpace(secret),
		"token":  strings.TrimSpace(secret),
		"secret": strings.TrimSpace(secret),
	}
	raw, callErr := a.plugins.CloudVerifyAccount(ctx, spec.ID, payload)
	if callErr != nil {
		return "", 0, 0, true, callErr
	}
	var res struct {
		OK         *bool  `json:"ok"`
		Valid      *bool  `json:"valid"`
		Nickname   string `json:"nickname"`
		UserName   string `json:"username"`
		Name       string `json:"name"`
		UsedBytes  int64  `json:"usedBytes"`
		TotalBytes int64  `json:"totalBytes"`
		Error      string `json:"error"`
		Message    string `json:"message"`
	}
	if err := json.Unmarshal(raw, &res); err != nil {
		return "", 0, 0, true, err
	}
	if (res.OK != nil && !*res.OK) || (res.Valid != nil && !*res.Valid) {
		msg := strings.TrimSpace(res.Error)
		if msg == "" {
			msg = strings.TrimSpace(res.Message)
		}
		if msg == "" {
			msg = "插件校验账号失败，请检查 Cookie / Token 是否有效"
		}
		return "", 0, 0, true, fmt.Errorf("%s", msg)
	}
	nick := strings.TrimSpace(res.Nickname)
	if nick == "" {
		nick = strings.TrimSpace(res.UserName)
	}
	if nick == "" {
		nick = strings.TrimSpace(res.Name)
	}
	if nick == "" {
		nick = spec.Name + "账号"
	}
	return nick, res.UsedBytes, res.TotalBytes, true, nil
}

// fetchQuotaViaPlugin 通过已安装的 JS CloudProvider 插件查询网盘空间配额。
func (a *App) fetchQuotaViaPlugin(ctx context.Context, drv, fallbackSecret string) (*parser.QuotaInfo, bool, error) {
	spec, ok := a.findCloudProviderSpec(drv)
	if !ok || !a.plugins.CloudProviderHasMethod(spec.ID, "fetchQuota") {
		return nil, false, nil
	}
	sec := a.resolvePluginSecret(spec.PluginID, fallbackSecret)
	raw, err := a.plugins.CloudFetchQuota(ctx, spec.ID, map[string]any{
		"cookie": sec,
		"token":  sec,
		"secret": sec,
	})
	if err != nil {
		return nil, true, err
	}
	var q struct {
		UsedBytes  int64 `json:"usedBytes"`
		TotalBytes int64 `json:"totalBytes"`
	}
	if err := json.Unmarshal(raw, &q); err != nil {
		return nil, true, err
	}
	return &parser.QuotaInfo{UsedBytes: q.UsedBytes, TotalBytes: q.TotalBytes}, true, nil
}

// createFolderViaPlugin / renameItemViaPlugin / deleteItemsViaPlugin / moveItemsViaPlugin
func (a *App) createFolderViaPlugin(ctx context.Context, drv, fallbackSecret, parentID, name string) (bool, error) {
	spec, ok := a.findCloudProviderSpec(drv)
	if !ok || !a.plugins.CloudProviderHasMethod(spec.ID, "createFolder") {
		return false, nil
	}
	sec := a.resolvePluginSecret(spec.PluginID, fallbackSecret)
	_, err := a.plugins.CloudCreateFolder(ctx, spec.ID, map[string]any{
		"parentId": parentID,
		"dirId":    parentID,
		"name":     name,
		"cookie":   sec,
		"token":    sec,
		"secret":   sec,
	})
	return true, err
}

func (a *App) renameItemViaPlugin(ctx context.Context, drv, fallbackSecret string, target parser.ResolvedItem, newName string) (bool, error) {
	spec, ok := a.findCloudProviderSpec(drv)
	if !ok || !a.plugins.CloudProviderHasMethod(spec.ID, "renameItem") {
		return false, nil
	}
	sec := a.resolvePluginSecret(spec.PluginID, fallbackSecret)
	_, err := a.plugins.CloudRenameItem(ctx, spec.ID, map[string]any{
		"id":      target.ID,
		"fileId":  target.ID,
		"path":    target.Path,
		"name":    target.Name,
		"newName": newName,
		"cookie":  sec,
		"token":   sec,
		"secret":  sec,
	})
	return true, err
}

func (a *App) deleteItemsViaPlugin(ctx context.Context, drv, fallbackSecret string, targets []parser.ResolvedItem) (bool, error) {
	spec, ok := a.findCloudProviderSpec(drv)
	if !ok || !a.plugins.CloudProviderHasMethod(spec.ID, "deleteItems") {
		return false, nil
	}
	sec := a.resolvePluginSecret(spec.PluginID, fallbackSecret)
	ids := make([]string, 0, len(targets))
	paths := make([]string, 0, len(targets))
	for _, t := range targets {
		if t.ID != "" {
			ids = append(ids, t.ID)
		}
		if t.Path != "" {
			paths = append(paths, t.Path)
		}
	}
	_, err := a.plugins.CloudDeleteItems(ctx, spec.ID, map[string]any{
		"ids":    ids,
		"paths":  paths,
		"cookie": sec,
		"token":  sec,
		"secret": sec,
	})
	return true, err
}

func (a *App) moveItemsViaPlugin(ctx context.Context, drv, fallbackSecret string, targets []parser.ResolvedItem, targetDirID string) (bool, error) {
	spec, ok := a.findCloudProviderSpec(drv)
	if !ok || !a.plugins.CloudProviderHasMethod(spec.ID, "moveItems") {
		return false, nil
	}
	sec := a.resolvePluginSecret(spec.PluginID, fallbackSecret)
	ids := make([]string, 0, len(targets))
	paths := make([]string, 0, len(targets))
	for _, t := range targets {
		if t.ID != "" {
			ids = append(ids, t.ID)
		}
		if t.Path != "" {
			paths = append(paths, t.Path)
		}
	}
	_, err := a.plugins.CloudMoveItems(ctx, spec.ID, map[string]any{
		"ids":         ids,
		"paths":       paths,
		"targetDirId": targetDirID,
		"cookie":      sec,
		"token":       sec,
		"secret":      sec,
	})
	return true, err
}
