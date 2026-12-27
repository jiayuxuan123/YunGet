# YunGet 自定义 UI 指南（基于 YunUI 0.7.0 · Spec v2）

YunGet（Android 与 Windows 桌面端）内置 **YunUI 专业工作室** 与跨端 **Spec v2** 主题/布局引擎：
- **双端可视化专业工作室**：16 语义色彩角色精调、按主色 4 风格一键派生浅/深色板、实时 WCAG 对比度检测与一键校正、Undo/Redo、实时联动预览舞台；
- **真实全局可控性**：支持实时调节全局卡片圆角、按钮圆角、描边粗细、卡片质感（柔和/描边/扁平/色调）、进度条形态（波浪/直线/分段）、导航栏风格（胶囊/指示条/极简）、字号与间距密度；
- **可视化首页/工作台搭建器**：无需手写 JSON 即可增删排序自定义卡片、快捷按钮组、指标键值、进度条与分割线，且 Android 与 Windows 导出/导入同一份 v2 JSON（同时 100% 向后兼容 v1 JSON 与 `yunui-tokens.json`）。

---

## 一、打开 YunUI 专业工作室

- **Android**：`设置 → 主题与外观 → 打开 YunUI 专业工作室`
- **Windows**：`设置 → 外观与通知 → 打开 YunUI 专业工作室`（或快捷键 `Ctrl+K` 搜索「工作室」）
- 任意一端在工作室「代码」页点击 **「导出 JSON」**，即可直接粘贴到另一端完整复刻色彩、形体质感与首页工作台布局。

---

## 二、YunUI Theme Spec v2 结构

支持三种输入格式：
1. **Spec v2 完整对象**（推荐，含 `version: 2`、`palettes`、`style`、`homeLayout`）；
2. **Spec v1 单主题对象**（仅 `id` / `name` / `palettes`）；
3. **完整 `yunui-tokens.json`**（包含 `themes` 数组，客户端自动读取 `themes[0]`）。

```json
{
  "version": 2,
  "id": "my-custom-theme",
  "name": "我的自定义主题",
  "description": "一句话说明风格特点",
  "palettes": {
    "light": {
      "canvas": "#f6f8fc",
      "surface": "#eef2f8",
      "surfaceRaised": "#ffffff",
      "surfaceSubtle": "#e5eaf3",
      "ink": "#141c2e",
      "inkSecondary": "#46536b",
      "inkMuted": "#57657d",
      "border": "#dfe5ef",
      "borderStrong": "#cbd4e2",
      "accent": "#2d65a7",
      "accentHover": "#23548e",
      "accentSoft": "#eaf1fa",
      "onAccent": "#ffffff",
      "secondary": "#2d65a7",
      "ok": "#1f6f47",
      "warn": "#8f6000",
      "risk": "#b3261e",
      "riskSoft": "#faeeee"
    },
    "dark": {
      "canvas": "#111620",
      "surface": "#141c2e",
      "surfaceRaised": "#191e29",
      "surfaceSubtle": "#293243",
      "ink": "#f0f0f2",
      "inkSecondary": "#a6a6ae",
      "inkMuted": "#a1acc1",
      "border": "#30394b",
      "borderStrong": "#435067",
      "accent": "#78a6e3",
      "accentHover": "#95bcea",
      "accentSoft": "#1d2735",
      "onAccent": "#0d1522",
      "secondary": "#78a6e3",
      "ok": "#5ab47e",
      "warn": "#d3a24c",
      "risk": "#e0726b",
      "riskSoft": "#2a1a19"
    }
  },
  "style": {
    "cardRadius": 16,
    "buttonRadius": 12,
    "borderWidth": 0.75,
    "cardStyle": "elevated",
    "progressStyle": "wave",
    "navStyle": "pill",
    "fontScale": 1.0,
    "spacingScale": 0.95
  },
  "homeLayout": []
}
```

#### `style` 形体与质感字段速查

