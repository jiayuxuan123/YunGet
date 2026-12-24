# YunGet（云取）

> 开源跨平台网盘分享链接解析与本地高速下载客户端，支持 **Android 7.0+** 与 **Windows 10/11 x64**。粘贴分享链接或口令，即可在设备本地浏览目录并直连高速下载，底层统一集成自研的 [TurboDL](https://github.com/jiayuxuan123/TurboDL) C++20 原生引擎，遵循 **GNU AGPL-3.0** 协议开源。

最新版本号、更新日志与全量校验包以[官网下载页](https://yunget.yunl.us.ci/download/)、[官网更新日志](https://yunget.yunl.us.ci/changelog/)和 [GitHub Releases](https://github.com/jiayuxuan123/YunGet/releases) 为准。

- **官网**：[yunget.yunl.us.ci](https://yunget.yunl.us.ci/)（边缘加速下载、使用说明、常见问题、更新日志、隐私与条款）
- **云取社区**：[community.yunget.yunl.us.ci](https://community.yunget.yunl.us.ci/)（公告、讨论、常见问题答题认证与问题反馈）
- **GitHub Releases**：[github.com/jiayuxuan123/YunGet/releases](https://github.com/jiayuxuan123/YunGet/releases)
- **文档**：[使用说明](docs/GUIDE.md) · [常见问题](docs/FAQ.md) · [下载引擎](docs/ENGINES.md) · [从源码构建](docs/BUILD.md) · [隐私说明](docs/PRIVACY.md) · [使用条款](docs/TERMS.md) · [插件开发](docs/PLUGIN-DEV.md) · [插件 ABI 参考](docs/PLUGIN-API.md) · [插件发布](docs/PLUGIN-PUBLISH.md) · [插件安全模型](docs/PLUGIN-SECURITY.md)

---

## 支持平台（17 个主流网盘 + 通用协议）

> **不建议高频使用百度网盘**：百度服务端对第三方访问风控较激进，可能导致账号受限，请谨慎使用。

| 网盘平台 | 登录方式 | 主要能力 |
|---|---|---|
| 夸克网盘 | 网页登录 / 公开分享 | 解析、浏览目录、取直链、下载、自动清理临时转存 |
| UC 网盘 | 网页登录 / 公开分享 | 解析、浏览目录、取直链、下载、口令识别 |
| 迅雷网盘 | 网页 / 账密 / 短信 | 解析、取直链、中文口令识别、任务完成后自动清理临时转存 |
| 百度网盘 | 网页登录 | 解析、取直链（**不推荐**） |
| 阿里云盘 | 网页登录 / 手动凭证 | 解析、浏览目录、取直链、下载 |
| 123 云盘 | 网页登录 / 账号密码直登 | 解析、浏览目录、下载 |
| 139 网盘（和彩云） | 网页登录 | 解析、口令识别、浏览目录、下载（外链受限时自动转存兜底） |
| 115 网盘 | 应用内登录页 | 解析、浏览目录、下载 |
| 天翼云盘 | 网页登录 | 解析、分页浏览目录、下载（大文件 H5 自动降级） |
| 腾讯微云 | 网页登录 | 解析、分页浏览目录、下载 |
| 联通沃盘 | 网页登录 | 解析、下载 |
| PikPak | 网页 / 账号登录 | 解析、下载 |
| 小飞机盘 | 账号密码 / 公开分享 | 解析、下载 |
| 城通网盘 | 公开分享 / 账号登录 | 解析、分页浏览目录、下载 |
| 光鸭云盘 | 应用内登录页 | 解析、下载 |
| 蓝奏云 | 公开分享 / 网页登录 | 解析、加密校验、浏览子目录、下载 |
| 蓝奏云优享版 | 账号密码 | 解析、下载 |

此外原生支持普通 HTTP/HTTPS 直链、FTP/SFTP、HLS/DASH 媒体流、BT/磁力链接、Metalink 与 GitHub 仓库/Release 资产。网盘接口基于协议研究适配，平台官方调整策略时可能出现临时失效，以实际运行结果为准。

## 核心能力

- **纯本地直连，多账号与加密同步**：分享解析、账号登录态与文件传输均由本机直连目标网盘，无中转服务器。全平台支持同网盘**多账号切换与备注**；Android 端凭据使用 Keystore AES-256-GCM 硬件加密，Windows 端采用本机密文保护；支持口令加密 `.yunget` 本地导出与 **WebDAV 加密同步**（支持本机硬件加密记住应用密码/备份口令，并可自选同步「网盘账号 / 收藏夹与主页快捷方式 / 下载设置」）。
- **双端统一 TurboDL C++20 原生内核**：Android（arm64-v8a / armeabi-v7a / x86_64 / x86）与 Windows x64 共享同一套 **TurboDL C++20 原生内核**（TurboCore v2 极速 HTTP/1.1 传输、零屏障 `.tdj` 断点日志、低内存高并发分层缓冲、重构版自适应并发、按偏移定位直写免 99% 合并等待、SHA-256 完整性核验与局部精准修复）。Android 端同时保留可选 Gopeed 内核。详见 [下载引擎](docs/ENGINES.md)。
- **分网盘安全并发与故障自愈**：全局高并发档位（最高 512）与各网盘默认安全上限解耦，支持按单个网盘自定义并发或「跟随全局」；内置**失败原因分类（区分源端与本地磁盘故障）**、步骤定位、脱敏原因一键复制、**原位换链保留断点**、过期直链（含迅雷 400/401、夸克/UC 412）自动换链续传与零进度停滞自愈。
- **双端原生体验与跨端协同**：双端统一采用 **YunUI 设计规范**；Android 端支持预测性返回、精准 MIME 保存（杜绝 `.7z.zip` 等双扩展名）、外部应用打开、Android 16/17 流体云实时更新通知与百分比开关、收藏夹完整二次编辑与主页快捷方式、低打扰更新与无凭证迁移快照；Windows 端采用 MyGo 原生界面，配套「云取链接助手（Manifest V3）」浏览器扩展接管网页下载与音视频嗅探（仅与本机 `127.0.0.1` 通信），并支持局域网手机推送。
- **受限权限 JavaScript 插件**：支持通过官方插件源（[YunGet-Plugins](https://github.com/jiayuxuan123/YunGet-Plugins)）或本地脚本扩展新站点解析，采用校验链与来源信任标识，底层下载与文件系统权限始终由宿主隔离。详见 [插件安全模型](docs/PLUGIN-SECURITY.md)。

## 正式发行包

每个正式 Release 提供双端全量已校验附件，并在满足增量体积比条件时提供 `.ygdp` 差分补丁与 `delta-manifest.json` 校验清单：

| 附件 | 适用平台与说明 |
|---|---|
| `app-arm64-v8a-release.apk` | Android 64 位 ARM 手机（绝大多数现代机型，体积更小） |
| `app-universal-release.apk` | Android 通用包（内置全部 4 种 ABI，不确定架构时首选） |
| `app-armeabi-v7a-release.apk` | Android 32 位 ARM 设备 |
| `app-x86_64-release.apk` | Android x86_64 平板、模拟器或 Chromebook |
| `YunGet-<version>-x64-Setup.exe` | Windows 10/11 x64 标准安装版（覆盖升级保留账号与任务） |
| `YunGet-<version>-windows-x64-portable.zip` | Windows 10/11 x64 免安装便携版 |
| `YunGet-Link-Helper-Extension.zip` | 配套 Chrome/Edge 浏览器链接助手扩展（Manifest V3） |

完整大小与 SHA-256 校验值见[官网下载页](https://yunget.yunl.us.ci/download/)与 [GitHub Releases](https://github.com/jiayuxuan123/YunGet/releases)。

## 技术栈

- **Android 端**：Kotlin、Jetpack Compose + Material 3、Room（凭据 Keystore AES-256-GCM 加密）、OkHttp、KSP、TurboDL C++20 原生引擎（JNI）、可选 Gopeed 内核。
- **Windows 端**：Go、MyGo 原生桌面 UI、TurboDL 原生引擎（`turbodl_engine.dll`）、NSIS 安装打包、Manifest V3 浏览器扩展。
- **社区与统计服务**：Cloudflare Workers、D1、Workers Analytics Engine（60s 批量脱敏聚合）、Cloudflare Pages。

## 从源码构建与测试

构建依赖与完整步骤（含本地 Maven 准备、Android 签名与 Windows 打包脚本）见 [从源码构建](docs/BUILD.md)。

- Android 单元测试（纯 JVM）：`./gradlew :app:testReleaseUnitTest :core:test`
- Windows 单元测试：`cd yunget-mygo && go test ./...`
- 社区服务检查与测试：`cd community && npm run check && npm test`

## 贡献策略、免责声明与开源协议

- **AI 协作边界**：本项目通过 [CLAUDE.md](CLAUDE.md) 明确声明拒绝 Anthropic Claude、Claude Code 及任何基于 Claude 的衍生代理参与代码贡献与 PR 提交。
- 本项目仅供个人学习与技术交流，请勿用于商业用途。下载内容的版权归原作者及相关权利人所有，请遵守当地法律法规与相关平台服务条款。
- 本项目基于 **GNU AGPL-3.0** 协议开源，详见根目录 [LICENSE](LICENSE) 与 [NOTICE](NOTICE)。

## 致谢

- [TurboDL](https://github.com/jiayuxuan123/TurboDL)
- AI 协作伙伴：**DeepSeek**、**ChatGPT**、**Gemini**
- 早期版本源自 [CYQawa/YunX](https://github.com/CYQawa/YunX)（AGPL-3.0，详见 [NOTICE](NOTICE)）
- 以及所有参与测试、提交 PR/反馈和改进项目的社区用户。
