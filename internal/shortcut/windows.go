//go:build windows

package shortcut

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

const powershellShortcutScript = `
$ErrorActionPreference = 'Stop'
$target = $env:SSH_TUNNEL_SHORTCUT_TARGET
$shortcutPath = $env:SSH_TUNNEL_SHORTCUT_PATH
if ([string]::IsNullOrWhiteSpace($shortcutPath)) {
    $desktop = [Environment]::GetFolderPath('Desktop')
    if ([string]::IsNullOrWhiteSpace($desktop)) { throw 'Cannot locate the current user Desktop folder' }
    $shortcutPath = Join-Path $desktop 'SSH-Tunnel.lnk'
}
$ws = New-Object -ComObject WScript.Shell
$sc = $ws.CreateShortcut($shortcutPath)
$sc.TargetPath = $target
$sc.WorkingDirectory = [System.IO.Path]::GetDirectoryName($target)
$sc.IconLocation = $target + ',0'
$sc.Description = 'SSH-Tunnel'
$sc.Save()
[Console]::OutputEncoding = [System.Text.Encoding]::UTF8
Write-Output $shortcutPath
`

func create(opts Options) (string, error) {
	linkPath := ""
	if opts.DesktopDir != "" {
		dir, err := filepath.Abs(opts.DesktopDir)
		if err != nil {
			return "", err
		}
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return "", err
		}
		linkPath = filepath.Join(dir, "SSH-Tunnel.lnk")
	}

	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-WindowStyle", "Hidden", "-Command", powershellShortcutScript)
	hideCommandWindow(cmd)
	cmd.Env = append(os.Environ(),
		"SSH_TUNNEL_SHORTCUT_TARGET="+opts.TargetExe,
		"SSH_TUNNEL_SHORTCUT_PATH="+linkPath,
	)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		detail := strings.TrimSpace(stderr.String())
		if detail != "" {
			return "", &commandError{err: err, detail: detail}
		}
		return "", err
	}
	created := strings.TrimSpace(strings.TrimPrefix(stdout.String(), "\uFEFF"))
	if linkPath != "" {
		created = linkPath
	}
	if created == "" {
		return "", os.ErrNotExist
	}
	if _, err := os.Stat(created); err != nil {
		return "", err
	}
	return created, nil
}

type commandError struct {
	err    error
	detail string
}

func (e *commandError) Error() string { return e.err.Error() + ": " + e.detail }
func (e *commandError) Unwrap() error { return e.err }