| 字段 | 取值范围 | 作用 |
| --- | --- | --- |
| `cardRadius` | `0` – `28` | 全局卡片与容器圆角（dp / px） |
| `buttonRadius` | `0` – `24` | 全局按钮、输入框与芯片圆角 |
| `borderWidth` | `0` – `2.0` | 卡片与控件描边线宽 |
| `cardStyle` | `elevated` / `outlined` / `flat` / `tonal` | 卡片质感（柔和抬升 / 锐利描边 / 极简扁平 / 色调分层） |
| `progressStyle` | `wave` / `linear` / `segmented` | 下载任务进度条形态（波浪流光 / 经典直线 / 分段刻度） |
| `navStyle` | `pill` / `indicator` / `minimal` | 导航高亮形态（胶囊 / 指示条 / 极简纯色） |
| `fontScale` | `0.85` – `1.15` | 全局字号缩放比例 |
| `spacingScale` | `0.80` – `1.20` | 全局间距与密度缩放比例 |

#### 字段速查表（均使用 `#RRGGBB` 十六进制色值，省略项自动回退默认皮肤）

| 字段 | 作用 | 对比度建议 |
| --- | --- | --- |
| `canvas` | 页面最底层背景画布 | 与 `ink` 对比度 ≥ 7:1 |
| `surface` | 次级容器 / 侧栏 / 分段控件底色 | 与 `canvas` 保持轻微明度差 |
| `surfaceRaised` | 卡片 / 弹窗主体底色 | 浅色常用 `#ffffff`，深色略亮于 `canvas` |
| `surfaceSubtle` | 按钮次级背景 / 悬停态底色 | 与 `ink` 清晰可读 |
| `ink` | 主正文与标题文字色 | 浅色深墨、深色浅灰白 |
| `inkSecondary` | 副标题与辅助说明文字 | 与底色对比度 ≥ 4.5:1 |
| `border` / `borderStrong` | 常规发丝边框 / 强调控件描边 | 克制低对比，不抢正文 |
| `accent` / `accentHover` | 主强调色（主按钮、选中态、开关、进度条） | 与 `onAccent` 对比度 ≥ 4.5:1 |
| `accentSoft` | 浅强调容器底色（如导航高亮胶囊） | 柔和不刺眼 |
| `onAccent` | 主强调色上的前景文字/图标 | 浅色主题常用 `#ffffff`，深色高亮主色常用深墨 |
| `secondary` | 次强调色 | 可与 `accent` 同色或配辅色 |
| `ok` / `warn` / `risk` / `riskSoft` | 成功 / 警告 / 错误语义色 | 避免把主强调色 `accent` 与错误红混用 |

### 3. 内置官方主题 ID
可通过配置或 RenderIR 动作 `switch_theme:<ID>` 快速切换以下内置主题：
- `yunget-3`：YunUI 蓝（默认）
- `yunget-neutral`：极净中性
- `yunget-blue`：云取 2.x 官网蓝
- `rune-obsidian`：Rune 曜石
- `editorial-ink`：墨白编辑
- `yunget-paper`：导视暖纸绿
- `custom`：当前导入的用户自定义主题 JSON

---

## 二、自定义主页布局（Android · YunUI RenderIR JSON）

### 1. 入口位置
`设置 → 主题与外观 → 开放自定义 UI（YunUI 0.7.0）→ 首页显示自定义 YunUI RenderIR 卡片 / 编辑 RenderIR JSON`

开启后，解析主页顶部会通过 `yunui-compose-release.aar` 的 `YunGenUISurface` 以 **100% 原生 Jetpack Compose** 渲染你编写的布局树（无 WebView，不执行任意 JS 代码，未知节点自动隔离回退，不会导致应用崩溃）。

### 2. 节点规范

根节点为 **JSON 数组**，每个节点结构如下：

```json
{
  "key": "同级唯一的稳定字符串键",
  "kind": "小写节点类型名",
  "props": { },
  "children": [ ]
}
```

