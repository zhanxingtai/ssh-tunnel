package shortcut

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func shortcutFixture(t *testing.T) (opts Options, target string) {
	t.Helper()
	root := t.TempDir()
	targetDir := filepath.Join(root, "target dir's 中文")
	if err := os.MkdirAll(targetDir, 0o755); err != nil {
		t.Fatal(err)
	}
	targetName := "my ssh-tunnel"
	if runtime.GOOS == "windows" {
		targetName += ".exe"
	}
	target = filepath.Join(targetDir, targetName)
	if err := os.WriteFile(target, []byte("fake executable"), 0o755); err != nil {
		t.Fatal(err)
	}
	desktop := filepath.Join(root, "desktop 桌面's")
	return Options{
		TargetExe:  target,
		DesktopDir: desktop,
		StateDir:   filepath.Join(root, "state"),
		IconSVG:    []byte("<svg xmlns=\"http://www.w3.org/2000/svg\"></svg>\n"),
	}, target
}

func TestCreateShortcutInCustomDesktop(t *testing.T) {
	opts, _ := shortcutFixture(t)
	path, err := Create(opts)
	if err != nil {
		t.Fatalf("create shortcut: %v", err)
	}
	if filepath.Dir(path) != opts.DesktopDir {
		t.Fatalf("shortcut was not placed in the user desktop: %s", path)
	}
	wantBase := map[string]string{
		"windows": "SSH-Tunnel.lnk",
		"linux":   "SSH-Tunnel.desktop",
		"darwin":  "SSH-Tunnel.app",
	}[runtime.GOOS]
	if filepath.Base(path) != wantBase {
		t.Fatalf("shortcut name = %s, want %s", filepath.Base(path), wantBase)
	}
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("shortcut does not exist: %v", err)
	}

	again, err := Create(opts)
	if err != nil || again != path {
		t.Fatalf("second shortcut creation failed: %q %v", again, err)
	}
}

func TestShellQuote(t *testing.T) {
	if got := shellQuote(`/tmp/it's`); got != `'/tmp/it'\''s'` {
		t.Fatalf("shell quote = %s", got)
	}
}
