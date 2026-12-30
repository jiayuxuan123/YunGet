package uiapp

import (
	"context"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/jiayuxuan123/yunget-mygo/internal/creator"
	"github.com/jiayuxuan123/yunget-mygo/internal/plugin"
)

// ExtensionListRowVM is the zero-noise consumer-facing row model for the main extension list.
// Invariant: NO raw technical IDs (provider.*), NO SHA-256 hashes, and NO raw English capability codes.
type ExtensionListRowVM struct {
	ID          string // internal key only, NEVER rendered in main list text
	DisplayName string
	VersionText string
	SourceBadge string // 官方 / 整合包 / 社区 / 本地
	StatusBadge string // 运行中 / 已停用 / 有更新 / 需关注
	Summary     string // one-line plain Chinese description
	Enabled     bool
	HasUpdate   bool
}

var friendlyPluginNames = map[string]struct {
	name    string
	summary string
}{
	"provider.quark":                   {"夸克网盘", "支持分享解析、目录浏览、上传与高速直链续链"},
	"provider.uc":                      {"UC 网盘", "支持分享解析、目录管理与直链下载"},
	"provider.baidu":                   {"百度网盘", "支持分享解析、目录浏览与转存下载"},
	"provider.aliyun":                  {"阿里云盘", "支持公开分享浏览与高速直链解析"},
	"provider.lanzou":                  {"蓝奏云", "支持分享解析、密码提取与文件管理"},
	"provider.ilanzou":                 {"蓝奏优享", "支持分享解析与多目录文件管理"},
	"provider.xunlei":                  {"迅雷云盘", "支持分享解析、口令与多账号下载"},
	"provider.pan123":                  {"123 云盘", "支持分享解析、目录管理与直链下载"},
	"provider.pan115":                  {"115 网盘", "支持分享解析与网盘目录管理"},
	"provider.mobile139":               {"中国移动云盘", "支持分享解析、口令与文件管理"},
	"provider.tianyi":                  {"天翼云盘", "支持公开分享分页浏览与取链"},
	"provider.weiyun":                  {"腾讯微云", "支持分享目录浏览与下载取链"},
	"provider.wopan":                   {"联通沃盘", "支持分享链接解析与取链"},
	"provider.pikpak":                  {"PikPak", "支持分享链接解析与直链下载"},
	"provider.feijipan":                {"小飞机网盘", "支持分享解析与文件取链"},
	"provider.ctfile":                  {"城通网盘", "支持公开分享分页浏览与取链"},
	"provider.guangya":                 {"光鸭网盘", "支持分享解析、转存与目录管理"},
	"provider.gdrive":                  {"Google Drive", "支持云端文件分享与下载取链"},
	"provider.jianguoyun":              {"坚果云", "支持 WebDAV 目录浏览与下载"},
	"provider.mega":                    {"MEGA", "支持加密分享链接解析与下载"},
	"provider.onedrive":                {"OneDrive", "支持分享解析与目录浏览"},
	"provider.terabox":                 {"TeraBox", "支持分享解析与直链下载"},
	"engine.aria2-bridge":              {"aria2 下载引擎", "通过独立辅助进程连接本机 aria2"},
	"engine.ytdlp-bridge":              {"yt-dlp 视频引擎", "通过独立辅助进程解析音视频站点"},
	"parser.github-mirror-accelerator": {"GitHub 加速解析", "自动选择可达镜像加速开源资源下载"},
	"postprocess.auto-organizer":       {"自动分类整理", "下载完成后按规则归档并支持撤销"},
	"strategy.smart-cloud-tuning":      {"智能并发调优", "按服务特性自动匹配稳定下载参数"},
	"userscript.web-media-helper":      {"网页媒体嗅探", "识别网页音视频并一键转交云取下载"},
	"wasm.filename-sanitizer":          {"文件名清洗与分卷识别", "安全清理非法字符并自动分组分卷包"},
	"wasm.link-fingerprint":            {"链接归一化与指纹", "去除追踪参数并生成稳定去重指纹"},
	"support.official":                 {"官方支持入口", "提供常见反馈与版本说明快捷入口"},
	"parser.example-cloud":             {"示例扩展模板", "用于验证本地扩展加载流程"},
}

