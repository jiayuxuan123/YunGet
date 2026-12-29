param(
    [switch]$SkipWindows,
    [switch]$IncludeFrontend,
    [switch]$IncludeMyGoAndroid,
    [switch]$PureHostCheck,
    [string]$Version = "",
    [string[]]$AndroidAbis = @("arm64-v8a", "armeabi-v7a", "x86_64"),
    [string]$GoExe = "",
    [string]$NdkBinDir = "D:\Android\sdk\ndk\28.2.13676358\toolchains\llvm\prebuilt\windows-x86_64\bin",
    [string]$JavaHome = "D:\env\jdk-21.0.12+8",
    [string]$WinNativeDir = "C:\tdl-070-work\install-full\bin",
    [string]$AndroidNativeRoot = "C:\tdl-070-work\android\jniLibs",
    [string]$WindowsOutputRoot
)

$ErrorActionPreference = "Stop"
$Root = Split-Path -Parent $PSScriptRoot
Set-Location $Root

# 自动从 ../../gradle.properties 读取版本号（优先 yungetVersionName，兼容当前仓库使用的 yungetVersion）
if ([string]::IsNullOrWhiteSpace($Version)) {
    $gradleProps = Join-Path $Root "..\gradle.properties"
    if (Test-Path $gradleProps) {
        $propContent = Get-Content -Path $gradleProps -Encoding UTF8
        foreach ($key in @("yungetVersionName", "yungetVersion")) {
            $matchLine = $propContent | Where-Object { $_ -match "^\s*$key\s*=\s*(.+?)\s*$" } | Select-Object -First 1
            if ($matchLine -and ($matchLine -match "^\s*$key\s*=\s*(.+?)\s*$")) {
                $Version = $Matches[1].Trim()
                break
            }
        }
    }
    if ([string]::IsNullOrWhiteSpace($Version)) {
        throw "Failed to resolve default version from $gradleProps (expected yungetVersionName or yungetVersion). Pass -Version explicitly."
    }
}
Write-Host "==> Target Version: $Version"

# 自动探测 go.exe：显式参数 -> PATH -> D:\env\go\bin\go.exe -> D:\env\go*\bin\go.exe
if ([string]::IsNullOrWhiteSpace($GoExe)) {
    $goCmd = Get-Command go.exe -ErrorAction SilentlyContinue
    if ($goCmd) {
        $GoExe = $goCmd.Source
    } elseif (Test-Path "D:\env\go\bin\go.exe") {
        $GoExe = "D:\env\go\bin\go.exe"
    } else {
        $foundGo = Get-ChildItem -Path "D:\env" -Directory -Filter "go*" -ErrorAction SilentlyContinue |
            Sort-Object Name -Descending |
            ForEach-Object { Join-Path $_.FullName "bin\go.exe" } |
            Where-Object { Test-Path $_ } |
            Select-Object -First 1
        if ($foundGo) {
            $GoExe = $foundGo
        }
    }
}
if ([string]::IsNullOrWhiteSpace($GoExe) -or -not (Test-Path $GoExe)) {
    throw "go.exe not found in PATH or D:\env\go\bin\go.exe. Pass -GoExe explicitly."
}
Write-Host "==> Using Go: $GoExe"

# 同步单一数据源更新日志（changelog/whatsnew.json -> Windows embed + RELEASE_NOTES.md）
$syncChangelog = Join-Path (Split-Path -Parent $Root) "scripts\sync_changelog.py"
if (Test-Path $syncChangelog) {
    $py = Get-Command python -ErrorAction SilentlyContinue
    if ($py) {
        & $py.Source $syncChangelog
        if ($LASTEXITCODE -ne 0) { throw "sync_changelog.py failed" }
    }
}

if ($IncludeFrontend) {
    Write-Host "==> [0/5] Building optional Astryx React frontend (frontend/dist)..."
    $feDir = Join-Path $Root "frontend"
    if (-not (Test-Path (Join-Path $feDir "node_modules"))) {
        throw "Missing frontend/node_modules. Run npm install in frontend/ first."
    }
    Push-Location $feDir
    try {
        & npm.cmd run build
        if ($LASTEXITCODE -ne 0) { throw "frontend npm run build failed" }
    } finally {
        Pop-Location
    }
}

