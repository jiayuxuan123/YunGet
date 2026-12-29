# 下载引擎与 EngineHub（3.0）

云取 3.0 在 Android 与 Windows 双端默认运行同一套 **TurboDL {{引擎版本}} C++20 原生统一引擎**（`libturbodl_engine.so` / `turbodl_engine.dll`）。Windows 端进一步引入 **EngineHub 统一引擎替换中心**，将 TurboDL、同 ABI 外部 DLL、aria2、Gopeed 与 yt-dlp 统一抽象到相同的任务状态、进度、暂停/恢复、错误码与诊断接口下。

---

## 一、EngineHub 支持的引擎类型

| 引擎 | `kind` 标识 | 平台 | 实现方式 | 说明 |
| --- | --- | --- | --- | --- |
| **TurboDL 原生引擎（默认）** | `builtin-turbodl` | Android / Windows | C++20 统一原生内核（TurboCore v2） | 默认内置，覆盖 HTTP/1.1/2/3、FTP/SFTP、HLS/DASH 与 BT/磁力 |
| **同 ABI 外部 DLL** | `same-abi-dll` | Windows | 热加载兼容 C-ABI 的 `turbodl_engine.dll` | 支持可选 SHA-256 校验，便于灰度升级或自定义构建替换 |
| **aria2（JSON-RPC）** | `aria2-jsonrpc` | Windows | 连接本机/受控 aria2 JSON-RPC 端点 | 适合重度 aria2 用户复用既有配置 |
| **Gopeed** | `gopeed-rest` / gomobile | Windows / Android | Windows 连接 Gopeed REST；Android 可选导入 `libgojni.so` | 按需启用，作为备用下载内核 |
| **yt-dlp** | `ytdlp-cli` | Windows | 调用外部 `yt-dlp` 可执行文件 | 支持 `formatPreset` 格式预设，面向视频站点下载 |

> **安全边界**：外部引擎 RPC 密钥（`secret`）仅保存在本地，在 `yunget-cli engine list` 输出与 `.ygpack` 整合包导出时均会被强制脱敏/剥离。

---

## 二、统一接口与任务映射

EngineHub 直接实现 `turbodl.Engine` 接口，应用程序与 UI 无需关心底层是哪家引擎：

- **全局唯一任务句柄**：双向映射宿主任务 ID 与 `(engineID, backendTaskID)`，确保多引擎并存时暂停、恢复、取消、查询状态不会串号。
- **活跃任务保护**：移除某个外部引擎时检查是否仍有活跃任务，避免运行中任务句柄丢失。
- **事件缓冲**：对溢出事件进行缓存，确保任务完成/失败等终态事件不丢失。
- **自动故障转移（可选）**：支持通过 `autoFailover` 控制新任务在默认引擎不可用时的回退策略。
- **统一错误码（`UnifiedError`）**：

| 错误码 | 含义 |
| --- | --- |
| `NETWORK` | 网络连接、超时或传输中断 |
| `HTTP_403` | 拒绝访问或直链鉴权失效（触发换链逻辑） |
| `HTTP_404` | 资源不存在 |
| `HTTP_429` | 请求过于频繁（触发冷却与并发退避） |
| `DISK_FULL` | 磁盘空间不足 |
| `ENGINE_UNAVAILABLE` | 外部引擎未启动、RPC 不可达或 DLL 加载失败 |
| `UNKNOWN` | 其他未归类错误 |

---

## 三、TurboDL 原生引擎核心特性

Android 四大架构（`arm64-v8a`、`armeabi-v7a`、`x86_64`、`x86`）与 Windows x64 共享同一份 TurboDL {{引擎版本}} 原生核心：

- **TurboCore v2 极速传输与低内存模型**：零分配异步写盘通道、Slab 复用缓冲与分层连接内存预算，高并发仍保持低常驻内存，消除合并等待。
- **零屏障 `.tdj` 断点续传**：持续记录已落盘分片状态，暂停、强杀进程或重启后快速恢复。
- **多协议原生承载**：HTTP/1.1/2/3 (QUIC)、FTP/SFTP、HLS/DASH（含 AES-128 解密）、BT/磁力与 Metalink。
- **自适应并发与背压收敛**：慢启动与吞吐自适应独立可配；遇到 429/503 平滑降级并逐步恢复。
- **完整性校验与局部修复**：支持总大小核验与 SHA-256 校验，带可信摘要时支持坏块精准重下。

---

## 四、四层插件扩展与 EngineHub 的协作

在 3.0 / ABI v2 架构下，下载任务会依次经过插件的四层扩展管线，再交给 EngineHub 执行实际字节传输：

1. **`Resolver` 层**（`plugin.registerResolverLayer`）：识别分享链接或自定义协议，产出候选下载源。
2. **`Request` 层**（`plugin.registerRequestLayer`）：改写请求头、注入签名、补充 Cookie 或 Referer。
3. **`Strategy` 层**（`plugin.registerStrategyLayer`）：按域名、网络状态或风控响应动态决定并发数、退避或引擎选择。
4. **`PostProcess` 层**（`plugin.registerPostProcessLayer`）：任务完成后执行校验、归档提示或临时转存清理。

---

## 五、分网盘安全并发策略

为避免全局高线程数在限流严格的网盘上触发 403/412/429/503，双端默认启用分网盘安全并发上限：

- 百度网盘默认 4；迅雷 / 阿里云盘 / PikPak / 城通默认 8；115 / UC 默认 16（115 自动遵守 URL 中的 `c=<N>`）；夸克 / 123 / 139 / 蓝奏等默认 32；直链与 GitHub 不额外封顶。
- 可在设置页「分网盘并发策略」中按网盘单独调整、设为「跟随全局」或关闭封顶。

---

## 六、查看引擎状态与 Android 可选 Gopeed

### Windows 端命令行诊断

```powershell
yunget-cli engine list
```

输出各已配置引擎的 `descriptor`、`hasCredential`、`active`、`healthy`、`activeTasks` 与 `lastError`。

### Android 端管理可选 Gopeed 内核

在「设置 → 下载引擎」中可查看内置 TurboDL 版本，并按需导入或移除 Gopeed 内核（来自 `CYQawa/yunx_gopeed_build`，按本机 ABI 匹配 `libgopeed-<abi>.aar`，存于 `filesDir/gopeed/lib/libgojni.so`，不监听 TCP 端口）。切换后需重启应用对后续新建任务生效。

---

## 相关文档

- [插件 ABI v2 参考](PLUGIN-API.md)
- [CLI 与 MCP 服务](CLI-MCP.md)
- [插件安全模型](PLUGIN-SECURITY.md)
