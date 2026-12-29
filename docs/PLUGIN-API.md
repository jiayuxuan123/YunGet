# 插件 ABI v2 参考（云取 3.0）

这一页是云取 3.0 插件脚本可用的 **ABI v2 正式规范**，覆盖 `plugin.negotiate`、13 项最小权限模型、`host.account` / `host.secrets` 隔离、`host.http.batch`、扩展 `host.crypto`、四层引擎扩展、`registerCloudProvider`、`registerWebViewScript`、`registerUiPanel`（YunUI RenderIR）以及 Mod 管理器字段。

想从零写第一个插件，看 [写一个云取插件](PLUGIN-DEV.md)。整合包格式见 [整合包规范（`.ygpack`）](MODPACK.md)。CLI/MCP 调试见 [CLI 与 MCP 服务](CLI-MCP.md)。安全边界见 [插件安全模型](PLUGIN-SECURITY.md)。

---

## 一、运行边界与全局对象

脚本世界里仅暴露两个全局对象：

- **`plugin`** —— 注册面：版本协商、权限声明、元信息与各类扩展点注册。
- **`host`** —— 能力面：请求宿主执行受权限约束的操作。

底层由三个宿主绑定原语驱动，**跨边界数据为封闭 JSON 值域**，失败通过标准信封返回并由 `plugin.*` / `host.*` 转为带 `error.code` 与 `error.hostPath` 的 `Error`：

```text
__turbodlCall(path, payloadJson)      -> envelopeJson
__turbodlRegister(kind, cbId, opts)   -> envelopeJson
__turbodlLog(level, text)             -> void
```

> 仍保持向后兼容：未调用 `plugin.negotiate()` 的存量 ABI v1 脚本（`abiMajor: 1`）在云取 3.0 上按兼容模式继续加载。

---

## 二、ABI 版本与能力协商（`plugin.negotiate`）

| 常量 | 值 | 说明 |
| --- | --- | --- |
| `ABI_MAJOR` | `2` | 云取 3.0 当前主版本（兼容 `minApi: 1`） |
| 默认授予集合 | `http, crypto, log, time` | 最小权限默认，其余能力须显式声明并获用户授权 |

### `plugin.negotiate(spec)`

建议在插件顶层首先调用 `plugin.negotiate()` 进行前向/后向兼容握手：

```js
const negotiated = plugin.negotiate({
  minApi: 1,
  maxApi: 2,
  requiredCapabilities: ['http', 'crypto', 'time', 'log'],
  optionalCapabilities: ['account', 'storage', 'ui']
});
// 返回：{ abiMajor: 2, granted: ['http','crypto','time','log', ...], missingOptional: ['ui'] }
```

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `minApi` | number | 插件支持的最低 ABI 主版本（默认 `1`） |
| `maxApi` | number | 插件支持的最高 ABI 主版本（默认等于宿主 `abiMajor`） |
| `requiredCapabilities` | string[] | 必需能力；缺失或未授权直接抛 `unsupported` / `permission` |
| `optionalCapabilities` | string[] | 可选能力；未授权时不失败，列入返回值的 `missingOptional` |

---

## 三、`plugin`（注册面）

### 基础属性与元信息

- `plugin.id` / `plugin.sourceUri` / `plugin.manifest`：宿主注入的只读信息（脚本不能伪造自身 `id`）。
- `plugin.defineMeta({ id, name, version, author?, apiMajor? })`：声明展示与市场校验用元信息（市场会逐字核对签名脚本中的 `id` 与 `version`）。
- `plugin.requires({ permissions, abiMajor })`：声明所需权限数组（或逗号分隔字符串）与目标 ABI 主版本。

### `plugin.registerCloudProvider(spec)`

注册完整网盘提供者（需在 3.0 云取驱动网盘解析、目录浏览、账号验证、转存与登录流程时使用）：

