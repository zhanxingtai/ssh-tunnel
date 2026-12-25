//go:build darwin

package shortcut

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDarwinAppShortcut(t *testing.T) {
	opts, target := shortcutFixture(t)
	path, err := Create(opts)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.ReadFile(filepath.Join(path, "Contents", "Info.plist"))
	if err != nil || !bytes.Contains(info, []byte(bundleIdentifier)) {
		t.Fatalf("Info.plist invalid: %v", err)
	}
	launcherPath := filepath.Join(path, "Contents", "MacOS", "SSH-Tunnel")
	launcher, err := os.ReadFile(launcherPath)
	if err != nil || !strings.Contains(string(launcher), shellQuote(target)) {
		t.Fatalf("launcher does not quote target: %s (%v)", launcher, err)
	}
	st, _ := os.Stat(launcherPath)
	if st.Mode().Perm()&0o111 == 0 {
		t.Fatalf("launcher is not executable: %v", st.Mode())
	}
}
