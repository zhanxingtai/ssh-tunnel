package updater

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

type fakeRelease struct {
	server    *httptest.Server
	count     atomic.Int32
	tag       string
	assetName string
	archive   []byte
	badSum    bool
}

func newFakeRelease(t *testing.T, tag string, binaryData []byte) *fakeRelease {
	t.Helper()
	goos, goarch := runtime.GOOS, runtime.GOARCH
	c := &Checker{goos: goos, goarch: goarch}
	name := c.assetName()
	if name == "" {
		t.Skip("test platform has no release asset name")
	}
	binaryName := "ssh-tunnel"
	if goos == "windows" {
		binaryName = "ssh-tunnel.exe"
	}
	f := &fakeRelease{tag: tag, assetName: name, archive: buildArchive(t, name, binaryName, binaryData)}
	f.server = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		base := "http://" + r.Host
		switch r.URL.Path {
		case "/latest":
			f.count.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"tag_name": f.tag,
				"assets": []map[string]any{
					{"name": f.assetName, "browser_download_url": base + "/asset"},
					{"name": "SHA256SUMS", "browser_download_url": base + "/sums"},
				},
			})
		case "/asset":
			_, _ = w.Write(f.archive)
		case "/sums":
			sum := sha256.Sum256(f.archive)
			hexSum := hex.EncodeToString(sum[:])
			if f.badSum {
				hexSum = strings.Repeat("0", 64)
			}
			fmt.Fprintf(w, "%s  %s\n", hexSum, f.assetName)
		default:
			http.NotFound(w, r)
		}
	}))
	t.Cleanup(f.server.Close)
	return f
}

