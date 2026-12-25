// Package shortcut creates a desktop shortcut for the current user.
package shortcut

import (
	"errors"
	"os"
	"path/filepath"
	"strings"

	"ssh-tunnel/internal/i18n"
)

type Options struct {
	TargetExe  string
	DesktopDir string
	StateDir   string
	IconSVG    []byte
}

func Create(opts Options) (string, error) {
	exe := opts.TargetExe
	if exe == "" {
		var err error
		exe, err = os.Executable()
		if err != nil {
			return "", i18n.E("err.shortcut_create_failed", err)
		}
	}
	exe, err := filepath.Abs(exe)
	if err != nil {
		return "", i18n.E("err.shortcut_create_failed", err)
	}
	if strings.HasSuffix(strings.ToLower(exe), ".old") {
		trimmed := exe[:len(exe)-4]
		if info, statErr := os.Stat(trimmed); statErr == nil && info.Mode().IsRegular() {
			exe = trimmed
		}
	}
	if strings.ContainsAny(exe, "\x00\r\n") {
		return "", i18n.E("err.shortcut_create_failed", errors.New("invalid executable path"))
	}
	info, err := os.Stat(exe)
	if err != nil || !info.Mode().IsRegular() {
		if err == nil {
			err = errors.New("target is not a regular file")
		}
		return "", i18n.E("err.shortcut_create_failed", err)
	}
	opts.TargetExe = exe

	path, err := create(opts)
	if err != nil {
		return "", i18n.E("err.shortcut_create_failed", err)
	}
	return path, nil
}

func writeExecutable(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o755); err != nil {
		return err
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return err
	}
	return os.Chmod(path, 0o755)
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'"
}
