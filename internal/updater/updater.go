// Package updater checks GitHub Releases for new versions and installs them.
package updater

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"time"

	"ssh-tunnel/internal/i18n"
)

const (
	DefaultAPIURL = "https://api.github.com/repos/zhanxingtai/ssh-tunnel/releases/latest"

	StateIdle        = "idle"
	StateChecking    = "checking"
	StateAvailable   = "available"
	StateDownloading = "downloading"
	StateReady       = "ready"
	StateRestarting  = "restarting"
	StateError       = "error"

	maxArchiveBytes = int64(512 << 20)
	maxBinaryBytes  = int64(512 << 20)
)

type Options struct {
	CurrentVersion string
	StatePath      string
	Executable     string
	APIURL         string
	Client         *http.Client
	GOOS           string
	GOARCH         string
	Restart        func() error
}

type Status struct {
	CurrentVersion string `json:"currentVersion"`
	LatestVersion  string `json:"latestVersion,omitempty"`
	Available      bool   `json:"available"`
	State          string `json:"state"`
	Progress       int    `json:"progress"`
	Error          string `json:"error,omitempty"`
}

type diskState struct {
	LastCheckDate string `json:"lastCheckDate"`
	Tag           string `json:"tag,omitempty"`
	Version       string `json:"version,omitempty"`
	AssetName     string `json:"assetName,omitempty"`
	AssetURL      string `json:"assetURL,omitempty"`
	ChecksumURL   string `json:"checksumURL,omitempty"`
}

type Checker struct {
	currentVersion string
	statePath      string
	executable     string
	apiURL         string
	goos           string
	goarch         string
	client         *http.Client
	restart        func() error

	mu      sync.Mutex
	disk    diskState
	status  Status
	started bool
}

type release struct {
	TagName    string `json:"tag_name"`
	Draft      bool   `json:"draft"`
	Prerelease bool   `json:"prerelease"`
	Assets     []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func New(opts Options) *Checker {
	goos, goarch := opts.GOOS, opts.GOARCH
	if goos == "" {
		goos = runtime.GOOS
	}
	if goarch == "" {
		goarch = runtime.GOARCH
	}
	exe := opts.Executable
	if exe == "" {
		exe, _ = os.Executable()
	}
	apiURL := strings.TrimRight(opts.APIURL, "/")
	if apiURL == "" {
		apiURL = DefaultAPIURL
	}
	client := opts.Client
	if client == nil {
		client = &http.Client{}
	}
	c := &Checker{
		currentVersion: opts.CurrentVersion,
		statePath:      opts.StatePath,
		executable:     exe,
		apiURL:         apiURL,
		goos:           goos,
		goarch:         goarch,
		client:         client,
		restart:        opts.Restart,
		status:         Status{CurrentVersion: opts.CurrentVersion, State: StateIdle},
	}
	if data, err := os.ReadFile(c.statePath); err == nil {
		_ = json.Unmarshal(data, &c.disk)
	}
	if c.isNewerLocked(c.disk.Version) {
		c.status.State = StateAvailable
	}
	return c
}

func (c *Checker) Start(ctx context.Context) {
	c.mu.Lock()
	if c.started {
		c.mu.Unlock()
		return
	}
	c.started = true
	c.mu.Unlock()

	go func() {
		_ = c.CheckDaily(ctx)
		for {
			now := time.Now()
			next := time.Date(now.Year(), now.Month(), now.Day()+1, 0, 0, 5, 0, now.Location())
			timer := time.NewTimer(time.Until(next))
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case <-timer.C:
				_ = c.CheckDaily(ctx)
			}
		}
	}()
}

func (c *Checker) CheckDaily(ctx context.Context) error {
	today := time.Now().Local().Format("2006-01-02")
	c.mu.Lock()
	if c.disk.LastCheckDate == today {
		c.mu.Unlock()
		return nil
	}
	c.disk.LastCheckDate = today
	if err := c.saveStateLocked(); err != nil {
		c.mu.Unlock()
		return i18n.E("err.update_state_failed", err)
	}
	c.status.State = StateChecking
	c.status.Error = ""
	c.mu.Unlock()

	err := c.check(ctx)

	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		if c.status.State != StateDownloading && c.status.State != StateReady && c.status.State != StateRestarting {
			c.clearReleaseLocked()
			_ = c.saveStateLocked()
			c.status.State = StateIdle
		}
		c.status.Error = ""
		return i18n.E("err.update_check_failed", err)
	}
	c.status.Error = ""
	if c.isNewerLocked(c.disk.Version) {
		c.status.State = StateAvailable
	} else {
		c.status.State = StateIdle
	}
	return nil
}

