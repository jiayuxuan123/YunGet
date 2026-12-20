# YunGet（云取）

> 开源跨平台网盘分享链接解析与本地高速下载客户端，支持 **Android 7.0+** 与 **Windows 10/11 x64**。粘贴分享链接，即可浏览目录并由本机直连下载，底层下载核心统一集成自研的 [TurboDL](https://github.com/jiayuxuan123/TurboDL) C++20 原生引擎，遵循 **GNU AGPL-3.0** 协议开源。

当前版本 **2.8.15**（Android versionCode 125），内置 **TurboDL 0.6.3** 共享 C++20 原生内核（Windows x64 与 Android 四架构逐字节一致）。2.8.15 对设置页进行了收敛整理，新增全新「关于云取」与更新内容弹窗、赞助与求星标、大版本迁移准备与低打扰更新控制，并落地 YunUI 统一设计令牌及小飞机 / WebDAV / 迅雷 / Windows 内核修复。历史发行说明见[官网更新日志](https://yunget.yunl.us.ci/changelog/)与 [GitHub Releases](https://github.com/jiayuxuan123/YunGet/releases)。

- **官网**：[yunget.yunl.us.ci](https://yunget.yunl.us.ci/)（边缘加速下载、使用说明、常见问题、隐私与条款）
- **云取社区**：[community.yunget.yunl.us.ci](https://community.yunget.yunl.us.ci/)（公告、讨论与问题反馈）
- **GitHub Releases**：[github.com/jiayuxuan123/YunGet/releases](https://github.com/jiayuxuan123/YunGet/releases)
- **文档**：[使用说明](docs/GUIDE.md) · [常见问题](docs/FAQ.md) · [下载引擎](docs/ENGINES.md) · [从源码构建](docs/BUILD.md) · [隐私说明](docs/PRIVACY.md) · [使用条款](docs/TERMS.md) · [插件开发](docs/PLUGIN-DEV.md) · [插件 ABI 参考](docs/PLUGIN-API.md) · [插件发布](docs/PLUGIN-PUBLISH.md) · [插件安全模型](docs/PLUGIN-SECURITY.md)

---

## 近期版本摘要

- **2.8.15**：内置 **TurboDL 0.6.3** 共享 C++20 原生内核；设置页收敛整理，上线全新「关于云取」与更新内容弹窗、赞助与求星标、大版本迁移准备与低打扰更新控制；统一 YunUI 设计令牌；集中修复小飞机、WebDAV、迅雷及 Windows 内核相关问题。
- **2.8.14**：围绕失败恢复重构双端体验——新增失败原因分类与步骤定位、原位换链保留断点、限流重试倒计时与取消等待、按原账号重登自动恢复与撤权止损、以及导出前脱敏诊断预览；共享内核彻底拆离「慢启动」与「吞吐自适应」并严格遵守动态分片上限。
- **2.8.13**：双端视觉升级与网盘兼容修复，焕新桌面端与 Android 界面细节，完善 139 网盘回收站清理并修复迅雷 400 等高频问题。

完整历史发布记录见[官网更新日志](https://yunget.yunl.us.ci/changelog/)与 [GitHub Releases](https://github.com/jiayuxuan123/YunGet/releases)。

## 支持平台（17 个主流网盘）

> **不建议使用百度网盘**，其风控较激进，可能导致账号受限，请谨慎使用。

| 网盘平台 | 登录方式 | 主要能力 |
|---|---|---|
| 夸克网盘 | 网页登录 | 解析、浏览目录、取直链、下载 |
| UC 网盘 | 网页登录 | 解析、浏览目录、取直链、下载 |
| 迅雷网盘 | 账号密码 / 短信 | 解析、取直链、任务完成后自动清理临时转存 |
| 百度网盘 | 网页登录 | 解析、取直链（**不推荐**） |
| 阿里云盘 | 网页登录 | 解析、浏览目录、取直链、下载 |
| 123 云盘 | 网页登录 | 解析、浏览目录、下载 |
| 139 网盘（和彩云） | 网页登录 | 解析、浏览目录、下载 |
| 115 网盘 | 应用内登录页 | 解析、浏览目录、下载 |
| 天翼云盘 | 网页登录 | 解析、分页浏览目录、下载 |
| 腾讯微云 | 网页登录 | 解析、分页浏览目录、下载 |
| 联通沃盘 | 网页登录 | 解析、下载 |
| PikPak | 网页 / 账号登录 | 解析、下载 |
| 小飞机盘 | 网页登录 / 公开分享 | 解析、下载 |
| 城通网盘 | 公开分享 / 账号登录 | 解析、分页浏览目录、下载 |
| 光鸭云盘 | 应用内登录页 | 解析、下载 |
| 蓝奏云 | 公开分享 / 网页登录 | 解析、下载 |
| 蓝奏云优享版 | 账号密码 | 解析、下载 |

此外同样支持普通 HTTP/HTTPS 直链、HLS/DASH 媒体流、BT/磁力链接与 GitHub 仓库文件。网盘接口基于协议研究整理，官方调整策略时可能出现临时失效，以实际运行结果为准。

## 核心能力

- **纯本地直连，多账号与加密备份**：分享解析、账号登录态与文件下载均由设备直连网盘，支持**多账号切换**；Android 端凭证使用 Keystore AES-256-GCM 加密，Windows 端采用本机密文保护，支持口令加密导出 `.yunget` 备份及 **WebDAV 加密备份**同步。
- **双端统一原生下载引擎与安全分盘并发**：Android（arm64-v8a / armeabi-v7a / x86_64 / x86）与 Windows x64 共享同一份 **TurboDL 0.6.3** C++20 原生内核（逐字节一致），按偏移直接写入目标文件、消除 99% 合并等待，支持**安全分盘并发**、慢启动与吞吐自适应解耦、动态分片上限约束、断点快速校验与 SHA-256 完整性核验，并覆盖 HTTP/1.1/2/3、FTP/SFTP、HLS/DASH、BT/磁力。Android 端同时保留可选 Gopeed 内核。详见 [下载引擎](docs/ENGINES.md)。
- **YunUI 统一视觉与跨端协同**：双端采用 **YunUI 统一视觉令牌**，提供一致的层级、色彩与交互体验；支持**局域网手机推送**链接与任务；Windows 原生桌面端支持多任务高速下载、批量解析与自更新，搭配「云取链接助手（Manifest V3）」浏览器扩展可拦截网页下载并嗅探 HLS/DASH 音视频直链（仅与本机 `127.0.0.1` 通信）。
- **离线常见问题、社区与低打扰更新**：内置**离线常见问题**与**云取社区**入口，支持大版本迁移准备、失败诊断脱敏预览与低打扰更新控制。
- **受限权限 JavaScript 插件**：支持通过官方插件源或本地脚本扩展新站点解析，采用六道校验链与四级来源信任标识，底层下载与文件系统权限始终由宿主隔离。详见 [插件安全模型](docs/PLUGIN-SECURITY.md)。

## 正式发行包

每个正式 Release 提供 7 个核心已校验附件，并附带增量差分更新文件：

| 附件 | 适用平台与说明 |
|---|---|
| `app-universal-release.apk` | Android 通用包（内置全部 4 种 ABI，推荐不确定架构的用户首选） |
| `app-arm64-v8a-release.apk` | Android 64 位 ARM 手机（绝大多数现代机型，体积更小） |
| `app-armeabi-v7a-release.apk` | Android 32 位 ARM 设备 |
| `app-x86_64-release.apk` | Android x86_64 平板、模拟器或 Chromebook |
| `YunGet-2.8.15-x64-Setup.exe` | Windows 10/11 x64 标准安装版（覆盖升级保留数据） |
| `YunGet-2.8.15-windows-x64-portable.zip` | Windows 10/11 x64 免安装便携版 |
| `YunGet-Link-Helper-Extension.zip` | 配套 Chrome/Edge 浏览器链接助手扩展（Manifest V3） |

**增量差分更新**：正式发行版同步提供双端 `.ygdp` 差分补丁与 `delta-manifest.json` 校验清单，应用内检测更新可按需执行增量升级，并在安装前强制校验包名、版本、签名与 SHA-256。完整大小与校验值见[官网下载页](https://yunget.yunl.us.ci/download/)与 GitHub Release 页面。

## 技术栈

- **Android 端**：Kotlin、Jetpack Compose + Material 3、Room（凭证字段 Keystore AES-256-GCM 加密）、OkHttp、KSP、TurboDL 原生引擎（JNI）、可选 Gopeed 内核。
- **Windows 端**：Go、MyGo 原生桌面 UI、TurboDL 原生引擎（`turbodl_engine.dll`）、NSIS 安装打包、Manifest V3 浏览器扩展。
- **社区与统计服务**：Cloudflare Workers、D1、Workers Analytics Engine、Cloudflare Access。

## 从源码构建与测试

构建依赖与完整步骤（含本地 Maven 准备、Android 签名与 Windows 打包脚本）见 [从源码构建](docs/BUILD.md)。

- Android 单元测试（纯 JVM）：`./gradlew :app:testReleaseUnitTest :core:test`
- Windows 单元测试：`cd yunget-mygo && go test ./...`
- 社区服务检查与测试：`cd community && npm run check && npm test`

## 免责声明与开源协议

- 本项目仅供个人学习与技术交流，请勿用于商业用途。下载内容的版权归原作者及相关权利人所有，请遵守当地法律法规与相关平台服务条款。
- 本项目基于 **GNU AGPL-3.0** 协议开源，详见根目录 [LICENSE](LICENSE) 与 [NOTICE](NOTICE)。

## 致谢

- [TurboDL](https://github.com/jiayuxuan123/TurboDL)
- AI 协作伙伴：**DeepSeek**、**ChatGPT**、**Gemini**
- 早期版本源自 [CYQawa/YunX](https://github.com/CYQawa/YunX)（AGPL-3.0，详见 [NOTICE](NOTICE)）
- 以及所有参与测试、提交反馈和改进项目的用户。