func buildArchive(t *testing.T, name, binaryName string, data []byte) []byte {
	t.Helper()
	var buf bytes.Buffer
	if strings.HasSuffix(name, ".zip") {
		zw := zip.NewWriter(&buf)
		w, err := zw.Create("ssh-tunnel/" + binaryName)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
		if err := zw.Close(); err != nil {
			t.Fatal(err)
		}
		return buf.Bytes()
	}
	gz := gzip.NewWriter(&buf)
	tw := tar.NewWriter(gz)
	if err := tw.WriteHeader(&tar.Header{Name: "ssh-tunnel/" + binaryName, Mode: 0o755, Size: int64(len(data)), Typeflag: tar.TypeReg}); err != nil {
		t.Fatal(err)
	}
	if _, err := tw.Write(data); err != nil {
		t.Fatal(err)
	}
	if err := tw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := gz.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func fakeBinaryData() []byte {
	prefix := []byte{0x7f, 'E', 'L', 'F'}
	if runtime.GOOS == "windows" {
		prefix = []byte{'M', 'Z', 0, 0}
	}
	return append(prefix, []byte("-new-executable-content")...)
}

func TestCompareVersions(t *testing.T) {
	if CompareVersions("v1.2.3", "1.2.0") <= 0 || CompareVersions("1.10.0", "1.9.9") <= 0 {
		t.Fatal("version comparison is wrong")
	}
	if CompareVersions("1.2.3", "v1.2.3") != 0 {
		t.Fatal("equal versions differ")
	}
	if CompareVersions("0.7.5", "0.8.0") >= 0 {
		t.Fatal("older version reported newer")
	}
}

func TestDailyCheckRunsOnceAndRestoresNotice(t *testing.T) {
	rel := newFakeRelease(t, "v1.1.0", fakeBinaryData())
	statePath := filepath.Join(t.TempDir(), "update-state.json")
	opts := Options{
		CurrentVersion: "1.0.0", StatePath: statePath, APIURL: rel.server.URL + "/latest", Client: rel.server.Client(),
	}
	ctx := context.Background()
	c := New(opts)
	if err := c.CheckDaily(ctx); err != nil {
		t.Fatal(err)
	}
	if err := c.CheckDaily(ctx); err != nil {
		t.Fatal(err)
	}
	if got := rel.count.Load(); got != 1 {
		t.Fatalf("GitHub release endpoint called %d times on the same day, want 1", got)
	}
	st := c.Status()
	if !st.Available || st.LatestVersion != "1.1.0" || st.State != StateAvailable {
		t.Fatalf("unexpected update status: %+v", st)
	}

	restarted := New(opts)
	if err := restarted.CheckDaily(ctx); err != nil {
		t.Fatal(err)
	}
	if got := rel.count.Load(); got != 1 {
		t.Fatalf("restart repeated the daily check: %d calls", got)
	}
	if !restarted.Status().Available {
		t.Fatal("persisted update notice was lost after restart")
	}

	data, _ := os.ReadFile(statePath)
	data = bytes.Replace(data, []byte(time.Now().Format("2006-01-02")), []byte("2000-01-01"), 1)
	if err := os.WriteFile(statePath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	nextDay := New(opts)
	if err := nextDay.CheckDaily(ctx); err != nil {
		t.Fatal(err)
	}
	if got := rel.count.Load(); got != 2 {
		t.Fatalf("next-day check did not run: %d calls", got)
	}
}

func TestUpgradeReplacesProgramAndRenamesOld(t *testing.T) {
	newBinary := fakeBinaryData()
	rel := newFakeRelease(t, "v2.0.0", newBinary)
	dir := t.TempDir()
	exe := filepath.Join(dir, "ssh-tunnel")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	oldBinary := []byte("old executable")
	if err := os.WriteFile(exe, oldBinary, 0o755); err != nil {
		t.Fatal(err)
	}

	c := New(Options{
		CurrentVersion: "1.0.0", StatePath: filepath.Join(dir, "update-state.json"), Executable: exe,
		APIURL: rel.server.URL + "/latest", Client: rel.server.Client(),
	})
	if err := c.CheckDaily(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.StartUpgrade(); err != nil {
		t.Fatal(err)
	}
	st := waitForState(t, c, StateReady, StateError)
	if st.State != StateReady {
		t.Fatalf("upgrade failed: %+v", st)
	}
	got, err := os.ReadFile(exe)
	if err != nil || !bytes.Equal(got, newBinary) {
		t.Fatalf("new executable content mismatch: %v", err)
	}
	old, err := os.ReadFile(exe + ".old")
	if err != nil || !bytes.Equal(old, oldBinary) {
		t.Fatalf("old executable was not kept as .old: %v", err)
	}
	if runtime.GOOS != "windows" {
		info, _ := os.Stat(exe)
		if info.Mode().Perm() != 0o755 {
			t.Fatalf("new executable permissions = %o, want 755", info.Mode().Perm())
		}
	}
}

func TestUpgradeChecksumFailureLeavesOriginalUntouched(t *testing.T) {
	rel := newFakeRelease(t, "v2.0.0", fakeBinaryData())
	rel.badSum = true
	dir := t.TempDir()
	exe := filepath.Join(dir, "ssh-tunnel")
	if runtime.GOOS == "windows" {
		exe += ".exe"
	}
	original := []byte("original executable")
	if err := os.WriteFile(exe, original, 0o755); err != nil {
		t.Fatal(err)
	}
	c := New(Options{
		CurrentVersion: "1.0.0", StatePath: filepath.Join(dir, "update-state.json"), Executable: exe,
		APIURL: rel.server.URL + "/latest", Client: rel.server.Client(),
	})
	if err := c.CheckDaily(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := c.StartUpgrade(); err != nil {
		t.Fatal(err)
	}
	st := waitForState(t, c, StateReady, StateError)
	if st.State != StateError || st.Error == "" {
		t.Fatalf("expected checksum failure, got %+v", st)
	}
	got, _ := os.ReadFile(exe)
	if !bytes.Equal(got, original) {
		t.Fatal("original executable was modified on checksum failure")
	}
	if _, err := os.Stat(exe + ".old"); !os.IsNotExist(err) {
		t.Fatal(".old file should not exist after a failed verification")
	}
}

func TestFailedDailyCheckIsSilent(t *testing.T) {
	dir := t.TempDir()
	statePath := filepath.Join(dir, "update-state.json")
	seed := diskState{LastCheckDate: "2000-01-01", Tag: "v1.1.0", Version: "1.1.0", AssetName: "old", AssetURL: "http://example/old"}
	seedData, _ := json.Marshal(seed)
	if err := os.WriteFile(statePath, seedData, 0o600); err != nil {
		t.Fatal(err)
	}

	var requests atomic.Int32
	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		http.Error(w, "simulated GitHub failure", http.StatusInternalServerError)
	}))
	defer failServer.Close()

	var logs bytes.Buffer
	log.SetOutput(&logs)
	defer log.SetOutput(os.Stderr)

	opts := Options{CurrentVersion: "1.0.0", StatePath: statePath, APIURL: failServer.URL, Client: failServer.Client()}
	c := New(opts)
	if !c.Status().Available {
		t.Fatal("test setup should have a cached update before the failing check")
	}
	if err := c.CheckDaily(context.Background()); err == nil {
		t.Fatal("CheckDaily should still return the error to direct callers")
	}
	st := c.Status()
	if st.Available || st.LatestVersion != "" || st.Error != "" || st.State != StateIdle {
		t.Fatalf("failed check leaked state to the UI: %+v", st)
	}
	if logs.Len() != 0 {
		t.Fatalf("failed check wrote logs: %s", logs.String())
	}
	// Same day must not call GitHub a second time after failure.
	_ = c.CheckDaily(context.Background())
	if requests.Load() != 1 {
		t.Fatalf("failed daily check was retried: %d requests", requests.Load())
	}

	restarted := New(opts)
	if rst := restarted.Status(); rst.Available || rst.Error != "" || rst.State != StateIdle {
		t.Fatalf("restart resurrected a notice after a failed check: %+v", rst)
	}
}

func TestRestartRequiresReadyAndInvokesCallback(t *testing.T) {
	called := 0
	c := New(Options{CurrentVersion: "1.0.0", Restart: func() error { called++; return nil }})
	if err := c.Restart(); err == nil {
		t.Fatal("restart was allowed before the update was ready")
	}
	c.mu.Lock()
	c.status.State = StateReady
	c.mu.Unlock()
	if err := c.Restart(); err != nil || called != 1 {
		t.Fatalf("restart callback failed: called=%d err=%v", called, err)
	}
	if c.Status().State != StateRestarting {
		t.Fatalf("state = %s, want restarting", c.Status().State)
	}
}

func waitForState(t *testing.T, c *Checker, wanted ...string) Status {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		st := c.Status()
		for _, state := range wanted {
			if st.State == state {
				return st
			}
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("timed out waiting for update state")
	return Status{}
}
