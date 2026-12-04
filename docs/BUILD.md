# 从源码构建

云取（YunGet）包含 **Android 客户端（Kotlin / Jetpack Compose）**、**Windows 桌面端（Go / MyGo）** 与 **社区服务（Cloudflare Workers）**，双端下载核心均集成同级仓库 **TurboDL {{引擎版本}}** 的 C++20 原生引擎。

## 准备环境

| 端 | 需要的工具 |
|---|---|
| Android | JDK 17+（推荐 21）、Android SDK（在 `local.properties` 配置 `sdk.dir` 或设置 `ANDROID_HOME`）、仓库自带 Gradle Wrapper（`gradle-9.0.0`，国内镜像已配置） |
| Windows | Go 1.24+、CGO/MinGW-w64 工具链（若编译原生 UI）、NSIS 3.x（可选，用于打安装版 `Setup.exe`） |
| 社区服务 | Node.js 20+、Wrangler CLI |

## 第一步：准备 TurboDL 依赖与共享原生库

云取依赖本地 Maven 中的 `dev.turbodl` 坐标以及预编译好的 TurboDL {{引擎版本}} 原生库：

1. 在同级 `TurboDL` 仓库执行 `./gradlew publishToMavenLocal`（或从 TurboDL Release 下载 `mavenLocal.zip` 解压到 `~/.m2/repository`）。
2. 准备共享原生引擎文件（可从 `TurboDL` 仓库自行编译，或从 `TurboDL-v{{引擎版本}}-polyglot-local.zip` 的 `shared/` 目录提取）：
   - Android 四架构目录（含 `arm64-v8a`、`armeabi-v7a`、`x86`、`x86_64` 下的 `libturbodl_engine.so`）
   - Windows x64 目录（含 `turbodl_engine.dll` 及其运行时依赖 DLL）

## 构建 Android 客户端

```bash
git clone https://github.com/jiayuxuan123/YunGet.git
cd YunGet
# 配置 local.properties: sdk.dir=/path/to/Android/sdk
./gradlew :app:assembleRelease :app:verifyApkVersion -PyungetNativePreviewLibraries=/path/to/android-jniLibs
# 产物位于 app/build/outputs/apk/release/
```

- 正式签名需要在仓库根目录提供 `keystore.properties`（`storeFile`、`storePassword`、`keyAlias`、`keyPassword`）；缺失时退回调试签名，不可用于正式发布。
- `:app:verifyApkVersion` 会自动校验四个 APK 的 `versionCode` / `versionName` 以及随包打包的 `libturbodl_engine.so`。

运行 Android 单元测试（纯 JVM，无需模拟器）：

```bash
./gradlew :app:testReleaseUnitTest :core:test
```

## 构建 Windows 桌面端与浏览器扩展

在 `yunget-mygo/` 目录下可使用打包脚本生成便携包、NSIS 安装包、浏览器扩展 ZIP 与校验文件：

```powershell
cd yunget-mygo
pwsh -NoProfile -File .\scripts\build-all.ps1 -Version {{应用版本}} -WinNativeDir C:\path\to\windows-x64-bin
```

运行 Windows 端单元测试：

```bash
cd yunget-mygo
go test ./...
```

## 社区服务测试

```bash
cd community
npm run check
npm test
```

## 国内网络镜像

`settings.gradle.kts` 已内置阿里云 Maven 镜像兜底，Gradle Wrapper 指向腾讯云镜像；一般情况无需手动改源。
