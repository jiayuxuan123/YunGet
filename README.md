# YunGet（云取）

> 开源跨平台网盘分享链接解析与本地高速下载客户端，支持 **Android 7.0+** 与 **Windows 10/11 x64**。粘贴分享链接，即可浏览目录并由本机直连下载。
>
> **本项目是 [CYQawa/YunX（云析）](https://github.com/CYQawa/YunX) 的二次开发版本**，遵循 **GNU AGPL-3.0** 协议开源，底层下载核心统一集成独立的 [TurboDL](https://github.com/jiayuxuan123/TurboDL) 原生引擎。

当前版本 **2.8.3**（Android versionCode 109），内置 **TurboDL 0.5.0.12** C++20 统一原生引擎。2.8.3 改进了断点续传和 Windows 下载列表刷新，修复了删除任务后又被加回的问题，Android 上取消覆盖同名文件时会保留原文件。详见 [2.8.3 更新日志](engineering/releases/2.8.3.md)。

- **官网**：[yunget.yunl.us.ci](https://yunget.yunl.us.ci/)（边缘加速下载、使用说明、常见问题、隐私与条款）
- **云取社区**：[community.yunget.yunl.us.ci](https://community.yunget.yunl.us.ci/)（公告、讨论与问题反馈）
- **GitHub Releases**：[github.com/jiayuxuan123/YunGet/releases](https://github.com/jiayuxuan123/YunGet/releases)
- **文档**：[使用说明](docs/GUIDE.md) · [常见问题](docs/FAQ.md) · [下载引擎](docs/ENGINES.md) · [从源码构建](docs/BUILD.md) · [隐私说明](docs/PRIVACY.md) · [使用条款](docs/TERMS.md) · [插件开发](docs/PLUGIN-DEV.md) · [插件 ABI 参考](docs/PLUGIN-API.md) · [插件发布](docs/PLUGIN-PUBLISH.md) · [插件安全模型](docs/PLUGIN-SECURITY.md)

---

## 与上游（YunX）的关系

- 本仓库 fork 自上游 [CYQawa/YunX](https://github.com/CYQawa/YunX)，感谢原作者的工作。
- 上游协议为 **GNU AGPL-3.0**，本项目同样以 **AGPL-3.0** 开源并保留原始版权与协议声明（见 [NOTICE](NOTICE)）。
- **赞赏渠道说明**：应用内「支持开发」页的赞赏码仅面向本二次开发版本的维护；若需支持上游原作者，请前往上游仓库渠道。

## 近期版本摘要

- **2.8.3**：升级至共享 TurboDL 0.5.0.12 原生内核；缩短断点恢复等待并限制短读无限重试；优化 Windows 多任务列表刷新与写盘频次，修复删除任务后换链又把任务加回的问题；修复 Android 覆盖同名文件取消时可能损坏原文件的问题。详见 [2.8.3 更新日志](engineering/releases/2.8.3.md)。
- **2.8.2**：同步更新共享原生内核（高并发均衡分批、尾段工作窃取、直写优化与 429/503 冷却恢复）；修复 Android 百度网盘 403 自动换链、全选删除与诊断停滞计时。详见 [2.8.2 更新日志](engineering/releases/2.8.2.md)。
- **2.8.1 / 2.8.0**：双端全面切换至 TurboDL C++20 统一原生引擎；推出 Windows 原生桌面端与 Manifest V3 浏览器链接助手；完善版本策略、诊断导出与大文件保存校验。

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

- **纯本地直连，无中转服务器**：分享解析、账号登录态与文件下载均由设备直连网盘；Android 端凭证使用 Keystore AES-256-GCM 加密，Windows 端采用本机密文保护，支持口令加密导出 `.yunget` 备份。
- **双端统一原生下载引擎**：Android（arm64-v8a / armeabi-v7a / x86_64 / x86）与 Windows x64 共享同一份 **TurboDL 0.5.0.12** C++20 原生内核，按偏移直接写入目标文件、消除 99% 合并等待，原生支持 HTTP/1.1/2/3、FTP/SFTP、HLS/DASH、BT/磁力、断点快速校验与 SHA-256 完整性核验。Android 端同时保留可选 Gopeed 内核。详见 [下载引擎](docs/ENGINES.md)。
- **Windows 桌面端与浏览器扩展**：原生桌面端支持多任务高速下载、批量解析与自更新；搭配「云取链接助手（Manifest V3）」浏览器扩展，可拦截网页下载并嗅探 HLS/DASH 音视频直链（仅与本机 `127.0.0.1` 通信）。
- **受限权限 JavaScript 插件**：支持通过官方插件源或本地脚本扩展新站点解析，采用六道校验链与四级来源信任标识，底层下载与文件系统权限始终由宿主隔离。详见 [插件安全模型](docs/PLUGIN-SECURITY.md)。

## 正式发行包

每个正式 Release 提供 7 个已校验附件：

| 附件 | 适用平台与说明 |
|---|---|
| `app-universal-release.apk` | Android 通用包（内置全部 4 种 ABI，推荐不确定架构的用户首选） |
| `app-arm64-v8a-release.apk` | Android 64 位 ARM 手机（绝大多数现代机型，体积更小） |
| `app-armeabi-v7a-release.apk` | Android 32 位 ARM 设备 |
| `app-x86_64-release.apk` | Android x86_64 平板、模拟器或 Chromebook |
| `YunGet-2.8.3-x64-Setup.exe` | Windows 10/11 x64 标准安装版（覆盖升级保留数据） |
| `YunGet-2.8.3-windows-x64-portable.zip` | Windows 10/11 x64 免安装便携版 |
| `YunGet-Link-Helper-Extension.zip` | 配套 Chrome/Edge 浏览器链接助手扩展（Manifest V3） |

完整大小与 SHA-256 校验值见[官网下载页](https://yunget.yunl.us.ci/download/)与 GitHub Release 页面。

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

- [CYQawa/YunX](https://github.com/CYQawa/YunX)
- [TurboDL](https://github.com/jiayuxuan123/TurboDL)
- 以及所有参与测试、提交反馈和改进项目的用户。