func (c *Checker) check(ctx context.Context) error {
	assetName := c.assetName()
	if assetName == "" {
		return i18n.E("err.update_unsupported")
	}
	reqCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	body, err := c.get(reqCtx, c.apiURL, 4<<20)
	if err != nil {
		return err
	}
	var rel release
	if err := json.Unmarshal(body, &rel); err != nil {
		return err
	}
	if rel.Draft || rel.Prerelease || strings.TrimSpace(rel.TagName) == "" {
		return errors.New("release is a draft, prerelease or has no tag")
	}
	if CompareVersions(rel.TagName, c.currentVersion) <= 0 {
		c.mu.Lock()
		c.clearReleaseLocked()
		err := c.saveStateLocked()
		c.mu.Unlock()
		return err
	}
	var assetURL, checksumURL string
	for _, asset := range rel.Assets {
		switch asset.Name {
		case assetName:
			assetURL = asset.BrowserDownloadURL
		case "SHA256SUMS":
			checksumURL = asset.BrowserDownloadURL
		}
	}
	if assetURL == "" || checksumURL == "" {
		return fmt.Errorf("release %s has no asset %s or SHA256SUMS", rel.TagName, assetName)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.disk.Tag = rel.TagName
	c.disk.Version = strings.TrimPrefix(rel.TagName, "v")
	c.disk.AssetName = assetName
	c.disk.AssetURL = assetURL
	c.disk.ChecksumURL = checksumURL
	return c.saveStateLocked()
}

func (c *Checker) Status() Status {
	c.mu.Lock()
	defer c.mu.Unlock()
	st := c.status
	st.CurrentVersion = c.currentVersion
	st.LatestVersion = c.disk.Version
	st.Available = c.isNewerLocked(c.disk.Version)
	if st.Available && st.State == StateIdle {
		st.State = StateAvailable
	}
	return st
}

func (c *Checker) StartUpgrade() error {
	c.mu.Lock()
	if c.status.State == StateReady {
		c.mu.Unlock()
		return nil
	}
	if c.status.State == StateDownloading || c.status.State == StateRestarting {
		c.mu.Unlock()
		return i18n.E("err.update_busy")
	}
	if !c.isNewerLocked(c.disk.Version) || c.disk.AssetURL == "" || c.disk.ChecksumURL == "" {
		c.mu.Unlock()
		return i18n.E("err.update_not_available")
	}
	assetName, assetURL, checksumURL := c.disk.AssetName, c.disk.AssetURL, c.disk.ChecksumURL
	c.status.State = StateDownloading
	c.status.Progress = 0
	c.status.Error = ""
	c.mu.Unlock()

	go c.upgrade(assetName, assetURL, checksumURL)
	return nil
}

func (c *Checker) Restart() error {
	c.mu.Lock()
	if c.status.State != StateReady {
		c.mu.Unlock()
		return i18n.E("err.update_not_ready")
	}
	if c.restart == nil {
		c.mu.Unlock()
		return i18n.E("err.update_unsupported")
	}
	c.status.State = StateRestarting
	c.status.Error = ""
	restart := c.restart
	c.mu.Unlock()

	if err := restart(); err != nil {
		c.mu.Lock()
		c.status.State = StateReady
		c.status.Error = i18n.E("err.update_restart_failed", err).Error()
		c.mu.Unlock()
		return i18n.E("err.update_restart_failed", err)
	}
	return nil
}

func (c *Checker) upgrade(assetName, assetURL, checksumURL string) {
	err := c.downloadAndInstall(assetName, assetURL, checksumURL)
	c.mu.Lock()
	defer c.mu.Unlock()
	if err != nil {
		c.status.State = StateError
		c.status.Error = err.Error()
		return
	}
	c.status.State = StateReady
	c.status.Progress = 100
	c.status.Error = ""
}

func (c *Checker) downloadAndInstall(assetName, assetURL, checksumURL string) error {
	dir := filepath.Dir(c.executable)
	tmpDir, err := os.MkdirTemp(dir, ".ssh-tunnel-update-*")
	if err != nil {
		return i18n.E("err.update_download_failed", err)
	}
	defer os.RemoveAll(tmpDir)

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Minute)
	defer cancel()
	archivePath := filepath.Join(tmpDir, assetName)
	if err := c.download(ctx, assetURL, archivePath); err != nil {
		return i18n.E("err.update_download_failed", err)
	}
	sums, err := c.get(ctx, checksumURL, 1<<20)
	if err != nil {
		return i18n.E("err.update_download_failed", err)
	}
	expected := checksumFor(sums, assetName)
	if expected == "" {
		return i18n.E("err.update_checksum_mismatch")
	}
	archiveFile, err := os.Open(archivePath)
	if err != nil {
		return i18n.E("err.update_download_failed", err)
	}
	hasher := sha256.New()
	_, copyErr := io.Copy(hasher, archiveFile)
	archiveFile.Close()
	if copyErr != nil {
		return i18n.E("err.update_download_failed", copyErr)
	}
	if !strings.EqualFold(expected, hex.EncodeToString(hasher.Sum(nil))) {
		return i18n.E("err.update_checksum_mismatch")
	}

	binaryName := "ssh-tunnel"
	if c.goos == "windows" {
		binaryName = "ssh-tunnel.exe"
	}
	staged := filepath.Join(tmpDir, binaryName)
	if err := extractBinary(archivePath, binaryName, staged); err != nil {
		return i18n.E("err.update_package_invalid", err)
	}
	if err := replaceExecutable(c.executable, staged); err != nil {
		return i18n.E("err.update_replace_failed", err)
	}
	return nil
}