```js
plugin.registerCloudProvider({
  id: 'demo',
  name: '示例网盘',
  icon: '',
  matchPatterns: ['*://*.example.com/*'],
  capabilities: ['share', 'drive', 'account'],
  loginSpec: { type: 'cookie' },
  priority: 200,
  verifyAccount: (args) => ({ ok: true, nickname: 'demo', usedBytes: 0, totalBytes: 0 }),
  fetchQuota: (args) => ({ usedBytes: 0, totalBytes: 0 }),
  listDir: (args) => ({ items: [] }),
  searchFiles: (args) => ({ items: [] }),
  resolveShare: (args) => ({ title: '示例分享', items: [] }),
  getDownloadLink: (args) => ({ url: 'https://example.com/file.bin', headers: {} }),
  onRefreshDownloadLink: (args) => ({ url: 'https://example.com/file.bin', headers: {} }),
  cleanupTemp: (args) => ({ ok: true })
});
```

完整可选回调清单：

| 分类 | 回调名 |
| --- | --- |
| 账号与配额 | `verifyAccount`、`refreshToken`、`fetchQuota` |
| 登录流程 | `startQrLogin`、`pollQrLogin`、`sendSmsCode`、`verifySmsLogin` |
| 目录与搜索 | `listDir`、`searchFiles` |
| 分享与转存 | `resolveShare`、`saveShare`、`cleanupTemp` |
| 直链与刷新 | `getDownloadLink`（别名 `getDownloadUrl`）、`onRefreshDownloadLink` |
| 文件管理 | `createFolder`、`renameItem`、`moveItems`、`deleteItems` |

### 四层引擎扩展管线

需显式授予 `strategy` 权限（`registerPostProcessLayer` 同样受权限检查保护）：

| 注册函数 | 回调方法名（任选其一） | 职责 |
| --- | --- | --- |
| `plugin.registerResolverLayer(impl)` | `resolve` / `evaluate` / `fn` | 自定义链接识别与下载源解析层 |
| `plugin.registerRequestLayer(impl)` | `prepare` / `evaluate` / `fn` | 请求头注入、签名计算与跳转改写层 |
| `plugin.registerStrategyLayer(impl)` | `evaluate` / `decide` / `fn` | 并发数、退避、重试与引擎调度策略层 |
| `plugin.registerPostProcessLayer(impl)` | `process` / `evaluate` / `fn` | 任务完成后的校验、提示与临时转存清理层 |

### 经典 ABI v1 兼容注册点

- `plugin.registerParser({ priority?, parse })`
- `plugin.registerTaskPreHook({ priority?, beforeSubmit })`
- `plugin.registerTaskPostHook({ priority?, afterFinish })`
- `plugin.registerFileHandler({ priority?, match?, handle })`
- `plugin.onEvent(fn)`（订阅 `Created` / `StateChanged` / `Progress` / `Completed` / `Failed` / `Metadata`）
- `plugin.onInit(fn)` / `plugin.onDestroy(fn)`（各最多注册一次）

### `plugin.registerWebViewScript(spec)`

注册受控 WebView 注入脚本（需显式授予 `webview` 权限）：

```js
plugin.registerWebViewScript({
  id: 'demo.login-helper',
  matches: ['https://*.example.com/*'],
  runAt: 'document_idle',
  script: '/* 受控辅助脚本 */',
  priority: 200,
  onBridgeMessage: function (payload) {
    return { ok: true };
  }
});
```

### `plugin.registerUiPanel(spec)`（YunUI RenderIR）

注册声明式原生 UI 面板（需显式授予 `ui` 权限，返回 **YunUI RenderIR** 节点数组，无 WebView、不执行任意 DOM 脚本）：