> **注意**：同一 `children` 数组内每个节点的 `key` 必须唯一；类型字段名为 `kind`（不是 `type`）。

### 3. 支持的全部 `kind` 组件清单

| `kind` | 说明 | 常用 `props` | 支持 `children` |
| --- | --- | --- | --- |
| `card` / `box` / `callout` | 圆角卡片容器 | `title` 或 `label`（可选卡片标题） | 是 |
| `col` / `column` | 纵向堆叠容器 | 无 | 是 |
| `row` / `grid` | 自动换行横向排布（FlowRow） | 无 | 是 |
| `title` / `heading` | 区块标题 | `text` 或 `label` | 否 |
| `text` | 正文/说明文本 | `text` 或 `label` | 否 |
| `kv` / `item` | 键值信息行 | `label`、`value`、`detail` | 否 |
| `button` | 操作按钮（48dp 无障碍触控高度） | `label`（按钮文案）、`actionId`（触发动作） | 否 |
| `switch` / `toggle` | 开关行 | `label`、`checked`（布尔）、`fieldId` | 否 |
| `field` | 单行文本输入框 | `label`、`value`、`fieldId` | 否 |
| `slider` | 数值滑块 | `label`、`min`、`max`、`value`、`fieldId` | 否 |
| `progress` / `meter` | 进度条 | `label`、`value`（0~1）或 `numValue`（0~100） | 否 |
| `chart` / `spark` | 原生折线图 | `data` 或 `series`（数值数组，如 `[12, 28, 45, 39]`） | 否 |
| `rule` | 水平分割线 | 无 | 否 |

### 4. YunGet 已开放的按钮 `actionId` 白名单

为保证安全边界，自定义 RenderIR 按钮只能调用以下已授权的应用内动作：

| `actionId` | 执行动作 |
| --- | --- |
| `paste_resolve` | 读取剪贴板链接并立即开始解析 |
| `open_downloads` | 跳转到「下载管理」页 |
| `open_drive` | 跳转到「我的网盘」页 |
| `open_accounts` | 打开「账号管理（网盘 + 视频/社区 Cookie + GitHub Token）」 |
| `open_bookmarks` | 打开「链接收藏」页 |
| `open_theme` | 打开「主题与外观」页 |
| `open_settings` | 跳转到「设置」页 |
| `toggle_dark` | 一键在浅色 / 深色模式之间切换 |
| `switch_theme:<主题ID>` | 一键切换到指定 YunUI 主题（例如 `switch_theme:rune-obsidian`、`switch_theme:yunget-3`） |

### 5. 可直接复制使用的 RenderIR 完整示例

```json
[
  {
    "key": "my-hub",
    "kind": "card",
    "props": { "title": "我的云取工作台" },
    "children": [
      {
        "key": "my-hub-tip",
        "kind": "text",
        "props": { "text": "常用高频入口一键直达" }
      },
      {
        "key": "my-hub-row",
        "kind": "row",
        "children": [
          { "key": "btn-paste", "kind": "button", "props": { "label": "剪贴板解析", "actionId": "paste_resolve" } },
          { "key": "btn-dl", "kind": "button", "props": { "label": "下载列表", "actionId": "open_downloads" } },
          { "key": "btn-acc", "kind": "button", "props": { "label": "账号管理", "actionId": "open_accounts" } },
          { "key": "btn-dark", "kind": "button", "props": { "label": "切换明暗", "actionId": "toggle_dark" } }
        ]
      }
    ]
  }
]
```

---

## 三、如何用 YunUI Studio 制作并验证

1. 在电脑浏览器打开 **YunUI Studio (`YunUI.html`)**，可视化调色或通过「语义大纲」编写布局；
2. 导出主题 JSON 或使用 `@yunget/yunui/pure` 的 `outlineToRenderIR` 生成 RenderIR JSON；
3. 将 JSON 复制到 Android 或 Windows 端云取的自定义 UI 弹窗中，点击 **「校验并应用」** 即可实时生效；若不满意可随时一键切回内置官方皮肤。