Write-Host "==> [1/5] Running Go unit tests..."
$env:CGO_ENABLED = "0"
& $GoExe test -count=1 ./...
if ($LASTEXITCODE -ne 0) { throw "go test failed" }

if ($PureHostCheck) {
    Write-Host "==> [1b/5] Verifying PureHost build (-tags purehost)..."
    $pureTmp = Join-Path ([System.IO.Path]::GetTempPath()) "yunget-purehost-check.exe"
    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    try {
        & $GoExe build -tags purehost -o $pureTmp .
        if ($LASTEXITCODE -ne 0) { throw "purehost go build failed" }
        Write-Host "    PureHost build verified OK"
    } finally {
        Remove-Item -Force -ErrorAction SilentlyContinue $pureTmp
    }
}

if (-not $SkipWindows) {
    Write-Host "==> [2/5] Building Windows x64 binary (MyGo Native UI + TurboDL), portable zip & NSIS installer..."
    if (!$WindowsOutputRoot) { $WindowsOutputRoot = Join-Path $Root "build" }
    elseif (Test-Path (Join-Path $WindowsOutputRoot "windows-x64")) {
        throw "Candidate output already exists. Choose an unused WindowsOutputRoot."
    }
    $winOut = Join-Path $WindowsOutputRoot "windows-x64"
    New-Item -ItemType Directory -Force -Path $winOut | Out-Null
    Get-ChildItem -Path $winOut -Filter "*.dll" -ErrorAction SilentlyContinue | Remove-Item -Force

    # 编译 Windows PE 图标、DPI 清单与动态同步版本号到 .syso（自动嵌入 YunGet.exe）
    $verParts = ($Version -replace '[^0-9.]', '').Split('.')
    $vMajor = if ($verParts.Length -ge 1 -and $verParts[0]) { $verParts[0] } else { "2" }
    $vMinor = if ($verParts.Length -ge 2 -and $verParts[1]) { $verParts[1] } else { "7" }
    $vPatch = if ($verParts.Length -ge 3 -and $verParts[2]) { $verParts[2] } else { "0" }
    $vBuild = if ($verParts.Length -ge 4 -and $verParts[3]) { $verParts[3] } else { "0" }
    $verComma = "$vMajor,$vMinor,$vPatch,$vBuild"
    $sysoPath = Join-Path $Root "yunget_windows_amd64.syso"
    $windres = $null
    $windresIsLlvm = $false
    $windresCandidates = @(
        (Join-Path $NdkBinDir "llvm-windres.exe")
    )
    if ($env:ANDROID_NDK_LATEST_HOME) {
        $windresCandidates += (Join-Path $env:ANDROID_NDK_LATEST_HOME "toolchains\llvm\prebuilt\windows-x86_64\bin\llvm-windres.exe")
    }
    if ($env:ANDROID_NDK_HOME) {
        $windresCandidates += (Join-Path $env:ANDROID_NDK_HOME "toolchains\llvm\prebuilt\windows-x86_64\bin\llvm-windres.exe")
    }
    $windresCandidates += @(
        "C:\Program Files\LLVM\bin\llvm-windres.exe",
        "C:\msys64\mingw64\bin\windres.exe",
        "C:\mingw64\bin\windres.exe",
        "C:\ProgramData\chocolatey\bin\windres.exe"
    )
    foreach ($cmdName in @("llvm-windres", "windres")) {
        $c = Get-Command $cmdName -ErrorAction SilentlyContinue
        if ($c) { $windresCandidates += $c.Source }
    }
    foreach ($cand in $windresCandidates) {
        if ($cand -and (Test-Path $cand)) {
            $windres = $cand
            $windresIsLlvm = ([IO.Path]::GetFileName($cand).ToLowerInvariant() -like "*llvm-windres*")
            break
        }
    }
    if (-not $windres) {
        throw "Missing llvm-windres.exe / windres.exe to embed PE FileVersion=$Version (checked NDK, LLVM, MinGW, PATH)"
    }
    Write-Host "    Embedding PE resources via: $windres"
    $rcSrc = Join-Path $Root "resources\yunget.rc"
    $rcTmp = Join-Path $Root "resources\yunget.build.rc"
    $rcText = [System.IO.File]::ReadAllText($rcSrc, [System.Text.UTF8Encoding]::new($false))
    $rcText = $rcText -replace 'FILEVERSION\s+\d+,\d+,\d+,\d+', "FILEVERSION $verComma"
    $rcText = $rcText -replace 'PRODUCTVERSION\s+\d+,\d+,\d+,\d+', "PRODUCTVERSION $verComma"
    $rcText = $rcText -replace 'VALUE "FileVersion",\s*"[^"]+"', "VALUE `"FileVersion`", `"$Version`""
    $rcText = $rcText -replace 'VALUE "ProductVersion",\s*"[^"]+"', "VALUE `"ProductVersion`", `"$Version`""
    [System.IO.File]::WriteAllText($rcTmp, $rcText, [System.Text.UTF8Encoding]::new($false))
    Push-Location (Join-Path $Root "resources")
    try {
        if ($windresIsLlvm) {
            & $windres --target=pe-x86-64 -i yunget.build.rc -o $sysoPath
        } else {
            & $windres -O coff -F pe-x86-64 -i yunget.build.rc -o $sysoPath
        }
        if ($LASTEXITCODE -ne 0) { throw "windres failed ($windres)" }
    } finally {
        Pop-Location
        Remove-Item -Force -ErrorAction SilentlyContinue $rcTmp
    }

    $env:GOOS = "windows"
    $env:GOARCH = "amd64"
    $env:CGO_ENABLED = "0"
    $ldFlags = "-s -w -H=windowsgui -X github.com/jiayuxuan123/yunget-mygo/internal/version.Current=$Version"
    $cliLdFlags = "-s -w -X github.com/jiayuxuan123/yunget-mygo/internal/version.Current=$Version"
    try {
        & $GoExe build -trimpath -ldflags $ldFlags -o (Join-Path $winOut "YunGet.exe") .
        if ($LASTEXITCODE -ne 0) { throw "windows go build failed" }
        & $GoExe build -trimpath -ldflags $cliLdFlags -o (Join-Path $winOut "yunget-cli.exe") ./cmd/yunget-cli
        if ($LASTEXITCODE -ne 0) { throw "windows yunget-cli go build failed" }
    } finally {
        Remove-Item -Force -ErrorAction SilentlyContinue $sysoPath
    }

    # 防版本号漂移校验：核对 YunGet.exe 内嵌 PE FileVersion 与目标版本完全一致
    $builtVer = (Get-Item (Join-Path $winOut "YunGet.exe")).VersionInfo.FileVersion
    if ($builtVer -ne $Version) {
        throw "Windows binary FileVersion mismatch: got '$builtVer', expected '$Version'"
    }
    Write-Host "    Verified YunGet.exe FileVersion=$builtVer"

    $resDst = Join-Path $winOut "resources"
    New-Item -ItemType Directory -Force -Path $resDst | Out-Null
    Copy-Item -Force (Join-Path $Root "resources\icon.png") (Join-Path $resDst "icon.png")
    if (Test-Path (Join-Path $Root "resources\icon.ico")) {
        Copy-Item -Force (Join-Path $Root "resources\icon.ico") (Join-Path $resDst "icon.ico")
    }

    if (Test-Path $WinNativeDir) {
        Get-ChildItem -Path $WinNativeDir -Filter "*.dll" | ForEach-Object {
            $dstDll = Join-Path $winOut $_.Name
            if (-not (Test-Path $dstDll) -or (Get-Item $dstDll).Length -ne $_.Length) {
                Copy-Item -Force $_.FullName $dstDll
            }
        }
    }

    # 校验核心原生 DLL 已随包复制
    $coreDll = Join-Path $winOut "turbodl_engine.dll"
    if (-not (Test-Path $coreDll)) {
        throw "Missing core native DLL in ${winOut}: turbodl_engine.dll (check WinNativeDir: $WinNativeDir)"
    }

    # Portable ZIP
    $portableZip = Join-Path $WindowsOutputRoot "YunGet-$Version-windows-x64-portable.zip"
    if (Test-Path $portableZip) { Remove-Item -Force $portableZip }
    Compress-Archive -Path (Join-Path $winOut "YunGet.exe"), (Join-Path $winOut "yunget-cli.exe"), (Join-Path $winOut "*.dll"), $resDst -DestinationPath $portableZip -Force
    Write-Host "    Windows portable zip: $portableZip"

    # Locate makensis
    $makensisExe = $null
    $cmd = Get-Command makensis -ErrorAction SilentlyContinue
    if ($cmd) {
        $makensisExe = $cmd.Source
    } else {
        foreach ($cand in @(
            (Join-Path $env:LOCALAPPDATA "mygo\nsis-3.13\makensis.exe"),
            "D:\env\nsis-3.11\makensis.exe",
            "C:\Program Files (x86)\NSIS\makensis.exe",
            "C:\Program Files\NSIS\makensis.exe"
        )) {
            if (Test-Path $cand) {
                $makensisExe = $cand
                break
            }
        }
    }

    if ($makensisExe) {
        $nsiPath = Join-Path $winOut "installer.nsi"
        $installerOut = Join-Path $WindowsOutputRoot "YunGet-$Version-x64-Setup.exe"
        $winDlls = Get-ChildItem -Path $winOut -Filter "*.dll" -ErrorAction SilentlyContinue
        $dllLockCleanupNsi = ($winDlls | ForEach-Object {
            $name = $_.Name
@"
  Delete "`$INSTDIR\$name.old"
  ClearErrors
  Delete "`$INSTDIR\$name"
  `${If} `${FileExists} "`$INSTDIR\$name"
    Rename "`$INSTDIR\$name" "`$INSTDIR\$name.old"
    Delete /REBOOTOK "`$INSTDIR\$name.old"
  `${EndIf}
"@
        }) -join "`r`n"
        $totalPayloadBytes = 0L
        Get-ChildItem -Path $winOut -Recurse -File -ErrorAction SilentlyContinue |
            Where-Object { $_.Name -ne "installer.nsi" } |
            ForEach-Object { $totalPayloadBytes += $_.Length }
        $estimatedSizeKB = [int][math]::Max(1, [math]::Ceiling($totalPayloadBytes / 1024.0))
        $nsiContent = @"
Unicode True
ManifestDPIAware true
!include "MUI2.nsh"
!include "LogicLib.nsh"

Name "云取 YunGet $Version"
Caption "云取 YunGet $Version 安装向导"
OutFile "$installerOut"
InstallDir "`$LOCALAPPDATA\Programs\YunGet"
InstallDirRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "InstallLocation"
RequestExecutionLevel user
SetCompressor /SOLID lzma

!define MUI_ABORTWARNING
!define MUI_ABORTWARNING_TEXT "确定要取消安装 云取 YunGet 吗？"
!define MUI_ICON "resources\icon.ico"
!define MUI_UNICON "resources\icon.ico"

!define MUI_WELCOMEPAGE_TITLE "欢迎安装 云取 YunGet $Version"
!define MUI_WELCOMEPAGE_TEXT "本向导将把 云取 YunGet $Version（内置 TurboDL 原生高速引擎）安装到你的电脑上。`$\r`$\n`$\r`$\n如果你已安装旧版本，安装程序会自动关闭正在运行的旧版并覆盖升级，你的网盘账号、设置与下载记录都会完整保留。`$\r`$\n`$\r`$\n点击「下一步」继续。"
!define MUI_DIRECTORYPAGE_TEXT_TOP "请选择 云取 YunGet 的安装位置，建议保留默认目录。"
!define MUI_INSTFILESPAGE_FINISHHEADER_TEXT "安装完成"
!define MUI_INSTFILESPAGE_FINISHHEADER_SUBTEXT "云取 YunGet $Version 已成功写入所选目录。"
!define MUI_FINISHPAGE_TITLE "云取 YunGet $Version 安装完成"
!define MUI_FINISHPAGE_TEXT "已成功安装 云取 YunGet $Version。`$\r`$\n`$\r`$\n点击「完成」关闭向导。"
!define MUI_FINISHPAGE_RUN "`$INSTDIR\YunGet.exe"
!define MUI_FINISHPAGE_RUN_TEXT "立即启动 云取 YunGet"

!insertmacro MUI_PAGE_WELCOME
!insertmacro MUI_PAGE_DIRECTORY
!insertmacro MUI_PAGE_INSTFILES
!insertmacro MUI_PAGE_FINISH

!insertmacro MUI_UNPAGE_CONFIRM
!insertmacro MUI_UNPAGE_INSTFILES
!insertmacro MUI_UNPAGE_FINISH

!insertmacro MUI_LANGUAGE "SimpChinese"

Section "主程序与高速引擎" SecMain
  SectionIn RO
  SetOverwrite on
  DetailPrint "正在检查并关闭运行中的 云取 YunGet 与 yunget-cli..."
  nsExec::Exec 'taskkill /IM YunGet.exe'
  Pop `$0
  nsExec::Exec 'taskkill /IM yunget-cli.exe'
  Pop `$0
  Sleep 500
  nsExec::Exec 'taskkill /F /IM YunGet.exe /T'
  Pop `$0
  nsExec::Exec 'taskkill /F /IM yunget-cli.exe /T'
  Pop `$0

  ; 轮询等待旧版 YunGet.exe 句柄释放（最多 ~4 秒），彻底避免文件占用导致升级覆盖失败
  Delete "`$INSTDIR\YunGet.exe.old"
  StrCpy `$1 0
  `${DoWhile} `$1 < 16
    `${IfNot} `${FileExists} "`$INSTDIR\YunGet.exe"
      `${ExitDo}
    `${EndIf}
    ClearErrors
    Delete "`$INSTDIR\YunGet.exe"
    `${IfNot} `${FileExists} "`$INSTDIR\YunGet.exe"
      `${ExitDo}
    `${EndIf}
    nsExec::Exec 'taskkill /F /IM YunGet.exe /T'
    Pop `$0
    Sleep 250
    IntOp `$1 `$1 + 1
  `${Loop}
  `${If} `${FileExists} "`$INSTDIR\YunGet.exe"
    ; 若仍有外部句柄（如安全软件扫描）短暂锁定，重命名旧文件并安排重启清理，确保新程序立即写入
    Rename "`$INSTDIR\YunGet.exe" "`$INSTDIR\YunGet.exe.old"
    Delete /REBOOTOK "`$INSTDIR\YunGet.exe.old"
  `${EndIf}
  ; 同样处理运行中或被 MCP 客户端占用的 yunget-cli.exe
  Delete "`$INSTDIR\yunget-cli.exe.old"
  StrCpy `$1 0
  `${DoWhile} `$1 < 16
    `${IfNot} `${FileExists} "`$INSTDIR\yunget-cli.exe"
      `${ExitDo}
    `${EndIf}
    ClearErrors
    Delete "`$INSTDIR\yunget-cli.exe"
    `${IfNot} `${FileExists} "`$INSTDIR\yunget-cli.exe"
      `${ExitDo}
    `${EndIf}
    nsExec::Exec 'taskkill /F /IM yunget-cli.exe /T'
    Pop `$0
    Sleep 250
    IntOp `$1 `$1 + 1
  `${Loop}
  `${If} `${FileExists} "`$INSTDIR\yunget-cli.exe"
    Rename "`$INSTDIR\yunget-cli.exe" "`$INSTDIR\yunget-cli.exe.old"
    Delete /REBOOTOK "`$INSTDIR\yunget-cli.exe.old"
  `${EndIf}
$dllLockCleanupNsi

  DetailPrint "正在释放主程序、CLI/MCP 工具与 TurboDL 原生高速引擎..."
  SetOutPath "`$INSTDIR"
  File "YunGet.exe"
  File "yunget-cli.exe"
  File "*.dll"
  SetOutPath "`$INSTDIR\resources"
  File "resources\icon.png"
  File "resources\icon.ico"

  DetailPrint "正在创建开始菜单与桌面快捷方式..."
  Delete "`$SMPROGRAMS\YunGet.lnk"
  CreateDirectory "`$SMPROGRAMS\YunGet"
  Delete "`$SMPROGRAMS\YunGet\云取 YunGet.lnk"
  Delete "`$SMPROGRAMS\YunGet\卸载 云取 YunGet.lnk"
  CreateShortCut "`$SMPROGRAMS\YunGet\YunGet.lnk" "`$INSTDIR\YunGet.exe" "" "`$INSTDIR\resources\icon.ico"
  CreateShortCut "`$SMPROGRAMS\YunGet\卸载 YunGet.lnk" "`$INSTDIR\uninstall.exe" "" "`$INSTDIR\resources\icon.ico"
  Delete "`$DESKTOP\云取 YunGet.lnk"
  CreateShortCut "`$DESKTOP\YunGet.lnk" "`$INSTDIR\YunGet.exe" "" "`$INSTDIR\resources\icon.ico"

  DetailPrint "正在写入卸载信息..."
  WriteUninstaller "`$INSTDIR\uninstall.exe"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "DisplayName" "云取 YunGet"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "DisplayVersion" "$Version"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "Publisher" "YunGet"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "InstallLocation" "`$INSTDIR"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "DisplayIcon" "`$INSTDIR\resources\icon.ico"
  WriteRegStr HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "UninstallString" '"`$INSTDIR\uninstall.exe"'
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "NoModify" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "NoRepair" 1
  WriteRegDWORD HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet" "EstimatedSize" $estimatedSizeKB
  System::Call 'shell32.dll::SHChangeNotify(l, l, i, i) v (0x08000000, 0, 0, 0)'
SectionEnd

Section "Uninstall"
  DetailPrint "正在关闭运行中的 云取 YunGet 与 yunget-cli..."
  nsExec::Exec 'taskkill /IM YunGet.exe'
  Pop `$0
  nsExec::Exec 'taskkill /IM yunget-cli.exe'
  Pop `$0
  Sleep 800
  nsExec::Exec 'taskkill /F /IM YunGet.exe /T'
  Pop `$0
  nsExec::Exec 'taskkill /F /IM yunget-cli.exe /T'
  Pop `$0
  Sleep 600

  DetailPrint "正在清理快捷方式与程序文件..."
  Delete "`$DESKTOP\YunGet.lnk"
  Delete "`$DESKTOP\云取 YunGet.lnk"
  Delete "`$SMPROGRAMS\YunGet.lnk"
  Delete "`$SMPROGRAMS\YunGet\YunGet.lnk"
  Delete "`$SMPROGRAMS\YunGet\卸载 YunGet.lnk"
  Delete "`$SMPROGRAMS\YunGet\云取 YunGet.lnk"
  Delete "`$SMPROGRAMS\YunGet\卸载 云取 YunGet.lnk"
  RMDir "`$SMPROGRAMS\YunGet"
  Delete "`$INSTDIR\resources\icon.png"
  Delete "`$INSTDIR\resources\icon.ico"
  RMDir "`$INSTDIR\resources"
  Delete /REBOOTOK "`$INSTDIR\*.dll"
  Delete /REBOOTOK "`$INSTDIR\*.dll.old"
  Delete /REBOOTOK "`$INSTDIR\YunGet.exe"
  Delete /REBOOTOK "`$INSTDIR\YunGet.exe.old"
  Delete /REBOOTOK "`$INSTDIR\yunget-cli.exe"
  Delete /REBOOTOK "`$INSTDIR\yunget-cli.exe.old"
  Delete "`$INSTDIR\uninstall.exe"
  RMDir "`$INSTDIR"
  DeleteRegKey HKCU "Software\Microsoft\Windows\CurrentVersion\Uninstall\YunGet"
  System::Call 'shell32.dll::SHChangeNotify(l, l, i, i) v (0x08000000, 0, 0, 0)'
SectionEnd
"@
        [System.IO.File]::WriteAllText($nsiPath, $nsiContent, [System.Text.UTF8Encoding]::new($true))
        Push-Location $winOut
        try {
            & $makensisExe $nsiPath | Out-Null
            if ($LASTEXITCODE -ne 0) { throw "makensis failed" }
        } finally {
            Pop-Location
            Remove-Item -Force -ErrorAction SilentlyContinue $nsiPath
        }
        Write-Host "    Windows NSIS installer: $installerOut (via $makensisExe)"
    } else {
        Write-Warning "makensis.exe not found; skipped NSIS installer."
    }
    Write-Host "    Windows binary: $(Join-Path $winOut 'YunGet.exe')"
}

if ($IncludeMyGoAndroid) {
    Write-Host "==> [3/5] Building signed Release Android APKs (split ABIs + universal): $($AndroidAbis -join ', ')..."
    $androidProj = Join-Path $Root ".mygo\android"
    if (-not (Test-Path $androidProj)) {
        throw "Missing .mygo/android scaffold."
    }

    # 保留 .mygo/android/app/src/main/res/ 下已迁入的原版 2.7.48 自适应图标（mipmap-* / drawable-v24 / icon2），不再用单张 PNG 覆盖。

    $jniRoot = Join-Path $androidProj "app\src\main\jniLibs"
    if (Test-Path $jniRoot) {
        Remove-Item -Recurse -Force $jniRoot
    }

    $abiMap = @{
        "arm64-v8a"   = @{ GoArch = "arm64"; Clang = "aarch64-linux-android26-clang.cmd" }
        "armeabi-v7a" = @{ GoArch = "arm";   Clang = "armv7a-linux-androideabi26-clang.cmd" }
        "x86_64"      = @{ GoArch = "amd64"; Clang = "x86_64-linux-android26-clang.cmd" }
    }

    foreach ($abi in $AndroidAbis) {
        if (-not $abiMap.ContainsKey($abi)) { throw "Unsupported ABI: $abi" }
        $spec = $abiMap[$abi]
        $jniDir = Join-Path $jniRoot $abi
        New-Item -ItemType Directory -Force -Path $jniDir | Out-Null

        $env:GOOS = "android"
        $env:GOARCH = $spec.GoArch
        if ($abi -eq "armeabi-v7a") { $env:GOARM = "7" } else { Remove-Item Env:GOARM -ErrorAction SilentlyContinue }
        $env:CGO_ENABLED = "1"
        $env:CC = Join-Path $NdkBinDir $spec.Clang

        Write-Host "    Compiling libmygoapp.so ($abi)..."
        & $GoExe build -trimpath -buildmode=c-shared -ldflags "-s -w" -o (Join-Path $jniDir "libmygoapp.so") .
        if ($LASTEXITCODE -ne 0) { throw "android libmygoapp.so build failed ($abi)" }
        Remove-Item -Force -ErrorAction SilentlyContinue (Join-Path $jniDir "libmygoapp.h")

        $cand1 = Join-Path $AndroidNativeRoot "$abi\libturbodl_engine.so"
        $cand2 = Join-Path $Root "..\app\src\main\jniLibs\$abi\libturbodl_engine.so"
        if (Test-Path $cand1) {
            Copy-Item -Force $cand1 (Join-Path $jniDir "libturbodl_engine.so")
        } elseif (Test-Path $cand2) {
            Copy-Item -Force $cand2 (Join-Path $jniDir "libturbodl_engine.so")
        } else {
            throw "Missing libturbodl_engine.so for $abi"
        }
    }

    $gradlewBat = Join-Path $androidProj "gradlew.bat"
    if (-not (Test-Path $gradlewBat)) {
        Copy-Item -Force (Join-Path $Root "..\gradlew.bat") $gradlewBat
    }

    $env:JAVA_HOME = $JavaHome
    if ([string]::IsNullOrWhiteSpace($env:ANDROID_HOME)) {
        $env:ANDROID_HOME = "D:\Android\sdk"
    }
    $abiCsv = ($AndroidAbis -join ",")
    Push-Location $androidProj
    try {
        & .\gradlew.bat :app:assembleRelease "-PmygoVersionName=$Version" "-PmygoAbis=$abiCsv" --no-daemon
        if ($LASTEXITCODE -ne 0) { throw "gradle assembleRelease failed" }
    } finally {
        Pop-Location
    }

    $apkOutDir = Join-Path $Root "build\android"
    New-Item -ItemType Directory -Force -Path $apkOutDir | Out-Null
    Get-ChildItem -Path $apkOutDir -Filter "*.apk" -ErrorAction SilentlyContinue | Remove-Item -Force

    $relDir = Join-Path $androidProj "app\build\outputs\apk\release"
    Get-ChildItem -Path $relDir -Filter "*.apk" | ForEach-Object {
        $base = $_.Name
        $targetName = $null
        foreach ($tag in @("arm64-v8a", "armeabi-v7a", "x86_64", "universal")) {
            if ($base -match $tag) {
                $targetName = "YunGet-$Version-$tag.apk"
                break
            }
        }
        if (-not $targetName) { $targetName = $base }
        $dst = Join-Path $apkOutDir $targetName
        Copy-Item -Force $_.FullName $dst
        Write-Host "    Android APK: $dst ($([math]::Round((Get-Item $dst).Length / 1MB, 2)) MB)"
    }
}

Write-Host "==> [4/5] Packaging YunGet Link Helper browser extension..."
$extSrc = Join-Path $Root "..\website\browser-extension"
if ((Test-Path $extSrc) -and (!$WindowsOutputRoot -or $WindowsOutputRoot -eq (Join-Path $Root "build"))) {
    $extZip = Join-Path $Root "build\YunGet-Link-Helper-Extension.zip"
    if (Test-Path $extZip) { Remove-Item -Force $extZip }
    Compress-Archive -Path (Join-Path $extSrc "*") -DestinationPath $extZip -Force
    Write-Host "    Browser extension zip: $extZip"
}

Write-Host "==> [5/5] Generating SHA256SUMS.txt..."
$buildDir = if ($WindowsOutputRoot) { $WindowsOutputRoot } else { Join-Path $Root "build" }
$sumTargets = @()
if (Test-Path (Join-Path $buildDir "windows-x64\YunGet.exe")) {
    $sumTargets += Join-Path $buildDir "windows-x64\YunGet.exe"
}
Get-ChildItem -Path $buildDir -Filter "YunGet-$Version-*.exe" -ErrorAction SilentlyContinue | ForEach-Object { $sumTargets += $_.FullName }
Get-ChildItem -Path $buildDir -Filter "YunGet-$Version-*.zip" -ErrorAction SilentlyContinue | ForEach-Object { $sumTargets += $_.FullName }
if (Test-Path (Join-Path $buildDir "YunGet-Link-Helper-Extension.zip")) {
    $sumTargets += Join-Path $buildDir "YunGet-Link-Helper-Extension.zip"
}
Get-ChildItem -Path (Join-Path $buildDir "android") -Filter "YunGet-$Version-*.apk" -ErrorAction SilentlyContinue | ForEach-Object { $sumTargets += $_.FullName }

$lines = foreach ($f in $sumTargets) {
    $h = (Get-FileHash -Algorithm SHA256 -Path $f).Hash.ToLowerInvariant()
    $rel = $f.Substring($buildDir.Length).TrimStart('\').Replace('\', '/')
    "$h  $rel"
}
$sumPath = Join-Path $buildDir "SHA256SUMS.txt"
[System.IO.File]::WriteAllText($sumPath, ($lines -join "`n") + "`n", [System.Text.UTF8Encoding]::new($false))
Write-Host "    Checksums written to: $sumPath"
Write-Host "DONE."
