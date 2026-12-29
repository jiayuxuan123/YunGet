# 插件安全模型（3.0 · ABI v2）

这一页说明云取 3.0 的插件机制**实际提供了哪些边界**、**不承诺什么**。诚实划清边界比宣称「绝对安全」更重要。

相关阅读：[插件 ABI v2 参考](PLUGIN-API.md)、[整合包规范（`.ygpack`）](MODPACK.md)、[CLI 与 MCP 服务](CLI-MCP.md)。

---

## 一、核心原则

插件仍是运行在受控 JS 沙箱中的第三方代码。我们通过 **最小权限按需授权、账号保险库隔离、签名与哈希校验、Mod 熔断与安全模式** 来限制影响面；但签名只证明「内容未篡改、来自哪把钥匙」，**不证明代码一定无害**。

---

## 二、信任四级

| 等级 | 判定条件 | 界面策略 |
| --- | --- | --- |
| `official` | 来自官方源，且签名密钥与客户端内置官方公钥匹配 | 实心「官方」徽标 |
| `verified` | 已知开发者签名且本地验签通过 | 「已验证」徽标 |
| `community` | 用户主动添加/导入的社区源或整合包 | 「社区」提示，逐项展示申请权限 |
| `untrusted` | 无签名或公钥不可核验（如手动导入本地脚本） | 醒目警示，安装前必须人工确认 |

- 用户为源设置的信任等级只允许向**更保守**方向覆盖索引自称等级。
- 无论哪个信任等级，市场安装和 `.ygpack` 导入都严格执行 **SHA-256 + Ed25519** 校验（未签名本地导入除外，会明确标为未验证）。

---

## 三、最小权限与 13 项能力隔离

```text
实际授予 = 脚本声明 ∩ 宿主上限 ∩ 用户已确认
```

- **默认授予（最小集合）**：`http`、`crypto`、`log`、`time`。
- **需显式授权的敏感能力**：`timer`、`account`、`secrets`、`storage`、`ui`、`webview`、`strategy`、`fs`、`env`。
- 脚本**不能在运行时自我提权**；每次 `host.*` 调用都会重新校验该插件的分项授权掩码。
- `host.log` 被撤销时静默丢弃（避免日志故障打断下载）；其余能力未授权时直接抛出 `error.code === "permission"`。

### `host.account` 与 `host.secrets` 强隔离

- 每个插件只能读写**自身 `pluginId` 命名空间**下的账号元数据与密文凭证。
- Windows 端存入基于 `.master.key` 派生的 `accounts_isolated` 加密库；Android 端由 Android Keystore AES-256-GCM 保护。
- 插件无法枚举或读取其他插件的 Cookie、Token 或宿主全局敏感设置。

---

## 四、沙箱、网络与文件边界

| 边界 | 实际机制 |
| --- | --- |
| 文件系统 | 单插件独立沙箱目录；拒绝路径穿越（`..`）、绝对路径与非规范文件名；`.ygpack` 额外限制单条 8 MiB / 总量 64 MiB / 条目 512 |
| 网络出站 | 仅允许 HTTP(S)；跨 origin 自动剥离 `Authorization`、`Cookie`、`Referer`、`Origin`；重定向逐跳校验（最多 5 跳）；`http.batch` 单批 ≤ 16、并发 ≤ 4 |
| UI 面板 | `registerUiPanel` 仅接受纯数据 **YunUI RenderIR** 节点数组，无 WebView DOM 注入 |
| 凭证导出保护 | `.ygpack` 导出递归剥离 `cookie`/`token`/`secret`/`password`/`auth`/`credential`/`session`/`apikey`/`privatekey` 等字段 |
| `engine list` 脱敏 | `yunget-cli engine list` 自动清空 RPC `secret`，仅返回 `hasCredential` |

---

## 五、CLI / MCP 与 Mod 管理器安全门禁

1. **元数据命令不执行脚本**：`safe-mode`、`enable`/`disable`/`uninstall`、`modpack inspect`/`export`、`engine list`、`plugin validate`/`scaffold` 不会加载或运行任何已装 JS 插件。
2. **MCP 默认关闭**：`yunget-cli mcp` 在执行任何工具前均检查 `MCPEnabled` 开关（或在受控测试中显式设置 `YUNGET_MCP_ALLOW=1`）。
3. **安全模式（Safe Mode）**：执行 `yunget-cli plugin safe-mode on` 或在客户端开关启用后，完全跳过加载第三方 JS 插件，用于快速定位启动或崩溃问题。
4. **崩溃熔断（Quarantine）**：插件连续崩溃达到 `2` 次会自动被 Mod 管理器隔离标记为 `quarantined: true`，不再自动加载。

---

## 六、明确不做的承诺

1. **不是操作系统容器/进程隔离**：已获 `http` 权限的插件理论上仍可将用户主动传入的链接发送给它访问的 HTTP(S) 服务端。
2. **签名 ≠ 行为审计**：Ed25519 签名只证明脚本未被篡改且来自对应私钥持有者，不保证无 bug 或无恶意逻辑。
3. **私钥泄露不可撤销历史签名**：发现密钥泄露时必须吊销 `keyId`、更换公钥并公告，严重时通过客户端更新拉黑旧 `keyId`。
4. **第三方自建源无官方审核**：安装前请自行查看权限清单与源码。

---

## 七、发现恶意插件怎么处理

1. 在客户端或运行 `yunget-cli plugin disable <id>` / `uninstall <id>` 立即停用卸载（紧急情况先开 `safe-mode on`）。
2. 在官方仓库提交 Issue，附上插件 ID、版本、来源与脱敏日志。
3. 若涉及官方密钥风险，维护者会立即从索引移除并轮换 `keyId`。
