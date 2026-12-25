//go:build linux

package shortcut

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLinuxDesktopEntry(t *testing.T) {
	opts, target := shortcutFixture(t)
	path, err := Create(opts)
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	content := string(data)
	if !strings.Contains(content, "Exec="+execFieldArg(target)+"\n") || !strings.Contains(content, "Icon=") {
		t.Fatalf("desktop entry fields are wrong:\n%s", content)
	}
	info, _ := os.Stat(path)
	if info.Mode().Perm()&0o111 == 0 {
		t.Fatalf("desktop file is not executable: %v", info.Mode())
	}
	if _, err := os.Stat(filepath.Join(opts.StateDir, "ssh-tunnel-icon.svg")); err != nil {
		t.Fatalf("shortcut icon was not written: %v", err)
	}
}

func TestLinuxDesktopHelpers(t *testing.T) {
	if got := userDirsDesktop(`XDG_DESKTOP_DIR="$HOME/桌面"`, "/home/u"); got != "/home/u/桌面" {
		t.Fatalf("user-dirs parser = %q", got)
	}
	if got := execFieldArg(`/home/a b/"q"$x`); got != `"/home/a b/\"q\"\$x"` {
		t.Fatalf("exec field escaping = %s", got)
	}
}
