package main

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"time"

	"ssh-tunnel/internal/gui"
	"ssh-tunnel/internal/manager"
)

const (
	restartLauncherCommand = "__restart-launcher"
	restartEnvPrefix       = "SSH_TUNNEL_RESTART_"
	restartEnvToken        = restartEnvPrefix + "TOKEN"
	restartEnvParentPID    = restartEnvPrefix + "PARENT_PID"
	restartEnvTarget       = restartEnvPrefix + "TARGET"
	restartEnvArgs         = restartEnvPrefix + "ARGS"
	restartEnvWorkDir      = restartEnvPrefix + "WORKDIR"
	restartEnvLog          = restartEnvPrefix + "LOG"
)

// prepareRestartHelper copies the currently running binary into a private
// helper path at startup, before any update replaces the executable on disk.
func prepareRestartHelper(cfgPath string) string {
	src, err := os.Executable()
	if err != nil {
		return ""
	}
	dst := restartHelperPath(cfgPath, os.Getpid())
	if err := copyHelperExecutable(src, dst); err != nil {
		return ""
	}
	cleanupStaleRestartHelpers(filepath.Dir(cfgPath), dst)
	return dst
}

func restartHelperPath(cfgPath string, pid int) string {
	name := fmt.Sprintf("restart-helper-%d", pid)
	if runtime.GOOS == "windows" {
		name += ".exe"
	}
	return filepath.Join(filepath.Dir(cfgPath), name)
}

func copyHelperExecutable(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	tmp := dst + ".tmp"
	out, err := os.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o755)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil || closeErr != nil {
		os.Remove(tmp)
		if copyErr != nil {
			return copyErr
		}
		return closeErr
	}
	if err := os.Chmod(tmp, 0o755); err != nil {
		os.Remove(tmp)
		return err
	}
	_ = os.Remove(dst)
	if err := os.Rename(tmp, dst); err != nil {
		os.Remove(tmp)
		return err
	}
	return nil
}

func cleanupStaleRestartHelpers(dir, keep string) {
	matches, err := filepath.Glob(filepath.Join(dir, "restart-helper-*"))
	if err != nil {
		return
	}
	for _, path := range matches {
		if path != keep {
			_ = os.Remove(path)
		}
	}
}

func randomRestartToken() string {
	var b [16]byte
	if _, err := rand.Read(b[:]); err == nil {
		return hex.EncodeToString(b[:])
	}
	return strconv.FormatInt(time.Now().UnixNano(), 16)
}

func startRestartAfterExit(helperPath, cfgPath, runtimeFile string, mgr *manager.Manager) error {
	if helperPath == "" {
		return errors.New("restart helper was not prepared at startup")
	}
	if info, err := os.Stat(helperPath); err != nil || !info.Mode().IsRegular() {
		return errors.New("restart helper file is missing")
	}
	targetExe, err := os.Executable()
	if err != nil {
		return err
	}
	workDir, _ := os.Getwd()
	argsJSON, err := json.Marshal(os.Args[1:])
	if err != nil {
		return err
	}
	token := randomRestartToken()
	logPath := filepath.Join(filepath.Dir(cfgPath), "ssh-tunnel-restart.log")

	logFile, err := os.OpenFile(logPath, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	cmd := exec.Command(helperPath, restartLauncherCommand, token)
	cmd.Env = append(os.Environ(),
		restartEnvToken+"="+token,
		restartEnvParentPID+"="+strconv.Itoa(os.Getpid()),
		restartEnvTarget+"="+targetExe,
		restartEnvArgs+"="+string(argsJSON),
		restartEnvWorkDir+"="+workDir,
		restartEnvLog+"="+logPath,
	)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	configureDetachedCmd(cmd)
	if err := cmd.Start(); err != nil {
		logFile.Close()
		return err
	}
	_ = cmd.Process.Release()
	logFile.Close()

	// Only exit the parent after the helper process has started successfully.
	go func() {
		time.Sleep(500 * time.Millisecond)
		gui.RemoveRuntimeFile(runtimeFile)
		mgr.Close()
		os.Exit(0)
	}()
	return nil
}

func runRestartLauncher(args []string) error {
	token := os.Getenv(restartEnvToken)
	if token == "" || len(args) != 1 || args[0] != token {
		return errors.New("invalid restart launcher invocation")
	}
	logFile, err := os.OpenFile(os.Getenv(restartEnvLog), os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logFile.Close()
	oldStderr := os.Stderr
	os.Stderr = logFile
	defer func() { os.Stderr = oldStderr }()

	pid, err := strconv.Atoi(os.Getenv(restartEnvParentPID))
	if err != nil || pid <= 0 {
		return errors.New("invalid parent pid in restart helper")
	}
	target := os.Getenv(restartEnvTarget)
	if target == "" {
		return errors.New("missing target executable in restart helper")
	}
	var targetArgs []string
	if err := json.Unmarshal([]byte(os.Getenv(restartEnvArgs)), &targetArgs); err != nil {
		return err
	}
	workDir := os.Getenv(restartEnvWorkDir)

	fmt.Fprintf(logFile, "restart-helper: waiting for parent process %d\n", pid)
	if err := waitForProcessExit(pid, 30*time.Second); err != nil {
		return err
	}
	time.Sleep(300 * time.Millisecond)

	env := cleanRestartEnv(os.Environ())
	var lastErr error
	for attempt := 1; attempt <= 3; attempt++ {
		cmd := exec.Command(target, targetArgs...)
		if workDir != "" {
			cmd.Dir = workDir
		}
		cmd.Env = env
		cmd.Stdout = logFile
		cmd.Stderr = logFile
		configureDetachedCmd(cmd)
		if err := cmd.Start(); err == nil {
			fmt.Fprintf(logFile, "restart-helper: started %s (pid %d) with args %q\n", target, cmd.Process.Pid, targetArgs)
			_ = cmd.Process.Release()
			return nil
		} else {
			lastErr = err
			fmt.Fprintf(logFile, "restart-helper: start attempt %d failed: %v\n", attempt, err)
			time.Sleep(500 * time.Millisecond)
		}
	}
	return lastErr
}

func cleanRestartEnv(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		if !strings.HasPrefix(kv, restartEnvPrefix) {
			out = append(out, kv)
		}
	}
	return out
}
