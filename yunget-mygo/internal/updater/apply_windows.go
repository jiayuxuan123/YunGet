//go:build windows

package updater

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"time"
)

const (
	windowsDetachedProcess = 0x00000008
	windowsCreateNoWindow  = 0x08000000
)

// ApplyUpdate 按安装模式应用已下载并校验的更新包（installer 直接拉起 Setup.exe，portable/single_exe 由后台 PowerShell 进程精准等待退出并替换重启）。
func ApplyUpdate(mode, artifactPath string) error {
	exe, err := os.Executable()
	if err != nil {
		return fmt.Errorf("获取当前程序路径失败: %w", err)
	}
	return applyUpdateInDir(mode, artifactPath, filepath.Dir(exe), os.Getpid(), true)
}

func applyUpdateInDir(mode, artifactPath, exeDir string, pid int, launch bool) error {
	info, err := os.Stat(artifactPath)
	if err != nil || info.IsDir() {
		return fmt.Errorf("更新文件不存在: %s", artifactPath)
	}
	switch strings.ToLower(strings.TrimSpace(mode)) {
	case InstallModeInstaller:
		if !launch {
			return nil
		}
		cmd := exec.Command(artifactPath)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: windowsDetachedProcess | syscall.CREATE_NEW_PROCESS_GROUP,
		}
		if err := cmd.Start(); err != nil {
			return fmt.Errorf("启动安装程序失败: %w", err)
		}
		if cmd.Process != nil {
			_ = cmd.Process.Release()
		}
		return nil

	case InstallModePortable:
		if strings.TrimSpace(exeDir) == "" {
			return errors.New("目标程序目录为空")
		}
		stageDir := filepath.Join(os.TempDir(), fmt.Sprintf("yunget-stage-%d-%d", pid, time.Now().UnixNano()))
		if err := ExtractZipSafe(artifactPath, stageDir); err != nil {
			_ = os.RemoveAll(stageDir)
			return fmt.Errorf("解压更新包失败: %w", err)
		}
		copySrc, err := findPortableSourceDir(stageDir)
		if err != nil {
			_ = os.RemoveAll(stageDir)
			return err
		}
		scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("yunget-apply-%d.ps1", pid))
		logPath := filepath.Join(os.TempDir(), "yunget-updates", "apply.log")
		script := buildPortableApplyScript(pid, copySrc, exeDir, stageDir, logPath, true)
		if err := writeUTF8BOMFile(scriptPath, script); err != nil {
			_ = os.RemoveAll(stageDir)
			return fmt.Errorf("写入更新脚本失败: %w", err)
		}
		if !launch {
			_ = os.RemoveAll(stageDir)
			return nil
		}
		if err := startHiddenPowerShellScript(scriptPath); err != nil {
			_ = os.Remove(scriptPath)
			_ = os.RemoveAll(stageDir)
			return fmt.Errorf("启动便携版更新脚本失败: %w", err)
		}
		return nil

	case InstallModeSingleExe:
		if strings.TrimSpace(exeDir) == "" {
			return errors.New("目标程序目录为空")
		}
		targetExe := filepath.Join(exeDir, "YunGet.exe")
		if curExe, exeErr := os.Executable(); exeErr == nil && strings.TrimSpace(curExe) != "" && strings.EqualFold(filepath.Dir(curExe), exeDir) {
			targetExe = curExe
		}
		scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("yunget-apply-exe-%d.ps1", pid))
		logPath := filepath.Join(os.TempDir(), "yunget-updates", "apply.log")
		script := buildSingleExeApplyScript(pid, artifactPath, targetExe, logPath, true)
		if err := writeUTF8BOMFile(scriptPath, script); err != nil {
			return fmt.Errorf("写入单文件更新脚本失败: %w", err)
		}
		if !launch {
			return nil
		}
		if err := startHiddenPowerShellScript(scriptPath); err != nil {
			_ = os.Remove(scriptPath)
			return fmt.Errorf("启动增量更新替换脚本失败: %w", err)
		}
		return nil

	default:
		return fmt.Errorf("不支持的更新模式: %q", mode)
	}
}

