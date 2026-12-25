package gui

import (
	"bytes"
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"ssh-tunnel/internal/config"
)

func postRaw(t *testing.T, ts *testAPI, path string, body []byte) (int, map[string]any) {
	t.Helper()
	req := ts.request(http.MethodPost, path, bytes.NewReader(body))
	req.Header.Set("Content-Type", "application/json")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()
	var out map[string]any
	_ = json.NewDecoder(resp.Body).Decode(&out)
	return resp.StatusCode, out
}

func countBackupFiles(t *testing.T, cfgPath string) int {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(filepath.Dir(cfgPath), config.BackupDirName))
	if os.IsNotExist(err) {
		return 0
	}
	if err != nil {
		t.Fatal(err)
	}
	n := 0
	for _, e := range entries {
		if !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			n++
		}
	}
	return n
}

func TestConfigExportPreviewAndConfirmedImport(t *testing.T) {
	ts, path := testServer(t)
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	code, rawExport := getRaw(t, ts, "/api/config/export")
	if code != http.StatusOK || !bytes.Contains(rawExport, []byte(`"hosts"`)) {
		t.Fatalf("export failed: %d %s", code, rawExport)
	}

	next := config.Default()
	h := config.NewHost()
	h.ID = "imported-host"
	h.Name = "imported"
	h.Host = "203.0.113.10"
	h.Auth.Password = "not-exported-secret"
	next.UpsertHost(h)
	payload, err := config.ExportData(next)
	if err != nil {
		t.Fatal(err)
	}

	code, preview := postRaw(t, ts, "/api/config/import/preview", payload)
	if code != http.StatusOK || preview["hosts"].(float64) != 1 {
		t.Fatalf("preview failed: %d %v", code, preview)
	}
	code, _ = postRaw(t, ts, "/api/config/import", payload)
	if code != http.StatusBadRequest {
		t.Fatalf("unconfirmed import returned %d, want 400", code)
	}
	code, _ = postRaw(t, ts, "/api/config/import/preview", []byte(`{"hosts":"broken"}`))
	if code != http.StatusBadRequest {
		t.Fatalf("invalid preview returned %d, want 400", code)
	}

	code, imported := postRaw(t, ts, "/api/config/import?confirm=true", payload)
	if code != http.StatusOK {
		t.Fatalf("confirmed import failed: %d %v", code, imported)
	}
	backupPath, _ := imported["backupPath"].(string)
	backupData, err := os.ReadFile(backupPath)
	if err != nil || !bytes.Equal(backupData, before) {
		t.Fatalf("pre-import backup does not match original file: %v", err)
	}
	loaded, err := config.Load(path)
	if err != nil || len(loaded.Hosts) != 1 || loaded.Hosts[0].ID != "imported-host" {
		t.Fatalf("imported config was not written: %+v %v", loaded, err)
	}
	_, rawAfter := getRaw(t, ts, "/api/config/export")
	if bytes.Contains(rawAfter, []byte("not-exported-secret")) {
		t.Fatal("export leaked a password")
	}
}

func TestHostAndTunnelChangesCreateBackups(t *testing.T) {
	ts, path := testServer(t)
	password := "pw"
	code, res := post(t, ts, "/api/hosts", map[string]any{
		"name": "one", "host": "192.0.2.50", "port": 22,
		"auth":          map[string]any{"type": "password", "user": "root", "password": password},
		"autoReconnect": true,
	})
	if code != http.StatusOK {
		t.Fatalf("create host failed: %d %v", code, res)
	}
	if got := countBackupFiles(t, path); got != 1 {
		t.Fatalf("host creation created %d backups, want 1", got)
	}
	hostID := res["id"].(string)
	code, res = post(t, ts, "/api/tunnels", map[string]any{
		"hostId": hostID, "type": "local", "listen": "127.0.0.1:18081", "target": "127.0.0.1:8081", "autoStart": true,
	})
	if code != http.StatusOK {
		t.Fatalf("create tunnel failed: %d %v", code, res)
	}
	if got := countBackupFiles(t, path); got != 2 {
		t.Fatalf("tunnel creation brought backups to %d, want 2", got)
	}
}

func TestConfigTransferPageLayout(t *testing.T) {
	ts, _ := testServer(t)
	_, html := getRaw(t, ts, "/")
	page := string(html)
	for _, marker := range []string{
		"config/import/preview",
		"confirm(t('ui.import_config_confirm1'",
		"confirm(t('ui.import_config_confirm2'",
		"window.showSaveFilePicker",
		"e.name === 'AbortError'",
		`<button class="ghost icon-btn" onclick="openSSHImport()" data-i18n-title="ui.import_from_ssh"><span data-icon="upload"></span></button>`,
		`id="config-import-btn" onclick="pickConfigImport()" data-i18n-title="ui.import_config" title="导入配置" aria-label="导入配置"><span data-icon="upload"></span>`,
		`id="config-export-btn" onclick="exportConfig()" data-i18n-title="ui.export_config" title="导出配置" aria-label="导出配置"><span data-icon="download"></span>`,
	} {
		if !strings.Contains(page, marker) {
			t.Errorf("page is missing %q", marker)
		}
	}
	importIdx := strings.Index(page, `id="config-import-btn"`)
	exportIdx := strings.Index(page, `id="config-export-btn"`)
	startAllIdx := strings.Index(page, `id="start-all-btn"`)
	if !(importIdx >= 0 && importIdx < exportIdx && exportIdx < startAllIdx) {
		t.Errorf("import/export buttons are not before start all: %d %d %d", importIdx, exportIdx, startAllIdx)
	}
}
