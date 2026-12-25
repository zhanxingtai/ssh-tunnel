//go:build linux

package shortcut

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

func create(opts Options) (string, error) {
	desktop, err := desktopDir(opts.DesktopDir)
	if err != nil {
		return "", err
	}
	if err := os.MkdirAll(desktop, 0o700); err != nil {
		return "", err
	}

	iconLine := ""
	if len(opts.IconSVG) > 0 && opts.StateDir != "" {
		if err := os.MkdirAll(opts.StateDir, 0o700); err != nil {
			return "", err
		}
		iconPath := filepath.Join(opts.StateDir, "ssh-tunnel-icon.svg")
		if err := os.WriteFile(iconPath, opts.IconSVG, 0o644); err != nil {
			return "", err
		}
		iconLine = "Icon=" + desktopValue(iconPath) + "\n"
	}

	content := "[Desktop Entry]\n" +
		"Type=Application\n" +
		"Version=1.0\n" +
		"Name=SSH-Tunnel\n" +
		"Comment=SSH Tunnel Manager\n" +
		"Exec=" + execFieldArg(opts.TargetExe) + "\n" +
		"Terminal=false\n" +
		"Categories=Network;Utility;\n" +
		"StartupNotify=false\n" +
		iconLine

	path := filepath.Join(desktop, "SSH-Tunnel.desktop")
	if err := writeExecutable(path, []byte(content)); err != nil {
		return "", err
	}
	if gio, err := exec.LookPath("gio"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		_ = exec.CommandContext(ctx, gio, "set", path, "metadata::trusted", "true").Run()
		cancel()
	}
	return path, nil
}

func desktopDir(override string) (string, error) {
	if override != "" {
		return filepath.Abs(override)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	if tool, err := exec.LookPath("xdg-user-dir"); err == nil {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		out, runErr := exec.CommandContext(ctx, tool, "DESKTOP").Output()
		cancel()
		if runErr == nil {
			if dir := strings.TrimSpace(string(out)); dir != "" && !strings.ContainsAny(dir, "\r\n\x00") {
				return dir, nil
			}
		}
	}
	if data, err := os.ReadFile(filepath.Join(home, ".config", "user-dirs.dirs")); err == nil {
		if dir := userDirsDesktop(string(data), home); dir != "" {
			return dir, nil
		}
	}
	return filepath.Join(home, "Desktop"), nil
}

func userDirsDesktop(content, home string) string {
	for _, line := range strings.Split(content, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "XDG_DESKTOP_DIR=") {
			continue
		}
		value := strings.TrimSpace(strings.TrimPrefix(line, "XDG_DESKTOP_DIR="))
		value = strings.Trim(value, `"`)
		value = strings.ReplaceAll(value, "$HOME", home)
		if value != "" && !strings.ContainsAny(value, "\r\n\x00") {
			return value
		}
	}
	return ""
}

func execFieldArg(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, "`", "\\`", "$", `\$`)
	return `"` + r.Replace(s) + `"`
}

func desktopValue(s string) string {
	r := strings.NewReplacer(`\`, `\\`, " ", `\s`, "\t", `\t`, "\n", `\n`)
	return r.Replace(s)
}
