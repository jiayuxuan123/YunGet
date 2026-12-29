# 整合包规范（`.ygpack`）

云取 3.0 使用标准 ZIP 格式的 **`.ygpack` 整合包**分发一组插件/模组与非敏感配置，支持跨端（Android / Windows）校验、预览、按平台筛选导入、事务化安装与失败回滚。

---

## 一、目录结构

一个合法的 `.ygpack` 文件为标准 ZIP 压缩包，内部结构如下：

```text
my-pack.ygpack
├── manifest.json            # 包元信息、目标平台、去敏配置、信任等级与 Ed25519 签名
├── lock.json                # 锁定清单（每项插件的精确版本、入口路径、平台、权限与 SHA-256）
└── plugins/
    ├── provider.quark.js
    └── provider.aliyun.js
```

### 安全边界与解包上限

宿主解包时强制执行以下保护（防止 Zip Slip 与 Zip Bomb）：

| 限制项 | 上限 |
| --- | --- |
| 单个条目解压体积 | **8 MiB** |
| 整合包总解压体积 | **64 MiB** |
| ZIP 条目总数 | **512** |
| 路径校验 | 拒绝 `..`、前导 `/` 或 `\` |

---

## 二、`manifest.json` 格式

```json
{
  "schemaVersion": 1,
  "id": "pack.official-cloud-22",
  "name": "官方 22 家网盘整合包",
  "version": "3.0.0",
  "author": "YunGet",
  "description": "包含官方维护的 22 家主流网盘解析插件（不包含任何账号凭证）。",
  "trustTier": "official",
  "createdAt": "2026-12-29T00:00:00Z",
  "platforms": ["windows", "android"],
  "settings": {},
  "keyId": "official-2026",
  "signature": "<Base64 Ed25519 签名>"
}
```

| 字段 | 必填 | 说明 |
| --- | --- | --- |
| `schemaVersion` | 是 | 固定为 `1` |
| `id` | 是 | 整合包唯一标识 |
| `name` | 是 | 展示名称 |
| `version` | 是 | 整合包版本号 |
| `author` | 是 | 发布者名称 |
| `description` | 否 | 整合包说明 |
| `trustTier` | 是 | `official` / `verified` / `community` / `untrusted` |
| `createdAt` | 是 | RFC 3339 UTC 创建时间 |
| `platforms` | 是 | 适用平台数组，如 `["windows", "android"]` |
| `settings` | 否 | 可选非敏感默认配置（导出时自动递归剥离凭证字段） |
| `keyId` | 签名时必填 | 用于定位公钥的密钥标识 |
| `signature` | 签名时必填 | 对 **`lock.json` 原始字节** 执行 Ed25519 签名后的 Base64 字符串 |

---

## 三、`lock.json` 格式

```json
{
  "lockVersion": 1,
  "packId": "pack.official-cloud-22",
  "packVersion": "3.0.0",
  "entries": [
    {
      "id": "provider.quark",
      "name": "夸克网盘",
      "version": "3.0.0",
      "entryFile": "plugins/provider.quark.js",
      "sha256": "<64 位小写十六进制 SHA-256>",
      "platforms": ["windows", "android"],
      "capabilities": ["http", "crypto", "time", "log", "account"]
    }
  ]
}
```

---

## 四、Ed25519 + SHA-256 双重验签链路

1. **ZIP 结构与体积检查**：拒绝路径穿越、条目超限或解压炸弹。
2. **元数据校验**：确认 `manifest.json` 与 `lock.json` 均存在且 JSON 合法，核对 `packId` / `packVersion` 一致性。
3. **Ed25519 签名校验**：使用对应 `keyId` 的公钥验证 `manifest.signature` 是否覆盖 `lock.json` 的**原始字节**（不做重格式化或行尾转换）。
4. **逐项 SHA-256 校验**：对 `lock.entries` 中每个 `entryFile` 计算原始字节 SHA-256，必须与 `entry.sha256` 完全一致。
5. **平台兼容性过滤**：根据当前设备（`windows` 或 `android`）划分 `compatibleIds` 与 `skippedIds`。

> 任意一条哈希不一致或签名校验失败都会直接中止预览/导入，不会写入磁盘。

---

## 五、四级信任层级

| 层级 | 值 | 含义 | 界面策略 |
| --- | --- | --- | --- |
| 官方 | `official` | 来自官方源，且签名密钥与客户端内置官方公钥匹配 | 显示「官方」徽标 |
| 已验证 | `verified` | 由已知开发者签名且验签通过 | 显示「已验证」徽标 |
| 社区 | `community` | 用户主动导入的社区整合包（可能带自签密钥或未匹配官方公钥） | 显示「社区」提示，逐项列出声明权限 |
| 未验证 | `untrusted` | 无签名或公钥不可核验 | 醒目风险警告，安装前必须人工确认 |

---

## 六、凭证自动剥离规则

导出整合包时，`StripSensitiveSettings` 会递归扫描并**无条件移除**键名（忽略大小写）包含以下任一子串的字段：

```text
cookie, token, secret, password, passwd, auth,
credential, session, apikey, api_key, privatekey, private_key
```

因此通过云取导出并分享的 `.ygpack` 不会携带任何网盘 Cookie、OAuth Token、RPC 密钥或账号密码。

---

## 七、事务安装与失败回滚

导入整合包时采用原子替换与回滚机制：

1. **预校验阶段**：先完成整包验签、SHA-256 核验与权限确认；在用户确认前不改动本地插件目录。
2. **临时写入与备份**：为每个将被更新的插件保留原文件与元信息快照，将新脚本写入临时文件并核验完整性。
3. **注册与依赖排序**：写入插件仓库后同步更新 Mod 管理器（启用状态、依赖与 `loadAfter` 顺序）。
4. **失败回滚**：若安装中途任一步失败（磁盘错误、校验异常或元数据写入失败），自动恢复已变更的插件文件与 Mod 状态，避免留下半装损坏状态。

---

## 八、导入、导出与打包

### 使用 `yunget-cli`（推荐，客户端内置）

```powershell
# 1) 只读检查并验证签名与 SHA-256（不修改任何文件）
yunget-cli modpack inspect .\official-cloud.ygpack