func humanSourceBadge(sourceKind, trustLevel string) string {
	switch strings.ToLower(strings.TrimSpace(trustLevel)) {
	case "official":
		return "官方"
	case "verified":
		return "认证"
	}
	switch strings.ToLower(strings.TrimSpace(sourceKind)) {
	case "modpack":
		return "整合包"
	case "local", "editor":
		return "本地"
	case "official":
		return "官方"
	default:
		return "社区"
	}
}

func sanitizeConsumerText(s string) string {
	out := strings.TrimSpace(s)
	for _, tok := range []string{"SHA-256", "sha-256", "provider.", "wasm.", "engine.", "parser.", "strategy.", "postprocess.", "userscript."} {
		if strings.Contains(out, tok) {
			return ""
		}
	}
	return out
}

// BuildExtensionListRow converts an InstalledRecord into a consumer-safe row with zero technical noise.
func BuildExtensionListRow(rec plugin.InstalledRecord, hasUpdate bool, liveName, liveVersion string) ExtensionListRowVM {
	preset, hasPreset := friendlyPluginNames[strings.TrimSpace(rec.ID)]
	displayName := sanitizeConsumerText(rec.Name)
	if displayName == "" || displayName == rec.ID {
		displayName = sanitizeConsumerText(liveName)
	}
	if displayName == "" && hasPreset {
		displayName = preset.name
	}
	if displayName == "" {
		displayName = "自定义扩展"
	}

	ver := strings.TrimSpace(rec.Version)
	if lv := strings.TrimSpace(liveVersion); lv != "" && (ver == "" || rec.SourceKind == "modpack") {
		ver = lv
	}
	verText := ""
	if ver != "" {
		verText = "v" + strings.TrimPrefix(ver, "v")
	}

	status := "已停用"
	switch {
	case hasUpdate:
		status = "有更新"
	case rec.Enabled:
		status = "运行中"
	}

	summary := "点击「详情」查看功能说明与权限设置"
	if hasPreset {
		summary = preset.summary
	} else if rec.SourceKind == "modpack" {
		summary = "随整合包安装的扩展组件"
	} else if rec.SourceKind == "local" {
		summary = "从本地导入的自定义扩展"
	}

	return ExtensionListRowVM{
		ID:          rec.ID,
		DisplayName: displayName,
		VersionText: verText,
		SourceBadge: humanSourceBadge(rec.SourceKind, rec.TrustLevel),
		StatusBadge: status,
		Summary:     summary,
		Enabled:     rec.Enabled,
		HasUpdate:   hasUpdate,
	}
}

// CapabilityLabel translates an internal capability code into plain Chinese and marks high-risk permissions.
type CapabilityLabel struct {
	Key         string
	Title       string
	Description string
	HighRisk    bool
}

func HumanizeCapability(capKey string) CapabilityLabel {
	switch strings.ToLower(strings.TrimSpace(capKey)) {
	case "http", "network":
		return CapabilityLabel{Key: capKey, Title: "网络访问", Description: "仅允许访问已授权域名", HighRisk: false}
	case "storage":
		return CapabilityLabel{Key: capKey, Title: "本地配置", Description: "保存本扩展的独立偏好设置", HighRisk: false}
	case "account":
		return CapabilityLabel{Key: capKey, Title: "账号凭据", Description: "仅访问你指定平台的绑定账号", HighRisk: true}
	case "fs":
		return CapabilityLabel{Key: capKey, Title: "文件读写", Description: "仅限访问已授权的下载或输出目录", HighRisk: true}
	case "webview":
		return CapabilityLabel{Key: capKey, Title: "网页交互", Description: "在受限页面中辅助登录或获取参数", HighRisk: true}
	case "strategy":
		return CapabilityLabel{Key: capKey, Title: "下载策略", Description: "调整连接数与重试等待建议", HighRisk: false}
	case "ui":
		return CapabilityLabel{Key: capKey, Title: "界面面板", Description: "在详情页中展示设置表单", HighRisk: false}
	case "timer":
		return CapabilityLabel{Key: capKey, Title: "定时任务", Description: "按周期刷新目录或检查状态", HighRisk: false}
	case "process":
		return CapabilityLabel{Key: capKey, Title: "辅助进程", Description: "调用已允许的独立下载或解析程序", HighRisk: true}
	default:
		return CapabilityLabel{Key: capKey, Title: "扩展能力", Description: "受宿主最小权限规则约束", HighRisk: false}
	}
}