```js
plugin.registerUiPanel({
  id: 'demo.panel',
  slot: 'settings',
  title: '示例面板',
  priority: 200,
  render: function () {
    return [
      { key: 'h1', kind: 'heading', props: { text: '示例面板' } },
      { key: 'sw1', kind: 'switch', props: { label: '启用选项', checked: true, actionId: 'toggle' } }
    ];
  },
  onAction: function (ev) {
    return { ok: true, actionId: ev && ev.actionId };
  }
});
```

> 支持的 RenderIR 组件与主题规范详见 [自定义 UI 与主题](CUSTOM_UI.md)。

---

## 四、`host`（能力面）

### `host.capabilities()`

返回宿主当前对本插件生效的能力快照 `{ abiMajor, available, granted }`。

### `host.http`（需 `http`）

- `host.http.request(options)`：单次 HTTP(S) 请求（返回 `{ ok, status, statusText, headers, url, redirects, body/bodyBase64, bytes }`）。跨 origin 自动剥离敏感头；逐跳校验重定向协议（最多 5 跳）。
- `host.http.get(url, headers?)`：`GET` 快捷封装。
- `host.http.batch(requests, maxConcurrency?)`：批量并发请求：
  - 单批最多 **16** 个请求（超出抛 `limit`）；
  - 最大并发数 **4**（自动钳位到 `1..4`）；
  - 返回与输入顺序对应的结果数组。

### `host.cookie`

- `host.cookie.get(domain)`
- `host.cookie.set(domain, name, value)`
- `host.cookie.remove(domain, name)`
- `host.cookie.clear(domain?)`

### `host.crypto`（需 `crypto`）

| 类别 | 方法 |
| --- | --- |
| 摘要 / HMAC | `md5(data)`、`sha256(data)`、`hmacSha256(key, data)`、`digest(algo, data)`、`hmac(algo, key, data)` |
| 随机数 | `randomBytes(length)`（`1..512`） |
| 编码 / 解码 | `hexEncode`、`hexDecode`、`base64Encode`、`base64Decode`、`base64DecodeText`、`utf8Encode`、`utf8Decode`、`urlEncode`、`urlDecode` |
| 对称加解密 | `aesGcmEncrypt(keyB64, ivB64, plainB64, aadB64)`、`aesGcmDecrypt(...)`、`aesCbcEncrypt(keyB64, ivB64, plainB64)`、`aesCbcDecrypt(...)` |

> ABI v2 已补充 `base64DecodeText`、`utf8Encode`/`utf8Decode`、`urlEncode`/`urlDecode` 以及 AES-GCM / AES-CBC 原语，无需在 JS 中手写纯脚本加解密。

### `host.account` 与 `host.secrets` 隔离（需 `account` 或 `secrets`）

每个插件只能访问**自己 `pluginId` 命名空间**下的隔离加密保险库（Windows 使用 `.master.key` 派生的 `accounts_isolated` 密文库，Android 使用 Keystore 加密存储），**绝对无法读取其他插件或宿主全局账号凭证**：

- `host.account.list()`：列出当前插件已保存的账号元数据（不含明文密钥）。
- `host.account.getActive()`：获取当前活跃账号 `{ id, meta }`。
- `host.account.getSecret(accountId, key)`：按需读取当前插件所属账号的指定密钥字段。
- `host.account.saveAccount(accountId, meta, secrets)`：保存或更新账号元数据与密文凭证。
- `host.account.removeAccount(accountId)`：移除指定账号及其密钥。

### `host.storage`（需 `storage`）

- `get(key)`、`set(key, value)`、`remove(key)`、`keys()`（key ≤ 64 字符，单值 ≤ 256 KiB，插件总配额 ≤ 4 MiB）。

### `host.time`（需 `time`）

- `now()`、`iso(millis?)`、`sleep(millis)`（上限 `5000` ms）。

### `host.env`（需 `env`）

- `get(name)`、`has(name)`、`platform`、`hostVersion`（仅限宿主白名单字段，不会泄漏系统敏感环境变量）。

### `host.log`（需 `log`）

