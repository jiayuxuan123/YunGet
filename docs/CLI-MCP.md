# CLI 与 MCP 服务（`yunget-cli`）

云取 3.0 在 Windows 桌面端随包提供 **`yunget-cli.exe`**，既支持在终端直接管理插件、整合包与下载引擎，也内置标准 **stdio JSON-RPC 2.0 MCP Server**，方便 AI IDE 与 Agent 安全调用云取能力。

> **安全默认值**：仅读取或修改元数据的子命令（如 `safe-mode`、`enable`/`disable`/`uninstall`、`modpack inspect`/`export`、`engine list`、`plugin validate`/`scaffold`）**不会**预先执行已安装的第三方 JS 插件脚本。

---

## 一、全局参数与数据目录

```powershell
yunget-cli [--data-dir <dir>] <command> [args...]
```

- `--data-dir <dir>`：指定云取数据目录（也可通过环境变量 `YUNGET_DATA_DIR` 设置）。
- 省略时与桌面端 GUI 保持完全一致的便携模式 / `%APPDATA%\YunGet` 自动探测逻辑。

---

## 二、完整命令参考

### 1. 插件管理（`plugin`）

| 命令 | 说明 |
| --- | --- |
| `yunget-cli plugin list` | 列出已安装与已加载的全部插件及 `CloudProvider` |
| `yunget-cli plugin validate <file.js>` | 在独立隔离沙盒校验语法、ABI v2、权限声明与扩展点 |
| `yunget-cli plugin install <file.js>` | 校验并安装单个本地 JS 插件（按最小声明权限初始化） |
| `yunget-cli plugin enable <id>` | 启用指定插件 |
| `yunget-cli plugin disable <id>` | 停用指定插件 |
| `yunget-cli plugin uninstall <id>` | 卸载指定插件并移除其 Mod 注册记录 |
| `yunget-cli plugin safe-mode on\|off` | 开启或关闭安全模式（开启后禁止加载任何第三方 JS 插件） |
| `yunget-cli plugin verify <provider>` | 使用本机已保存账号调用插件 `verifyAccount` |
| `yunget-cli plugin drive-list <provider> [dirId]` | 调用插件 `listDir` 列举个人网盘目录 |
| `yunget-cli plugin drive-dl <provider> <fileId>` | 调用插件 `getDownloadLink` 获取个人盘文件直链 |
| `yunget-cli plugin resolve <url> [passcode]` | 使用匹配插件的 `resolveShare` 解析分享链接 |
| `yunget-cli plugin test-all` | 全面检查所有已装插件的加载状态、回调矩阵与 RenderIR 面板 |
| `yunget-cli plugin scaffold <kind> <id> <outDir>` | 生成插件工程模板；`<kind>` 支持 `cloudProvider`、`linkParser`、`strategyLayer`、`postProcess`、`webViewScript`、`uiPanel` |

### 2. 整合包管理（`modpack`）

| 命令 | 说明 |
| --- | --- |
| `yunget-cli modpack inspect <file.ygpack>` | 只读校验 `.ygpack` 的 Ed25519 签名、SHA-256 与插件清单 |
| `yunget-cli modpack import <file.ygpack>` | 验签并导入 `.ygpack` 整合包（含声明权限与加载顺序） |
| `yunget-cli modpack export <out.ygpack> <id1,id2\|all>` | 打包指定已装插件为 `.ygpack`（自动剥离全部凭证） |

### 3. 下载引擎管理（`engine`）

| 命令 | 说明 |
| --- | --- |
| `yunget-cli engine list` | 列出 EngineHub 已配置下载引擎及健康状态（自动脱敏 RPC 密钥） |

### 4. MCP 服务（`mcp`）

```powershell
yunget-cli mcp
```

启动标准 **stdio JSON-RPC 2.0** MCP 服务（协议版本 `2024-11-05`），通过 `stdin` 逐行读取 JSON-RPC 请求，向 `stdout` 逐行输出响应。

---

## 三、安全模式与 MCP 开关

1. **MCP 默认关闭**：所有 MCP 工具调用前均会检查 `settings.MCPEnabled`。未开启时直接拒绝并返回提示：
   - 打开方式：云取桌面端 → **「插件与模组 → AI 与 MCP → 启用 MCP」**；
   - 或在受控本地自动化测试环境中显式设置环境变量 `YUNGET_MCP_ALLOW=1`。
2. **安全模式（Safe Mode）**：执行 `yunget-cli plugin safe-mode on` 后，插件运行时不会加载或执行任何第三方脚本，便于故障排查与恢复。
3. **密钥脱敏**：`engine list` 输出会清空 `descriptor.secret`，仅返回 `hasCredential` 布尔标记；`modpack export` 会递归剥离一切敏感键名。

---

## 四、MCP 工具清单（11 项）