func (c *Checker) download(ctx context.Context, url, dest string) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "ssh-tunnel/"+c.currentVersion)
	resp, err := c.client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("download returned HTTP %d", resp.StatusCode)
	}
	f, err := os.OpenFile(dest, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	counter := &progressWriter{file: f, total: resp.ContentLength, onProgress: c.setProgress}
	n, copyErr := io.Copy(counter, io.LimitReader(resp.Body, maxArchiveBytes+1))
	closeErr := f.Close()
	if copyErr != nil {
		return copyErr
	}
	if closeErr != nil {
		return closeErr
	}
	if n > maxArchiveBytes {
		return errors.New("update archive exceeds size limit")
	}
	return nil
}

func (c *Checker) setProgress(done, total int64) {
	if total <= 0 {
		return
	}
	pct := int(done * 100 / total)
	if pct > 99 {
		pct = 99
	}
	c.mu.Lock()
	if c.status.State == StateDownloading {
		c.status.Progress = pct
	}
	c.mu.Unlock()
}

func (c *Checker) get(ctx context.Context, url string, limit int64) ([]byte, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("Accept", "application/vnd.github+json")
	req.Header.Set("User-Agent", "ssh-tunnel/"+c.currentVersion)
	resp, err := c.client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("GET %s returned HTTP %d", url, resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > limit {
		return nil, errors.New("response exceeds size limit")
	}
	return data, nil
}

func (c *Checker) assetName() string {
	arch := c.goarch
	switch arch {
	case "amd64":
		arch = "x64"
	case "arm64":
	default:
		return ""
	}
	switch c.goos {
	case "linux", "darwin":
		return "ssh-tunnel-" + c.goos + "-" + arch + ".tar.gz"
	case "windows":
		return "ssh-tunnel-windows-x64.zip"
	default:
		return ""
	}
}

func (c *Checker) isNewerLocked(v string) bool {
	if v == "" || c.currentVersion == "" {
		return false
	}
	return CompareVersions(v, c.currentVersion) > 0
}

func (c *Checker) clearReleaseLocked() {
	c.disk.Tag = ""
	c.disk.Version = ""
	c.disk.AssetName = ""
	c.disk.AssetURL = ""
	c.disk.ChecksumURL = ""
}

func (c *Checker) saveStateLocked() error {
	if c.statePath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(c.statePath), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(c.disk, "", "  ")
	if err != nil {
		return err
	}
	tmp := c.statePath + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmp, c.statePath); err != nil {
		return err
	}
	return nil
}

type progressWriter struct {
	file       *os.File
	total      int64
	done       int64
	onProgress func(int64, int64)
}