# 2) 验签并导入整合包（自动初始化各插件声明权限与加载顺序）
yunget-cli modpack import .\official-cloud.ygpack

# 3) 将指定已装插件导出为无凭证整合包（也可填 all）
yunget-cli modpack export .\my-backup.ygpack provider.quark,provider.aliyun
```

### 使用 `build_modpack.py` 自动化构建

在维护官方或自建插件源仓库时，可通过配套打包脚本 `build_modpack.py`（基于上述 `manifest.json` + `lock.json` 规范）从插件源码目录批量生成带 SHA-256 锁定的 `.ygpack`，并使用发布私钥对 `lock.json` 原始字节执行 Ed25519 签名：

```bash
python scripts/build_modpack.py \
  --id pack.official-cloud-22 \
  --version 3.0.0 \
  --plugins-dir ./plugins \
  --key-id official-2026 \
  --signing-key /path/to/private-ed25519.pem \
  --out ./packs/official-cloud-22.ygpack
```

> 请勿将私钥提交至代码仓库；发布后应将对应 `.pub` 公钥与 SHA-256 指纹提交至插件源 `keys/` 目录，并可通过国内镜像 `/plugins-mirror/packs/<name>.ygpack` 分发（客户端始终在本地强制验签）。

---

## 相关文档

- [CLI 与 MCP 服务](CLI-MCP.md)
- [插件 ABI v2 参考](PLUGIN-API.md)
- [插件安全模型](PLUGIN-SECURITY.md)
- [打包与发布](PLUGIN-PUBLISH.md)
