# 写一个云取插件（3.0 · ABI v2）

云取 3.0 插件是运行在受控沙箱中的 **JavaScript**：无需编译 APK 或 EXE，写完一个 `.js` 文件即可通过桌面端/移动端或 `yunget-cli` 校验、安装、启用和调试。

完整 API 清单见 [插件 ABI v2 参考](PLUGIN-API.md)，整合包打包见 [整合包规范（`.ygpack`）](MODPACK.md)，终端与 AI IDE 集成见 [CLI 与 MCP 服务](CLI-MCP.md)，安全边界见 [插件安全模型](PLUGIN-SECURITY.md)。

---

## 一、云取 3.0 插件能扩展什么

| 扩展能力 | 注册接口 | 所需显式权限 |
| --- | --- | --- |
| **网盘提供者**（分享解析、目录浏览、账号校验、直链获取、登录与转存） | `plugin.registerCloudProvider` | 默认 `http/crypto/time/log`；读写凭证需 `account` / `secrets` |
| **四层引擎扩展**（`Resolver` / `Request` / `Strategy` / `PostProcess`） | `plugin.registerResolverLayer` 等 | `strategy` |
| **受控 WebView 辅助脚本**（登录页/网页桥接） | `plugin.registerWebViewScript` | `webview` |
| **原生 RenderIR UI 面板**（设置/侧栏/详情页卡片） | `plugin.registerUiPanel` | `ui` |
| **经典链接解析与钩子**（ABI v1 兼容） | `plugin.registerParser` / `registerTaskPreHook` / `registerTaskPostHook` / `onEvent` | 默认权限 |

> **核心原则**：插件不直接经手高速下载字节流；多线程传输、断点续传与校验始终交由 **EngineHub（TurboDL / 同 ABI DLL / aria2 / Gopeed / yt-dlp）** 完成。

---

## 二、用 `yunget-cli` 一键生成脚手架

```powershell
# 生成网盘提供者模板
yunget-cli plugin scaffold cloudProvider provider.demo .\demo-plugin

# 生成原生 YunUI RenderIR 面板模板
yunget-cli plugin scaffold uiPanel ui.demo-panel .\demo-ui
```

支持的 `<kind>` 包括：`cloudProvider`、`linkParser`、`strategyLayer`、`postProcess`、`webViewScript`、`uiPanel`。

---

## 三、最小可运行 ABI v2 网盘插件

```js
// 1) 版本与能力协商：前向兼容 minApi=1 / maxApi=2，按需声明最小权限
const neg = plugin.negotiate({
  minApi: 1,
  maxApi: 2,
  requiredCapabilities: ['http', 'crypto', 'time', 'log'],
  optionalCapabilities: ['account', 'storage']
});

// 2) 元信息（id 与 version 会被市场与签名严格比对）
plugin.defineMeta({
  id: 'provider.demo',
  name: '示例网盘',
  version: '1.0.0',
  author: 'your-name'
});

// 3) 注册网盘提供者
plugin.registerCloudProvider({
  id: 'demo',
  name: '示例网盘',
  matchPatterns: ['*://*.example.com/*'],
  capabilities: ['share', 'drive', 'account'],
  verifyAccount: function () {
    return { ok: true, nickname: 'demo', usedBytes: 0, totalBytes: 0 };
  },
  listDir: function (args) {
    return { items: [] };
  },
  resolveShare: function (args) {
    const res = host.http.get(String(args.url || ''));
    if (!res.ok) return { title: '解析失败', items: [], error: 'HTTP ' + res.status };
    return { title: '示例分享', items: [{ id: 'f1', name: 'sample.bin', size: 0, isDir: false }] };
  },
  getDownloadLink: function (args) {
    return { url: 'https://example.com/' + encodeURIComponent(args.fileId || 'sample.bin'), headers: {} };
  }
});

plugin.onInit(function () {
  host.log.info('provider.demo ready, abiMajor=' + neg.abiMajor);
});
```

---

## 四、使用 `host.http.batch` 与 `host.crypto`

批量并发请求接口元数据（单批上限 16，最大并发 4）：

```js
const responses = host.http.batch([
  { method: 'GET', url: 'https://api.example.com/item/1' },
  { method: 'GET', url: 'https://api.example.com/item/2' }
], 4);
```

ABI v2 原生加解密与编码助手：

```js
const digest = host.crypto.sha256('hello');
const decoded = host.crypto.base64DecodeText('aGVsbG8=');
const encoded = host.crypto.urlEncode('中文 参数');
```

---

## 五、添加原生 YunUI RenderIR 面板

需要声明 `ui` 权限，返回纯数据节点数组（不支持任意 DOM/HTML）：

```js
plugin.requires({ abiMajor: 2, permissions: ['ui', 'time', 'log'] });
plugin.defineMeta({ id: 'ui.demo', name: '示例面板', version: '1.0.0' });

let enabled = true;
plugin.registerUiPanel({
  id: 'ui.demo.panel',
  slot: 'settings',
  title: '示例面板',
  render: function () {
    return [
      { key: 'title', kind: 'heading', props: { text: '示例扩展设置' } },
      { key: 'toggle', kind: 'switch', props: { label: '启用增强', checked: enabled, actionId: 'toggle' } }
    ];
  },
  onAction: function (ev) {
    if (ev && ev.actionId === 'toggle') enabled = !enabled;
    return { enabled };
  }
});
```

---

## 六、本地校验、调试与打包

```powershell
# 1) 在独立沙盒校验语法、ABI v2 与注册项（不改动已装插件）
yunget-cli plugin validate .\provider.demo.js

# 2) 安装到本机云取（仅初始化插件声明的最小权限）
yunget-cli plugin install .\provider.demo.js

# 3) 对全部已装插件跑加载、回调矩阵与 RenderIR 面板体检
yunget-cli plugin test-all

# 4) 调试网盘流程
yunget-cli plugin verify demo
yunget-cli plugin resolve "https://example.com/s/abc"
yunget-cli plugin drive-list demo

# 5) 故障排查时可一键进入安全模式（不加载任何第三方 JS 插件）
yunget-cli plugin safe-mode on
```

---

## 七、Mod 管理器依赖与加载顺序

若插件需要和其他插件协作，可在 Mod 元信息中使用：

- `dependencies`：强依赖（SemVer 范围）。
- `optionalDependencies`：可选依赖（目标缺失不阻塞；若存在且启用则校验版本并排在其后）。
- `loadAfter`：仅控制加载顺序提示，不强制要求对方存在。
- `conflicts`：显式声明互斥插件 ID。

---

## 八、发布与分发

- 单插件签名与提交至官方源仓库：见 [打包与发布](PLUGIN-PUBLISH.md)。
- 多插件整合打包为 `.ygpack`（Ed25519 + SHA-256 锁定、自动剥离凭证）：见 [整合包规范（`.ygpack`）](MODPACK.md)。
- 官方 22 家网盘插件 ID 对照表：见 [CLI 与 MCP 服务](CLI-MCP.md#六22-家官方网盘插件映射表)。