- `info`、`warn`、`error`、`debug`（单条 ≤ 8 Ki 字符；未授予时静默丢弃而不抛出异常）。

### `host.setTimeout` / `host.setInterval` / `host.clearTimeout`（需 `timer`）

- 定时器由宿主持有，卸载时统一取消（延迟上限 24 小时）。

---

## 五、13 项最小权限清单

授予公式：**`实际授予 = 脚本声明 ∩ 宿主上限 ∩ 用户已确认`**。

| 权限 | 默认授予 | 覆盖范围 |
| --- | --- | --- |
| `http` | ✅ 默认 | `host.http.request` / `get` / `batch` |
| `crypto` | ✅ 默认 | `host.crypto.*` |
| `log` | ✅ 默认 | `host.log.*`（撤权时静默丢弃） |
| `time` | ✅ 默认 | `host.time.*` |
| `timer` | ❌ 按需显式授权 | 宿主持有定时器 |
| `account` | ❌ 按需显式授权 | `host.account.*` 隔离账号保险库 |
| `secrets` | ❌ 按需显式授权 | 与 `account` 对应的密钥隔离访问权限 |
| `storage` | ❌ 按需显式授权 | 插件独立 KV 存储（≤ 4 MiB） |
| `ui` | ❌ 按需显式授权 | `plugin.registerUiPanel` RenderIR 面板 |
| `webview` | ❌ 按需显式授权 | `plugin.registerWebViewScript` 受控脚本注入 |
| `strategy` | ❌ 按需显式授权 | 四层引擎扩展管线（`Resolver` / `Request` / `Strategy` / `PostProcess`） |
| `fs` | ❌ 按需显式授权 | 受限插件沙箱文件读写 |
| `env` | ❌ 按需显式授权 | 白名单环境字段（`platform` / `hostVersion`） |

---

## 六、Mod 管理器元数据字段

安装到云取 3.0 的插件同步纳入 Mod 管理器调度（`mod_manager.json`）：

| 字段 | 类型 | 说明 |
| --- | --- | --- |
| `dependencies` | `Record<string, string>` | 强依赖（SemVer 范围，如 `>=1.0.0`、`^2.0.0`）；缺失时给出诊断提示 |
| `optionalDependencies` | `Record<string, string>` | **可选依赖**：缺失不阻塞加载；若已安装且启用则校验版本并保证加载顺序 |
| `loadAfter` | `string[]` | **加载顺序提示**：若目标 Mod 已安装，本 Mod 排在其后加载 |
| `conflicts` | `string[]` | 互斥插件 ID 列表 |
| `safeMode` | boolean（全局开关） | 安全模式开启后禁止加载任何第三方 JS 插件 |

> 连续崩溃达到阈值（默认 `2` 次）时触发熔断隔离（`quarantined: true`），避免问题插件反复拖垮启动。

---

## 七、错误码表

| `error.code` | 含义 |
| --- | --- |
| `validation` | 参数类型、范围或格式错误 |
| `permission` | 能力未授予、越权访问或非法 URL scheme |
| `limit` | 超出请求体、响应体、`http.batch`（16 项）、存储或定时器上限 |
| `not_found` | 目标资源不存在 |
| `gone` | 实例正在停止或已释放 |
| `unsupported` | ABI 主版本不兼容或未知能力/扩展点 |
| `network` | 网络请求失败 |
| `timeout` | 执行或调用预算超时 |
| `interrupted` | 被宿主中断 |
| `internal` | 宿主内部错误 |
| `plugin` | 插件脚本自身抛出的异常 |

---

## 相关文档

- [写一个云取插件](PLUGIN-DEV.md)
- [插件安全模型](PLUGIN-SECURITY.md)
- [整合包规范（`.ygpack`）](MODPACK.md)
- [CLI 与 MCP 服务](CLI-MCP.md)
- [下载引擎与 EngineHub](ENGINES.md)
