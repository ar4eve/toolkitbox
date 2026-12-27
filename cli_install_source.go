package main

import (
	"os"
	"path/filepath"
	"strings"
)

type installSourceInfo struct {
	Method string
	Exe    string
	Update string
}

// classifyInstallSource maps an executable path to the likely install method
// and the matching update command. It is intentionally heuristic: it only
// gives the user a helpful next step and never runs an upgrade.
func classifyInstallSource(exe string) installSourceInfo {
	norm := strings.ToLower(strings.ReplaceAll(filepath.ToSlash(exe), "\\", "/"))
	info := installSourceInfo{Exe: exe}
	switch {
	case strings.Contains(norm, "/cellar/"), strings.Contains(norm, "/homebrew/"), strings.Contains(norm, "/linuxbrew/"):
		info.Method = "Homebrew"
		info.Update = "brew update && brew upgrade ar4eve/toolkitbox/toolkitbox"
	case strings.Contains(norm, "/scoop/apps/"):
		info.Method = "Scoop"
		info.Update = "scoop update toolkitbox"
	case strings.Contains(norm, "/go/bin/"), strings.Contains(norm, "/gopath/bin/"):
		info.Method = "go install"
		info.Update = "go install github.com/ar4eve/toolkitbox@latest"
	case strings.Contains(norm, "/.local/bin/"):
		info.Method = "install script or manual binary"
		info.Update = "curl -fsSL https://github.com/ar4eve/toolkitbox/releases/latest/download/install.sh | sh"
	case strings.Contains(norm, "/usr/bin/"), strings.Contains(norm, "/usr/local/bin/"):
		info.Method = "system package or manual install"
		info.Update = "download the latest release or Linux package and reinstall"
	default:
		info.Method = "manual or direct binary"
		info.Update = "download the latest release from https://github.com/ar4eve/toolkitbox/releases"
	}
	return info
}

func detectInstallSource() installSourceInfo {
	exe, err := os.Executable()
	if err != nil {
		return installSourceInfo{Method: "unknown", Update: "see https://ar4eve.github.io/toolkitbox/quickstart.html#updating"}
	}
	if resolved, err := filepath.EvalSymlinks(exe); err == nil {
		exe = resolved
	}
	return classifyInstallSource(exe)
}
