package sidecar

import (
	"path/filepath"

	"github.com/jiayuxuan123/yunget-mygo/internal/extkernel"
)

// Aria2SidecarConfig returns a minimal Sidecar config descriptor for an aria2 adapter process.
func Aria2SidecarConfig(dataDir, adapterBin string, args []string) Config {
	return Config{
		PluginID:       "engine.aria2-sidecar",
		Command:        adapterBin,
		Args:           args,
		WorkDir:        filepath.Join(dataDir, "sidecar", "aria2"),
		AllowedEnvKeys: []string{"PATH"},
		MaxRestarts:    3,
	}
}

// YtDlpSidecarConfig returns a minimal Sidecar config descriptor for a yt-dlp adapter process.
func YtDlpSidecarConfig(dataDir, adapterBin string, args []string) Config {
	return Config{
		PluginID:       "engine.ytdlp-sidecar",
		Command:        adapterBin,
		Args:           args,
		WorkDir:        filepath.Join(dataDir, "sidecar", "ytdlp"),
		AllowedEnvKeys: []string{"PATH"},
		MaxRestarts:    3,
	}
}

// NewAria2Supervisor constructs a supervised aria2 Sidecar adapter gated by CapabilityGranter.
func NewAria2Supervisor(dataDir, adapterBin string, args []string, granter *extkernel.CapabilityGranter) *Supervisor {
	return NewSupervisor(Aria2SidecarConfig(dataDir, adapterBin, args), granter)
}

// NewYtDlpSupervisor constructs a supervised yt-dlp Sidecar adapter gated by CapabilityGranter.
func NewYtDlpSupervisor(dataDir, adapterBin string, args []string, granter *extkernel.CapabilityGranter) *Supervisor {
	return NewSupervisor(YtDlpSidecarConfig(dataDir, adapterBin, args), granter)
}
