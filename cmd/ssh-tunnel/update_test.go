package main

import (
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func TestCleanRestartEnvStripsOnlyHelperKeys(t *testing.T) {
	env := []string{
		"PATH=/bin",
		restartEnvToken + "=secret-token",
		restartEnvArgs + `=["a"]`,
		"SSH_TUNNEL_LANG=en-US",
	}
	got := strings.Join(cleanRestartEnv(env), "|")
	if strings.Contains(got, restartEnvPrefix) || !strings.Contains(got, "PATH=/bin") || !strings.Contains(got, "SSH_TUNNEL_LANG=en-US") {
		t.Fatalf("unexpected cleaned env: %s", got)
	}
}

func TestRunRestartLauncherStartsCleanTarget(t *testing.T) {
	if runtime.GOOS == "windows" {
		// Building a tiny target once keeps argument assertions exact.
		dir := t.TempDir()
		src := filepath.Join(dir, "target.go")
		srcText := "package main\nimport (\"encoding/json\";\"os\")\nfunc main(){ b,_ := json.Marshal(os.Args[1:]); _ = os.WriteFile(os.Getenv(\"TARGET_MARKER\"), b, 0600) }\n"
		if err := os.WriteFile(src, []byte(srcText), 0o600); err != nil {
			t.Fatal(err)
		}
		exe := filepath.Join(dir, "target.exe")
		runGoBuild(t, src, exe)
		runRestartLauncherFixture(t, exe)
		return
	}
	dir := t.TempDir()
	exe := filepath.Join(dir, "target")
	srcText := "#!/bin/sh\nprintf '%s\\n' \"$@\" > \"$TARGET_MARKER\"\n"
	if err := os.WriteFile(exe, []byte(srcText), 0o755); err != nil {
		t.Fatal(err)
	}
	runRestartLauncherFixture(t, exe)
}

func TestRestartLauncherRejectsWrongToken(t *testing.T) {
	t.Setenv(restartEnvToken, "expected-token")
	if err := runRestartLauncher([]string{"wrong-token"}); err == nil {
		t.Fatal("helper accepted a wrong token")
	}
}
