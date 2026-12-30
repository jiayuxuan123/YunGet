package uiapp

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	ui "github.com/jiayuxuan123/yunget-mygo/internal/mygoui"

	"github.com/jiayuxuan123/yunget-mygo/internal/platform"
	"github.com/jiayuxuan123/yunget-mygo/internal/store"
)

func resolveYunGetCLIPath() string {
	if exe, err := os.Executable(); err == nil && exe != "" {
		cand := filepath.Join(filepath.Dir(exe), "yunget-cli.exe")
		if _, serr := os.Stat(cand); serr == nil {
			return cand
		}
		return cand
	}
	return `C:\Users\你的用户名\AppData\Local\Programs\YunGet\yunget-cli.exe`
}

func buildMCPConfigJSON(cliPath string) string {
	cfg := map[string]any{
		"mcpServers": map[string]any{
			"yunget": map[string]any{
				"command": cliPath,
				"args":    []string{"mcp"},
			},
		},
	}
	b, _ := json.MarshalIndent(cfg, "", "  ")
	return string(b)
}

func buildAIDevPrompt(cliPath string) string {
	return fmt.Sprintf(`你已接入本机 YunGet MCP Server（%s mcp）。
请帮我开发/调试云取 3.0 ABI v2 插件或 .ygpack 整合包：
1. 先调用 yunget_plugin_list 了解当前已安装插件、网盘提供者与 UI 面板；
2. 按 ABI v2 规范（plugin.requires / plugin.defineMeta / plugin.registerCloudProvider / plugin.registerUiPanel）编写单文件 .js；
3. 用 yunget_plugin_validate 校验沙盒与权限声明，再用 yunget_plugin_install 安装；
4. 用 yunget_plugin_verify_account / yunget_plugin_list_dir / yunget_plugin_get_download_url / yunget_plugin_resolve_share 直接验证真实账号与取链结果；
5. 如需打包分享，调用 yunget_modpack_export 导出不含任何账号凭证与 Cookie 的 .ygpack 整合包，并用 yunget_modpack_inspect 校验。`, cliPath)
}

func (a *App) cachedCLIStatusLocked() (string, bool) {
	if a.cachedCLIPath == "" || time.Since(a.cachedCLIAt) > 5*time.Second {
		cliPath := resolveYunGetCLIPath()
		_, err := os.Stat(cliPath)
		a.cachedCLIPath = cliPath
		a.cachedCLIExists = err == nil
		a.cachedCLIAt = time.Now()
	}
	return a.cachedCLIPath, a.cachedCLIExists
}

