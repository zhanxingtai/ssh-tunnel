package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

func runGoBuild(t *testing.T, src, out string) {
	t.Helper()
	cmd := exec.Command("go", "build", "-o", out, src)
	if b, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("go build target failed: %v\n%s", err, b)
	}
}

func runRestartLauncherFixture(t *testing.T, target string) {
	t.Helper()
	dir := t.TempDir()
	marker := filepath.Join(dir, "marker file.json")
	logPath := filepath.Join(dir, "restart.log")

	// Use an already-exited child PID as the parent PID that has completed exit.
	var finished *exec.Cmd
	if runtime.GOOS == "windows" {
		finished = exec.Command("cmd.exe", "/c", "exit", "0")
	} else {
		finished = exec.Command("sh", "-c", "exit 0")
	}
	if err := finished.Start(); err != nil {
		t.Fatal(err)
	}
	pid := finished.Process.Pid
	_ = finished.Wait()

	wantArgs := []string{"hello world", "--config", filepath.Join(dir, "config file.json")}
	argsJSON, _ := json.Marshal(wantArgs)
	t.Setenv("TARGET_MARKER", marker)
	t.Setenv(restartEnvToken, "valid-test-token")
	t.Setenv(restartEnvParentPID, jsonNumber(pid))
	t.Setenv(restartEnvTarget, target)
	t.Setenv(restartEnvArgs, string(argsJSON))
	t.Setenv(restartEnvWorkDir, dir)
	t.Setenv(restartEnvLog, logPath)

	if err := runRestartLauncher([]string{"valid-test-token"}); err != nil {
		t.Fatalf("runRestartLauncher failed: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		data, err := os.ReadFile(marker)
		if err == nil && len(data) > 0 {
			text := string(data)
			if runtime.GOOS == "windows" {
				var got []string
				if json.Unmarshal(data, &got) == nil && strings.Join(got, "|") == strings.Join(wantArgs, "|") {
					time.Sleep(200 * time.Millisecond)
					return
				}
			} else {
				lines := strings.Split(strings.TrimRight(text, "\n"), "\n")
				if strings.Join(lines, "|") == strings.Join(wantArgs, "|") {
					time.Sleep(200 * time.Millisecond)
					return
				}
			}
			t.Fatalf("target received wrong args: %q", text)
		}
		time.Sleep(50 * time.Millisecond)
	}
	b, _ := os.ReadFile(logPath)
	t.Fatalf("target marker was not written; restart log:\n%s", b)
}

func jsonNumber(n int) string {
	b, _ := json.Marshal(n)
	return string(b)
}
