//go:build darwin

package shortcut

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
)

const bundleIdentifier = "com.ssh-tunnel.desktop-shortcut"

func create(opts Options) (string, error) {
	desktop := opts.DesktopDir
	var err error
	if desktop == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			return "", err
		}
		desktop = filepath.Join(home, "Desktop")
	} else {
		desktop, err = filepath.Abs(desktop)
		if err != nil {
			return "", err
		}
	}
	if err := os.MkdirAll(desktop, 0o700); err != nil {
		return "", err
	}

	appPath := filepath.Join(desktop, "SSH-Tunnel.app")
	infoPath := filepath.Join(appPath, "Contents", "Info.plist")
	if data, err := os.ReadFile(infoPath); err == nil {
		if !strings.Contains(string(data), bundleIdentifier) {
			return "", errors.New("SSH-Tunnel.app already exists and was not created by ssh-tunnel")
		}
	} else if _, err := os.Stat(appPath); err == nil {
		return "", errors.New("SSH-Tunnel.app already exists and is not managed by ssh-tunnel")
	}

	macOSDir := filepath.Join(appPath, "Contents", "MacOS")
	if err := os.MkdirAll(macOSDir, 0o755); err != nil {
		return "", err
	}
	infoPlist := `<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>CFBundleExecutable</key><string>SSH-Tunnel</string>
  <key>CFBundleIdentifier</key><string>` + bundleIdentifier + `</string>
  <key>CFBundleName</key><string>SSH-Tunnel</string>
  <key>CFBundleDisplayName</key><string>SSH-Tunnel</string>
  <key>CFBundlePackageType</key><string>APPL</string>
  <key>CFBundleVersion</key><string>1.0</string>
  <key>LSUIElement</key><true/>
</dict>
</plist>
`
	if err := os.WriteFile(infoPath, []byte(infoPlist), 0o644); err != nil {
		return "", err
	}
	launcher := "#!/bin/sh\nexec " + shellQuote(opts.TargetExe) + " \"$@\"\n"
	launcherPath := filepath.Join(macOSDir, "SSH-Tunnel")
	if err := writeExecutable(launcherPath, []byte(launcher)); err != nil {
		return "", err
	}
	return appPath, nil
}
