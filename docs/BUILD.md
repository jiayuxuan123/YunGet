# 从源码构建

云取（YunGet）包含 **Android 客户端（Kotlin / Jetpack Compose）**、**Windows 桌面端（Go / MyGo）** 与 **社区服务（Cloudflare Workers）**，双端下载核心均集成同级仓库 **TurboDL {{引擎版本}}** 的 C++20 原生引擎。

## 准备环境

| 端 | 需要的工具 |
|---|---|
| Android | JDK 17+（推荐 21）、Android SDK（在 `local.properties` 配置 `sdk.dir` 或设置 `ANDROID_HOME`）、仓库自带 Gradle Wrapper（`gradle-9.0.0`，国内镜像已配置） |
| Windows | Go 1.27.3 或满足 `yunget-mygo/go.mod` 的更新工具链。打包需定位 NDK 的 `llvm-windres.exe` 以写入版本资源，生成安装包还需 NSIS 3.x |
| 社区服务 | Node.js 20+、Wrangler CLI |

## 第一步：准备 TurboDL 依赖与共享原生库

将匹配的 TurboDL 和 YunGet 源码放在同一父目录，核对 `app/build.gradle.kts` 中的 `dev.turbodl` 版本。Android 原生版会直接引用同级仓库的源码，仍需准备 Maven 依赖和预编译库。

1. 在同级 `TurboDL` 仓库执行 `./gradlew publishToMavenLocal`（或从 TurboDL Release 下载 `mavenLocal.zip` 解压到 `~/.m2/repository`）。
2. 准备共享原生引擎文件（可从 `TurboDL` 仓库自行编译，或从 `TurboDL-v{{引擎版本}}-polyglot-local.zip` 的 `shared/` 目录提取）：
   - Android 四架构目录（含 `arm64-v8a`、`armeabi-v7a`、`x86`、`x86_64` 下的 `libturbodl_engine.so`）
   - Windows x64 目录（含 `turbodl_engine.dll` 及其运行时依赖 DLL）

## 构建 Android 客户端

在 YunGet 根目录执行以下 PowerShell 命令。将示例路径替换为包含四个 ABI 子目录的绝对路径。省略原生库参数会选用兼容引擎。

```powershell
$env:ORG_GRADLE_PROJECT_yungetNativePreviewLibraries = 'C:/build/android-jniLibs'
.\gradlew.bat :app:testReleaseUnitTest :core:test :app:verifyApkVersion
```

在 Bash 下可用相同的 Gradle 属性。

```bash
export ORG_GRADLE_PROJECT_yungetNativePreviewLibraries=/path/to/android-jniLibs
./gradlew :app:testReleaseUnitTest :core:test :app:verifyApkVersion
```

- 先准备根目录的 `keystore.properties`，包含 `storeFile`、`storePassword`、`keyAlias`、`keyPassword`。不要提交密钥或口令。缺少发布签名时不能发布。
- `verifyApkVersion` 会先执行 `assembleRelease`，再核对 `app/build/outputs/apk/release/` 里的三个分架构 APK 和通用 APK 的版本与引擎库。当前通用包任务只检查 ARM64、ARMv7 和 x86_64。发版还要核对通用包中的 x86 库、四包签名证书和 16 KiB 对齐。

## 发版前内容检查

- 核对 Android `YunWhatsNewSheet.kt` 与 Windows `yunget-mygo/internal/uiapp/desktop_modals_2815.go` 的更新弹窗条目、版本号及措辞一致，不能只更新一端。
- 已更新的 Android 离线 `FaqScreen.kt` 必须随同一版本带出；若本版仅改文档或界面，也要确认离线 FAQ 的版本说明与发行包一致。
- 若本版升级 TurboDL，核对 Android 依赖与四 ABI 原生库、Windows 打包 DLL 均来自同一个已发布 TurboDL 版本及哈希；版本策略中的目标版本只在对应安装包可下载后启用。

## 构建 Windows 客户端与浏览器扩展

在 YunGet 根目录启动 PowerShell。先将两个示例路径换成本次候选 DLL 目录和本机 NDK 工具目录。在 PATH 中准备好 Go 和 NSIS。显式传入应用版本和原生库，避免误用脚本内的旧默认值。

```powershell
$version = (Select-String -Path .\gradle.properties -Pattern '^yungetVersion=(.+)$').Matches[0].Groups[1].Value.Trim()
$go = (Get-Command go.exe -ErrorAction Stop).Source
$native = 'C:/build/windows-x64-bin'
$ndkBin = 'C:/Android/sdk/ndk/28.2.13676358/toolchains/llvm/prebuilt/windows-x86_64/bin'
Set-Location yunget-mygo
pwsh -NoProfile -File .\scripts\build-all.ps1 -Version $version -GoExe $go -WinNativeDir $native -NdkBinDir $ndkBin
```

脚本先跑 Go 测试。只测 Windows 端可在 `yunget-mygo/` 执行 `go test ./...`。打包后在 `build/` 核对便携包、安装程序和浏览器扩展 ZIP，确认 DLL 来自同一批内核。缺少 `makensis.exe` 时脚本会跳过安装包。

## 社区服务测试

从 YunGet 根目录开始，先确保社区依赖已安装。

```bash
cd community
npm run check
npm test
```

## 国内网络镜像

`settings.gradle.kts` 已内置阿里云 Maven 镜像兜底，Gradle Wrapper 指向腾讯云镜像；一般情况无需手动改源。