func (w *progressWriter) Write(p []byte) (int, error) {
	n, err := w.file.Write(p)
	w.done += int64(n)
	w.onProgress(w.done, w.total)
	return n, err
}

func CompareVersions(a, b string) int {
	pa := versionParts(a)
	pb := versionParts(b)
	for i := 0; i < 3; i++ {
		if pa[i] < pb[i] {
			return -1
		}
		if pa[i] > pb[i] {
			return 1
		}
	}
	return 0
}

func versionParts(v string) [3]int {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	if i := strings.IndexAny(v, "-+"); i >= 0 {
		v = v[:i]
	}
	parts := strings.Split(v, ".")
	var out [3]int
	for i := 0; i < len(parts) && i < 3; i++ {
		out[i], _ = strconv.Atoi(parts[i])
	}
	return out
}

func checksumFor(data []byte, name string) string {
	for _, line := range strings.Split(string(data), "\n") {
		fields := strings.Fields(strings.TrimSpace(line))
		if len(fields) != 2 {
			continue
		}
		candidate := strings.TrimPrefix(fields[1], "*")
		if candidate == name {
			return fields[0]
		}
	}
	return ""
}

func extractBinary(archivePath, binaryName, dest string) error {
	ext := strings.ToLower(filepath.Ext(archivePath))
	var data []byte
	var err error
	if ext == ".zip" {
		data, err = fromZip(archivePath, binaryName)
	} else {
		data, err = fromTarGz(archivePath, binaryName)
	}
	if err != nil {
		return err
	}
	if len(data) < 4 || len(data) > int(maxBinaryBytes) || !validBinaryHeader(data, binaryName) {
		return errors.New("binary header or size is invalid")
	}
	if err := os.WriteFile(dest, data, 0o755); err != nil {
		return err
	}
	return os.Chmod(dest, 0o755)
}

func fromZip(archivePath, binaryName string) ([]byte, error) {
	zr, err := zip.OpenReader(archivePath)
	if err != nil {
		return nil, err
	}
	defer zr.Close()
	for _, f := range zr.File {
		clean := path.Clean(f.Name)
		if (clean == "ssh-tunnel/"+binaryName || clean == binaryName) && f.Mode().IsRegular() {
			r, err := f.Open()
			if err != nil {
				return nil, err
			}
			defer r.Close()
			return io.ReadAll(io.LimitReader(r, maxBinaryBytes+1))
		}
	}
	return nil, errors.New("program binary is missing from zip")
}

func fromTarGz(archivePath, binaryName string) ([]byte, error) {
	f, err := os.Open(archivePath)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return nil, err
	}
	defer gz.Close()
	tr := tar.NewReader(gz)
	for {
		hdr, err := tr.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			return nil, err
		}
		clean := path.Clean(hdr.Name)
		if (clean == "ssh-tunnel/"+binaryName || clean == binaryName) && hdr.Typeflag == tar.TypeReg {
			return io.ReadAll(io.LimitReader(tr, maxBinaryBytes+1))
		}
	}
	return nil, errors.New("program binary is missing from tar.gz")
}

func validBinaryHeader(data []byte, binaryName string) bool {
	if strings.HasSuffix(binaryName, ".exe") {
		return data[0] == 'M' && data[1] == 'Z'
	}
	if data[0] == 0x7f && data[1] == 'E' && data[2] == 'L' && data[3] == 'F' {
		return true
	}
	magic := uint32(data[0])<<24 | uint32(data[1])<<16 | uint32(data[2])<<8 | uint32(data[3])
	switch magic {
	case 0xfeedface, 0xfeedfacf, 0xcefaedfe, 0xcffaedfe, 0xcafebabe, 0xbebafeca:
		return true
	}
	return false
}

func replaceExecutable(exe, staged string) error {
	info, err := os.Stat(exe)
	if err != nil || !info.Mode().IsRegular() {
		if err == nil {
			err = errors.New("target is not a regular file")
		}
		return err
	}
	oldPath := exe + ".old"
	if err := os.Remove(oldPath); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := os.Rename(exe, oldPath); err != nil {
		return err
	}
	if err := os.Rename(staged, exe); err != nil {
		_ = os.Rename(oldPath, exe)
		return err
	}
	if err := os.Chmod(exe, 0o755); err != nil {
		return err
	}
	return nil
}