// UpgradeWarningVM flags newly added permissions or domains during an extension upgrade.
type UpgradeWarningVM struct {
	RequiresConfirmation bool
	AddedCapabilities    []CapabilityLabel
	AddedHosts           []string
	Headline             string
}

func BuildUpgradeDiffWarning(oldCaps, newCaps, oldHosts, newHosts []string) UpgradeWarningVM {
	oldCapSet := map[string]bool{}
	for _, c := range oldCaps {
		oldCapSet[strings.ToLower(strings.TrimSpace(c))] = true
	}
	var addedCaps []CapabilityLabel
	hasHighRisk := false
	for _, c := range newCaps {
		k := strings.ToLower(strings.TrimSpace(c))
		if k == "" || oldCapSet[k] {
			continue
		}
		lbl := HumanizeCapability(k)
		if lbl.HighRisk {
			hasHighRisk = true
		}
		addedCaps = append(addedCaps, lbl)
	}

	oldHostSet := map[string]bool{}
	for _, h := range oldHosts {
		oldHostSet[strings.ToLower(strings.TrimSpace(h))] = true
	}
	var addedHosts []string
	for _, h := range newHosts {
		norm := strings.ToLower(strings.TrimSpace(h))
		if norm != "" && !oldHostSet[norm] {
			addedHosts = append(addedHosts, norm)
		}
	}
	sort.Strings(addedHosts)

	req := hasHighRisk || len(addedHosts) > 0 || len(addedCaps) > 0
	headline := "未新增敏感权限或访问域名"
	if hasHighRisk && len(addedHosts) > 0 {
		headline = "本次更新新增敏感权限与访问域名，请确认后再继续"
	} else if hasHighRisk {
		headline = "本次更新申请更高权限，请确认后再继续"
	} else if len(addedHosts) > 0 {
		headline = "本次更新新增网络访问域名，请确认后再继续"
	} else if len(addedCaps) > 0 {
		headline = "本次更新新增功能权限，请确认"
	}
	return UpgradeWarningVM{
		RequiresConfirmation: req,
		AddedCapabilities:    addedCaps,
		AddedHosts:           addedHosts,
		Headline:             headline,
	}
}

// InstallPreviewVM powers drag-and-drop / local file install confirmation cards.
type InstallPreviewVM struct {
	FileName     string
	FormatLabel  string
	TrustLabel   string
	RiskSummary  string
	AllowInstall bool
	Experimental bool
}

func InspectLocalInstallPreview(path string) InstallPreviewVM {
	base := filepath.Base(strings.TrimSpace(path))
	ext := strings.ToLower(filepath.Ext(base))
	switch ext {
	case ".ygpack":
		return InstallPreviewVM{
			FileName:     base,
			FormatLabel:  "整合包",
			TrustLabel:   "安装前核验签名与内容摘要",
			RiskSummary:  "将预览新增/升级差异，不会包含或上传你的账号密码",
			AllowInstall: true,
		}
	case ".js":
		return InstallPreviewVM{
			FileName:     base,
			FormatLabel:  "脚本扩展",
			TrustLabel:   "运行在隔离脚本沙箱中",
			RiskSummary:  "默认仅开放最小权限，敏感能力需你手动确认开启",
			AllowInstall: true,
		}
	case ".wasm":
		return InstallPreviewVM{
			FileName:     base,
			FormatLabel:  "编译扩展模块",
			TrustLabel:   "运行在线性内存沙箱中",
			RiskSummary:  "无默认网络、文件或账号权限，所有调用受宿主审批",
			AllowInstall: true,
		}
	case ".dll", ".so", ".dylib":
		return InstallPreviewVM{
			FileName:     base,
			FormatLabel:  "实验原生库",
			TrustLabel:   "默认关闭（需手动开启实验开关）",
			RiskSummary:  "原生库与主程序共享进程空间，崩溃可能影响当前任务，必须通过签名校验",
			AllowInstall: false,
			Experimental: true,
		}
	default:
		return InstallPreviewVM{
			FileName:     base,
			FormatLabel:  "未知文件",
			TrustLabel:   "不受支持的安装格式",
			RiskSummary:  "仅支持 .ygpack、.js、.wasm 扩展文件",
			AllowInstall: false,
		}
	}
}