func resolveWindowsPowerShell() string {
	if sysRoot := strings.TrimSpace(os.Getenv("SystemRoot")); sysRoot != "" {
		candidate := filepath.Join(sysRoot, "System32", "WindowsPowerShell", "v1.0", "powershell.exe")
		if _, err := os.Stat(candidate); err == nil {
			return candidate
		}
	}
	return "powershell.exe"
}

func startHiddenPowerShellScript(scriptPath string) error {
	psExe := resolveWindowsPowerShell()
	cmd := exec.Command(
		psExe,
		"-NoLogo",
		"-NoProfile",
		"-NonInteractive",
		"-ExecutionPolicy", "Bypass",
		"-WindowStyle", "Hidden",
		"-File", scriptPath,
	)
	// 严禁使用 DETACHED_PROCESS + cmd 管道（会导致子进程无控制台句柄挂死）；
	// 改用 CREATE_NO_WINDOW 启动独立 PowerShell 进程，直接通过内核句柄 WaitForExit 等待旧进程退出。
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: windowsCreateNoWindow | syscall.CREATE_NEW_PROCESS_GROUP,
		HideWindow:    true,
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	if cmd.Process != nil {
		_ = cmd.Process.Release()
	}
	return nil
}

func writeUTF8BOMFile(path, content string) error {
	bom := []byte{0xEF, 0xBB, 0xBF}
	data := append(bom, []byte(content)...)
	return os.WriteFile(path, data, 0o644)
}

func psQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "''") + "'"
}

func findPortableSourceDir(stageDir string) (string, error) {
	if hasExe(stageDir, "YunGet.exe") {
		return stageDir, nil
	}
	entries, err := os.ReadDir(stageDir)
	if err == nil {
		for _, e := range entries {
			if e.IsDir() {
				sub := filepath.Join(stageDir, e.Name())
				if hasExe(sub, "YunGet.exe") {
					return sub, nil
				}
			}
		}
	}
	return "", errors.New("更新压缩包内未包含 YunGet.exe")
}

func hasExe(dir, targetName string) bool {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return false
	}
	for _, e := range entries {
		if !e.IsDir() && strings.EqualFold(e.Name(), targetName) {
			return true
		}
	}
	return false
}