func (a *App) renderMCPAndDocsPanelLocked(c *ui.Context, p Palette, cfg store.Settings) {
	cliPath, cliExists := a.cachedCLIStatusLocked()
	mcpJSON := buildMCPConfigJSON(cliPath)
	aiPrompt := buildAIDevPrompt(cliPath)

	// 0. AI 创作沙盒（默认关闭 · 零真实账号凭据 · 仅模拟夹具）
	a.renderCreatorSandboxCard(c, p)

	// 1. 本机 Stdio MCP Server 开关与一键接入卡片
	ui.Column(c.Key("mcp-card")).FillWidth().Padding(12).Gap(10).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "本机 Stdio MCP Server（供 AI 助手直接调用）").FontSize(14).Bold().TextColor(p.OnSurface)
				ui.Text(c, "开启后，Claude Desktop / Cursor / Windsurf / Antigravity 等支持 MCP 的 AI 可直接生成、校验、安装、实测插件并打包整合包（绝不暴露原始 Cookie 与密码）。").FontSize(11.5).TextColor(p.OnSurfaceVariant)
			})
			enabled := cfg.MCPEnabled
			if ui.Switch(c.Key("mcp-enable-sw"), &enabled).Label("启用 MCP").Changed() {
				_ = a.store.UpdateSettings(func(s *store.Settings) {
					s.MCPEnabled = enabled
				})
				if enabled {
					a.setToastLocked("已开启本机 MCP 服务，AI 助手现在可通过 yunget-cli.exe mcp 接入")
				} else {
					a.setToastLocked("已关闭本机 MCP 服务，AI 助手调用将被拒绝")
				}
			}
		})

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if cfg.MCPEnabled {
				DesktopPillColors(c, "MCP 已开启", p.PrimaryContainer, p.OnPrimaryContainer)
			} else {
				DesktopPillColors(c, "MCP 未开启（需先打开右侧开关）", p.SurfaceContainerHighest, p.OnSurfaceVariant)
			}
			if cliExists {
				DesktopPillColors(c, "yunget-cli.exe 就绪", p.TertiaryContainer, p.OnTertiaryContainer)
			} else {
				DesktopPillColors(c, "未检测到同目录 yunget-cli.exe", p.ErrorContainer, p.OnErrorContainer)
			}
		})

		ui.Text(c, "CLI 路径："+cliPath).FontSize(11).TextColor(p.OnSurfaceVariant)

		ui.Box(c.Key("mcp-json-box")).FillWidth().Padding(10).Radius(8).Background(p.Surface).Border(1, p.OutlineVariant).Children(func() {
			ui.Text(c, mcpJSON).FontSize(11.5).TextColor(p.OnSurface)
		})

		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			if PrimaryBtn(c.Key("mcp-copy-cfg"), p, "复制 mcp_config.json").Padding(6, 12).Clicked() {
				mygo.Clipboard.WriteText(mcpJSON)
				a.setToastLocked("已复制 MCP 配置 JSON，可直接粘贴到 AI 工具的 mcp_config.json")
			}
			if TonalButton(c.Key("mcp-copy-prompt"), p, "复制给 AI 的开发指令").Padding(6, 12).Clicked() {
				mygo.Clipboard.WriteText(aiPrompt)
				a.setToastLocked("已复制 AI 开发提示词，直接发给 AI 即可让它代写并测试插件")
			}
			if OutlinedBtn(c.Key("mcp-open-dir"), p, "打开程序目录").Padding(6, 10).Clicked() {
				_ = platform.OpenFolder(filepath.Dir(cliPath))
			}
			if OutlinedBtn(c.Key("mcp-open-docs"), p, "GitHub 在线文档").Padding(6, 10).Clicked() {
				_ = platform.OpenURL("https://github.com/jiayuxuan123/YunGet-Plugins/tree/main/docs")
			}
		})
	})

	// 2. 软件内置开发者文档浏览器（无需翻 GitHub，直接查阅与复制）
	ui.Column(c.Key("mcp-docs-card")).FillWidth().Padding(12).Gap(10).Radius(12).Background(p.SurfaceContainerLow).Border(1, p.OutlineVariant).Children(func() {
		ui.Row(c).FillWidth().Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			ui.Text(c, "内置开发与制作文档").FontSize(14).Bold().TextColor(p.OnSurface).Grow(1)
			if OutlinedBtn(c.Key("mcp-doc-copy"), p, "复制当前文档").Padding(4, 10).Clicked() {
				mygo.Clipboard.WriteText(builtinDevDocContent(a.mcpDocTab))
				a.setToastLocked("已复制当前文档内容到剪贴板")
			}
		})
		ui.Row(c).FillWidth().Gap(6).Wrap().Children(func() {
			if FilterChip(c.Key("mcp-doc-0"), p, "插件开发指南 (ABI v2)", a.mcpDocTab == 0).Clicked() {
				a.mcpDocTab = 0
			}
			if FilterChip(c.Key("mcp-doc-1"), p, "整合包规范 (.ygpack)", a.mcpDocTab == 1).Clicked() {
				a.mcpDocTab = 1
			}
			if FilterChip(c.Key("mcp-doc-2"), p, "CLI 与 MCP 工具清单", a.mcpDocTab == 2).Clicked() {
				a.mcpDocTab = 2
			}
		})
		ui.Box(c.Key(fmt.Sprintf("mcp-doc-body-%d", a.mcpDocTab))).FillWidth().Padding(10).Radius(8).Background(p.Surface).Border(1, p.OutlineVariant).Children(func() {
			ui.Text(c, builtinDevDocContent(a.mcpDocTab)).FontSize(12).TextColor(p.OnSurface)
		})
	})
}

