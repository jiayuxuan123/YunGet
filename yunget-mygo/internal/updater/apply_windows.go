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

const windowsDetachedProcess = 0x00000008

// ApplyUpdate 按安装模式应用已下载并校验的更新包（installer 直接拉起 Setup.exe，portable 解压后覆盖重启）。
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
		scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("yunget-apply-%d.cmd", pid))
		script := buildPortableApplyScript(pid, copySrc, exeDir, stageDir)
		if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
			_ = os.RemoveAll(stageDir)
			return fmt.Errorf("写入更新脚本失败: %w", err)
		}
		if !launch {
			_ = os.RemoveAll(stageDir)
			return nil
		}
		cmd := exec.Command("cmd.exe", "/C", scriptPath)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: windowsDetachedProcess | syscall.CREATE_NEW_PROCESS_GROUP,
			HideWindow:    true,
		}
		if err := cmd.Start(); err != nil {
			_ = os.Remove(scriptPath)
			_ = os.RemoveAll(stageDir)
			return fmt.Errorf("启动便携版更新脚本失败: %w", err)
		}
		if cmd.Process != nil {
			_ = cmd.Process.Release()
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
		scriptPath := filepath.Join(os.TempDir(), fmt.Sprintf("yunget-apply-exe-%d.cmd", pid))
		script := buildSingleExeApplyScript(pid, artifactPath, targetExe)
		if err := os.WriteFile(scriptPath, []byte(script), 0o644); err != nil {
			return fmt.Errorf("写入单文件更新脚本失败: %w", err)
		}
		if !launch {
			return nil
		}
		cmd := exec.Command("cmd.exe", "/C", scriptPath)
		cmd.SysProcAttr = &syscall.SysProcAttr{
			CreationFlags: windowsDetachedProcess | syscall.CREATE_NEW_PROCESS_GROUP,
			HideWindow:    true,
		}
		if err := cmd.Start(); err != nil {
			_ = os.Remove(scriptPath)
			return fmt.Errorf("启动增量更新替换脚本失败: %w", err)
		}
		if cmd.Process != nil {
			_ = cmd.Process.Release()
		}
		return nil

	default:
		return fmt.Errorf("不支持的更新模式: %q", mode)
	}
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

func buildSingleExeApplyScript(pid int, mergedExePath, targetExePath string) string {
	return fmt.Sprintf(`@echo off
chcp 65001 >nul
setlocal
set "TARGET_PID=%d"
set "SRC_EXE=%s"
set "DST_EXE=%s"
set "BAK_EXE=%s.bak"
set /a TRIES=0
:waitloop
tasklist /NH /FI "PID eq %%TARGET_PID%%" 2>nul | find "%%TARGET_PID%%" >nul
if not errorlevel 1 (
    set /a TRIES+=1
    if %%TRIES%% GEQ 40 goto swapexe
    ping -n 2 127.0.0.1 >nul
    goto waitloop
)
:swapexe
if exist "%%DST_EXE%%" copy /Y "%%DST_EXE%%" "%%BAK_EXE%%" >nul 2>&1
set /a COPY_TRIES=0
:copyloop
copy /Y "%%SRC_EXE%%" "%%DST_EXE%%" >nul 2>&1
if not errorlevel 1 goto copyok
set /a COPY_TRIES+=1
if %%COPY_TRIES%% GEQ 6 goto rollback
ping -n 2 127.0.0.1 >nul
goto copyloop
:rollback
if exist "%%BAK_EXE%%" copy /Y "%%BAK_EXE%%" "%%DST_EXE%%" >nul 2>&1
start "" "%%DST_EXE%%"
goto cleanup
:copyok
del /F /Q "%%BAK_EXE%%" >nul 2>&1
del /F /Q "%%SRC_EXE%%" >nul 2>&1
start "" "%%DST_EXE%%"
:cleanup
(goto) 2>nul & del "%%~f0"
`, pid, mergedExePath, targetExePath, targetExePath)
}

func buildPortableApplyScript(pid int, copySrc, exeDir, stageDir string) string {
	return fmt.Sprintf(`@echo off
chcp 65001 >nul
setlocal
set "TARGET_PID=%d"
set "SRC_DIR=%s"
set "DST_DIR=%s"
set "STAGE_DIR=%s"
set /a TRIES=0
:waitloop
tasklist /NH /FI "PID eq %%TARGET_PID%%" 2>nul | find "%%TARGET_PID%%" >nul
if not errorlevel 1 (
    set /a TRIES+=1
    if %%TRIES%% GEQ 40 goto copyfiles
    ping -n 2 127.0.0.1 >nul
    goto waitloop
)
:copyfiles
xcopy /E /Y /I "%%SRC_DIR%%\*" "%%DST_DIR%%\" >nul
start "" "%%DST_DIR%%\YunGet.exe"
rmdir /S /Q "%%STAGE_DIR%%" >nul 2>&1
(goto) 2>nul & del "%%~f0"
`, pid, copySrc, exeDir, stageDir)
}