func buildSingleExeApplyScript(pid int, mergedExePath, targetExePath, logPath string, relaunch bool) string {
	relaunchStr := "$false"
	if relaunch {
		relaunchStr = "$true"
	}
	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$targetPid = %d
$srcExe = %s
$dstExe = %s
$dstDir = Split-Path -Parent $dstExe
$bakExe = $dstExe + '.bak'
$oldExe = $dstExe + '.old'
$logPath = %s
$relaunch = %s

function Write-ApplyLog([string]$msg) {
    try {
        $dir = Split-Path -Parent $logPath
        if ($dir -and -not (Test-Path -LiteralPath $dir)) {
            New-Item -ItemType Directory -Path $dir -Force | Out-Null
        }
        $ts = Get-Date -Format 'yyyy-MM-dd HH:mm:ss.fff'
        Add-Content -LiteralPath $logPath -Value "[$ts] [single_exe] $msg" -Encoding UTF8
    } catch {}
}

Write-ApplyLog "start pid=$targetPid src=$srcExe dst=$dstExe"

try {
    $proc = [System.Diagnostics.Process]::GetProcessById($targetPid)
    if ($proc -and -not $proc.HasExited) {
        [void]$proc.WaitForExit(30000)
    }
} catch {}

Start-Sleep -Milliseconds 300

$swapped = $false
$lastErr = ''
try {
    if (Test-Path -LiteralPath $dstExe) {
        Copy-Item -LiteralPath $dstExe -Destination $bakExe -Force -ErrorAction SilentlyContinue
    }
} catch {}

for ($i = 0; $i -lt 15; $i++) {
    try {
        if (Test-Path -LiteralPath $oldExe) {
            Remove-Item -LiteralPath $oldExe -Force -ErrorAction SilentlyContinue
        }
        try {
            Copy-Item -LiteralPath $srcExe -Destination $dstExe -Force
        } catch {
            if (Test-Path -LiteralPath $dstExe) {
                Move-Item -LiteralPath $dstExe -Destination $oldExe -Force
            }
            Copy-Item -LiteralPath $srcExe -Destination $dstExe -Force
        }
        $srcLen = (Get-Item -LiteralPath $srcExe).Length
        $dstLen = (Get-Item -LiteralPath $dstExe).Length
        if ($srcLen -gt 0 -and $srcLen -eq $dstLen) {
            $swapped = $true
            break
        }
        $lastErr = "size mismatch src=$srcLen dst=$dstLen"
    } catch {
        $lastErr = $_.Exception.Message
    }
    Start-Sleep -Milliseconds 400
}

if ($swapped) {
    Write-ApplyLog "swap ok dst=$dstExe"
    Remove-Item -LiteralPath $bakExe -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $oldExe -Force -ErrorAction SilentlyContinue
    Remove-Item -LiteralPath $srcExe -Force -ErrorAction SilentlyContinue
} else {
    Write-ApplyLog "swap failed: $lastErr"
    if (Test-Path -LiteralPath $bakExe) {
        try {
            Copy-Item -LiteralPath $bakExe -Destination $dstExe -Force -ErrorAction SilentlyContinue
        } catch {}
    }
}

if ($relaunch -and (Test-Path -LiteralPath $dstExe)) {
    try {
        Start-Process -FilePath $dstExe -WorkingDirectory $dstDir
        Write-ApplyLog "relaunched $dstExe"
    } catch {
        Write-ApplyLog "relaunch failed: $($_.Exception.Message)"
    }
}

Remove-Item -LiteralPath $PSCommandPath -Force -ErrorAction SilentlyContinue
`, pid, psQuote(mergedExePath), psQuote(targetExePath), psQuote(logPath), relaunchStr)
}

func buildPortableApplyScript(pid int, copySrc, exeDir, stageDir, logPath string, relaunch bool) string {
	relaunchStr := "$false"
	if relaunch {
		relaunchStr = "$true"
	}
	return fmt.Sprintf(`$ErrorActionPreference = 'Stop'
$targetPid = %d
$srcDir = %s
$dstDir = %s
$stageDir = %s
$dstExe = Join-Path $dstDir 'YunGet.exe'
$logPath = %s
$relaunch = %s

function Write-ApplyLog([string]$msg) {
    try {
        $dir = Split-Path -Parent $logPath
        if ($dir -and -not (Test-Path -LiteralPath $dir)) {
            New-Item -ItemType Directory -Path $dir -Force | Out-Null
        }
        $ts = Get-Date -Format 'yyyy-MM-dd HH:mm:ss.fff'
        Add-Content -LiteralPath $logPath -Value "[$ts] [portable] $msg" -Encoding UTF8
    } catch {}
}

Write-ApplyLog "start pid=$targetPid src=$srcDir dst=$dstDir"

try {
    $proc = [System.Diagnostics.Process]::GetProcessById($targetPid)
    if ($proc -and -not $proc.HasExited) {
        [void]$proc.WaitForExit(30000)
    }
} catch {}

Start-Sleep -Milliseconds 300

$copied = $false
$lastErr = ''
for ($i = 0; $i -lt 15; $i++) {
    try {
        Get-ChildItem -LiteralPath $srcDir -Force | ForEach-Object {
            Copy-Item -LiteralPath $_.FullName -Destination $dstDir -Recurse -Force
        }
        $copied = $true
        break
    } catch {
        $lastErr = $_.Exception.Message
    }
    Start-Sleep -Milliseconds 400
}

if ($copied) {
    Write-ApplyLog "copy ok dst=$dstDir"
} else {
    Write-ApplyLog "copy failed: $lastErr"
}

if ($relaunch -and (Test-Path -LiteralPath $dstExe)) {
    try {
        Start-Process -FilePath $dstExe -WorkingDirectory $dstDir
        Write-ApplyLog "relaunched $dstExe"
    } catch {
        Write-ApplyLog "relaunch failed: $($_.Exception.Message)"
    }
}

Remove-Item -LiteralPath $stageDir -Recurse -Force -ErrorAction SilentlyContinue
Remove-Item -LiteralPath $PSCommandPath -Force -ErrorAction SilentlyContinue
`, pid, psQuote(copySrc), psQuote(exeDir), psQuote(stageDir), psQuote(logPath), relaunchStr)
}