// InstallOpController manages cancellable async install/update progress with rollback support.
type InstallOpController struct {
	mu         sync.Mutex
	active     bool
	stage      string
	logs       []string
	rolledBack bool
	cancelFn   context.CancelFunc
}

type InstallOpSnapshot struct {
	Active     bool
	Stage      string
	Logs       []string
	RolledBack bool
}

func NewInstallOpController() *InstallOpController {
	return &InstallOpController{stage: "空闲"}
}

func (c *InstallOpController) Snapshot() InstallOpSnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	cp := make([]string, len(c.logs))
	copy(cp, c.logs)
	return InstallOpSnapshot{Active: c.active, Stage: c.stage, Logs: cp, RolledBack: c.rolledBack}
}

func (c *InstallOpController) AppendLog(stage, line string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if stage != "" {
		c.stage = stage
	}
	if strings.TrimSpace(line) != "" {
		c.logs = append(c.logs, line)
		if len(c.logs) > 200 {
			c.logs = c.logs[len(c.logs)-200:]
		}
	}
}

func (c *InstallOpController) Run(parent context.Context, fn func(ctx context.Context, log func(stage, line string)) error, rollback func()) error {
	ctx, cancel := context.WithCancel(parent)
	c.mu.Lock()
	c.active = true
	c.stage = "准备中"
	c.logs = nil
	c.rolledBack = false
	c.cancelFn = cancel
	c.mu.Unlock()

	err := fn(ctx, c.AppendLog)
	c.mu.Lock()
	c.active = false
	c.cancelFn = nil
	if ctx.Err() != nil || err != nil {
		if rollback != nil {
			rollback()
			c.rolledBack = true
		}
		if ctx.Err() != nil {
			c.stage = "已取消并还原"
		} else {
			c.stage = "失败并已还原"
		}
	} else {
		c.stage = "已完成"
	}
	c.mu.Unlock()
	return err
}

func (c *InstallOpController) Cancel() {
	c.mu.Lock()
	fn := c.cancelFn
	c.mu.Unlock()
	if fn != nil {
		fn()
	}
}

// ExtensionDetailDrawerVM holds all technical metadata safely isolated inside the detail drawer.
type ExtensionDetailDrawerVM struct {
	TechnicalID string
	SHA256      string
	SourceKind  string
	Version     string
	CanRollback bool
	LastError   string
	Caps        []CapabilityLabel
	Spans       []creator.WaterfallSpan
}

func BuildExtensionDetailDrawer(rec plugin.InstalledRecord, optInCaps []string, canRollback bool, wf *creator.DevToolsWaterfall) ExtensionDetailDrawerVM {
	caps := make([]CapabilityLabel, 0, len(optInCaps))
	for _, k := range optInCaps {
		caps = append(caps, HumanizeCapability(k))
	}
	var spans []creator.WaterfallSpan
	if wf != nil {
		spans = wf.ListByPlugin(rec.ID)
	}
	_ = time.Second
	return ExtensionDetailDrawerVM{
		TechnicalID: rec.ID,
		SHA256:      rec.ScriptSHA256,
		SourceKind:  humanSourceBadge(rec.SourceKind, rec.TrustLevel),
		Version:     rec.Version,
		CanRollback: canRollback,
		Caps:        caps,
		Spans:       spans,
	}
}