| 工具名 | 参数 | 作用 |
| --- | --- | --- |
| `yunget_plugin_list` | 无 | 列出已安装/已加载插件、网盘提供者、UI 面板与安全模式状态 |
| `yunget_plugin_validate` | `script`（必填），`id` | 在独立隔离沙盒校验 ABI v2 插件源码或本地 `.js` 文件 |
| `yunget_plugin_install` | `script`（必填），`id`，`name`，`version` | 沙盒校验通过后安装插件并按最小声明权限启用 |
| `yunget_plugin_toggle` | `id`（必填），`action`（`enable`/`disable`/`uninstall`） | 启用、停用或卸载插件 |
| `yunget_plugin_verify_account` | `provider`（必填） | 调用网盘插件 `verifyAccount` 验证本机已存凭证 |
| `yunget_plugin_list_dir` | `provider`（必填），`dirId` | 列举个人网盘目录 |
| `yunget_plugin_get_download_url` | `provider`（必填），`fileId`（必填） | 获取个人网盘文件直链 |
| `yunget_plugin_resolve_share` | `url`（必填），`passcode` | 解析分享链接 |
| `yunget_modpack_inspect` | `path`（必填） | 验签并预览 `.ygpack` |
| `yunget_modpack_import` | `path`（必填） | 验签并导入 `.ygpack` |
| `yunget_modpack_export` | `outPath`（必填），`pluginIds`（必填） | 导出不含凭证的 `.ygpack` |

---

## 五、AI 客户端配置示例

### Claude Desktop / Cursor / VS Code MCP（`mcp.json`）

```json
{
  "mcpServers": {
    "yunget": {
      "command": "C:\\Users\\<你的用户名>\\AppData\\Local\\Programs\\YunGet\\yunget-cli.exe",
      "args": ["mcp"],
      "env": {}
    }
  }
}
```

便携版用户可显式指定数据目录：

```json
{
  "mcpServers": {
    "yunget": {
      "command": "D:\\Apps\\YunGet\\yunget-cli.exe",
      "args": ["--data-dir", "D:\\Apps\\YunGet\\data", "mcp"]
    }
  }
}
```

---

## 六、22 家官方网盘插件映射表

以下为云取 3.0 官方插件体系的完整 **22 家网盘提供者 ID 映射表**，供 `yunget-cli`、MCP 工具、整合包 `lock.json` 与插件开发统一引用：

| # | 网盘名称 | 官方插件 ID | 说明 |
| --- | --- | --- | --- |
| 1 | 阿里云盘 | `provider.aliyun` | 分享解析、目录浏览、直链与下载 |
| 2 | 百度网盘 | `provider.baidu` | 分享解析、直链与下载 |
| 3 | 夸克网盘 | `provider.quark` | 分享解析、目录浏览、直链与下载 |
| 4 | UC 网盘 | `provider.uc` | 分享解析、目录浏览、直链与下载 |
| 5 | 123 云盘 | `provider.pan123` | 分享解析、目录浏览与下载 |
| 6 | 115 网盘 | `provider.pan115` | 分享解析、目录浏览与下载 |
| 7 | 蓝奏云 | `provider.lanzou` | 公开分享、网页登录解析与下载 |
| 8 | 蓝奏优享 | `provider.ilanzou` | 账号登录解析与下载 |
| 9 | 迅雷网盘 | `provider.xunlei` | 分享解析、直链与临时转存清理 |
| 10 | 天翼云盘 | `provider.tianyi` | 分享解析、分页浏览与下载 |
| 11 | 中国移动云盘 | `provider.c139` | 分享解析、目录浏览与下载 |
| 12 | PikPak | `provider.pikpak` | 分享解析、目录浏览与下载 |
| 13 | 光鸭云盘 | `provider.guangya` | 分享解析与下载 |
| 14 | 小飞机网盘 | `provider.feijipan` | 公开分享、登录解析与下载 |
| 15 | 联通沃盘 | `provider.wopan` | 分享解析与下载 |
| 16 | 腾讯微云 | `provider.weiyun` | 分享解析、分页浏览与下载 |
| 17 | 城通网盘 | `provider.ctfile` | 公开分享、分页浏览与下载 |
| 18 | Google Drive | `provider.gdrive` | 国际网盘分享解析、目录浏览与下载 |
| 19 | OneDrive | `provider.onedrive` | 国际网盘分享解析、目录浏览与下载 |
| 20 | MEGA | `provider.mega` | 国际网盘加密分享解析与下载 |
| 21 | 坚果云 | `provider.jianguoyun` | 分享解析与下载 |
| 22 | TeraBox | `provider.terabox` | 国际网盘分享解析、目录浏览与下载 |

---

## 相关文档

- [整合包规范（`.ygpack`）](MODPACK.md)
- [插件 ABI v2 参考](PLUGIN-API.md)
- [写一个云取插件](PLUGIN-DEV.md)
- [下载引擎与 EngineHub](ENGINES.md)