func builtinDevDocContent(tab int) string {
	switch tab {
	case 1:
		return strings.TrimSpace(`# 云取 3.0 整合包 (.ygpack) 制作与分发规范

1. 结构标准（标准 ZIP 压缩包）：
   - manifest.json：整合包元信息（id、name、version、author、trustTier、platforms、keyId、signature）
   - lock.json：锁定清单（每个插件的 id、name、version、entryFile、sha256、platforms、capabilities）
   - plugins/<id>.js：所有锁定的插件脚本文件

2. 安全与隐私铁律：
   - 导出整合包时宿主会自动剥离全部网盘 Cookie、Token、密钥与个人历史，绝不打包任何隐私凭证；
   - 导入前会校验 lock.json 的 Ed25519 签名（官方包必填）与每个脚本的 SHA-256，校验失败立即中止；
   - 导入前自动备份旧状态，任何时候点「回滚上次导入」均可完整恢复。

3. 跨端智能子集：
   - Windows 专属插件（如 engine.aria2-bridge / engine.ytdlp-bridge）在 platforms 中声明 ["windows"]；
   - 安卓端导入同一份官方全量整合包时会自动跳过仅限电脑端项，一键装齐全部 22 家官方网盘与手机端增强插件。

4. 制作方式：
   - 图形界面：在「插件与模组 → 整合包 → 制作与导出整合包」勾选插件一键导出；
   - 命令行：yunget-cli.exe modpack export out.ygpack all
   - 官方签名脚本：python YunGet-Plugins/tools/build_modpack.py --key official.key --out pack.ygpack`)
	case 2:
		return strings.TrimSpace(`# yunget-cli 命令行与 Stdio MCP Server 速查

1. 常用 CLI 命令：
   - yunget-cli.exe plugin list                   查看已安装插件与授权状态
   - yunget-cli.exe plugin test-all               检查全部 22 家官方网盘插件方法覆盖与登录状态
   - yunget-cli.exe plugin scaffold provider provider.demo ./demo   生成插件工程模板
   - yunget-cli.exe plugin validate ./demo.js     沙盒加载与 ABI v2 校验
   - yunget-cli.exe plugin install ./demo.js      安装到本地插件库
   - yunget-cli.exe plugin verify <drive>         实测网盘账号校验
   - yunget-cli.exe plugin drive-list <drive> [dirId]  实测网盘目录列举
   - yunget-cli.exe plugin drive-dl <drive> <fileId>   实测网盘个人文件直链
   - yunget-cli.exe plugin resolve <shareUrl> [pwd]    实测分享链接解析
   - yunget-cli.exe modpack inspect/import/export      整合包验签预览、导入与导出

2. MCP Server 内置 11 项工具（yunget-cli.exe mcp）：
   - yunget_plugin_list / yunget_plugin_validate / yunget_plugin_install / yunget_plugin_toggle
   - yunget_plugin_verify_account / yunget_plugin_list_dir / yunget_plugin_get_download_url
   - yunget_plugin_resolve_share
   - yunget_modpack_inspect / yunget_modpack_import / yunget_modpack_export

3. 接入方式：
   打开上方「启用 MCP」开关，点击「复制 mcp_config.json」粘贴至支持 MCP 的 AI 客户端即可。`)
	default:
		return strings.TrimSpace(`# 云取 3.0 跨端插件开发指南 (ABI v2)

一份纯 JS 插件同时运行于 Windows（Go/moejs）与 Android（QuickJS），零原生编译门槛。

1. 必备头部声明：
   plugin.requires({ abiMajor: 2, permissions: ['http', 'crypto', 'log', 'time', 'account', 'ui'] });
   plugin.defineMeta({ id: 'provider.demo', name: '示例网盘', version: '1.0.0', author: '你的名字' });

2. 最小权限模型：
   - 默认仅授予：http、crypto、log、time；
   - 高敏感扩展权限（account / storage / ui / strategy / webview / fs / timer）必须声明并由用户逐插件授权。

3. 网盘插件核心接口（plugin.registerCloudProvider）：
   - 必填：id、name、matchPatterns、resolveShare(args)、getDownloadLink(args)
   - 个人网盘完整能力：verifyAccount、fetchQuota、listDir、createFolder、renameItem、moveItems、deleteItems
   - 登录支持：loginSpec（cookie / webLogin / qr / sms）+ startQrLogin / pollQrLogin / sendSmsCode / verifySmsLogin

4. 原生设置面板（YunUI 0.7.0 RenderIR，零 WebView）：
   plugin.registerUiPanel({
     id: 'config', slot: 'settings', title: '插件选项',
     render: () => [
       { key: 'h1', kind: 'heading', props: { text: '插件选项' } },
       { key: 'sw1', kind: 'switch', props: { fieldId: 'enabled', label: '启用功能', checked: state.enabled } }
     ],
     onAction: (ev) => { /* 读取 ev.actionId / ev.fieldId 与 ev.checked / ev.value */ }
   });

5. 调试与发布：
   可在「制作插件」页直接选模板、载入本地 .js 沙盒运行并导出完整工程，或开启 MCP 让 AI 直接帮你写完并实测！`)
	}
}
