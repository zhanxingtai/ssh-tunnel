//go:build windows

package shortcut

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestWindowsShortcutTargetPath(t *testing.T) {
	opts, target := shortcutFixture(t)
	path, err := Create(opts)
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("powershell.exe", "-NoProfile", "-NonInteractive", "-Command",
		"$ws = New-Object -ComObject WScript.Shell; $s = $ws.CreateShortcut($env:LNK_PATH); [Console]::OutputEncoding = [System.Text.Encoding]::UTF8; Write-Output $s.TargetPath")
	cmd.Env = append(os.Environ(), "LNK_PATH="+path)
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("read shortcut target: %v", err)
	}
	got := strings.TrimSpace(strings.TrimPrefix(string(out), "\uFEFF"))
	if !strings.EqualFold(filepath.Clean(got), filepath.Clean(target)) {
		t.Fatalf("shortcut target = %q, want %q", got, target)
	}
}
