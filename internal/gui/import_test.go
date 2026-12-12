package gui

import (
	"bytes"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"testing"

	"ssh-tunnel/internal/config"
)

// sshConfigFile writes a configuration file of OpenSSH and returns its path.
func sshConfigFile(t *testing.T, lines ...string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "ssh_config")
	content := ""
	for _, line := range lines {
		content += line + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write the ssh configuration: %v", err)
	}
	return path
}

// TestTheSSHImportListsTheHosts checks that the interface sees the hosts of
// the configuration file of OpenSSH.
func TestTheSSHImportListsTheHosts(t *testing.T) {
	ts, _ := testServer(t)
	ts.srv.sshConfig = sshConfigFile(t,
		"Host prod",
		"    HostName 10.0.0.10",
		"    User deploy",
		"    Port 2222",
		"    LocalForward 8080 127.0.0.1:80",
		"",
		"Host secret",
		"    HostName 10.0.0.11",
		"    ProxyJump bastion",
	)

	code, body := get(t, ts, "/api/ssh-import")
	if code != http.StatusOK {
		t.Fatalf("unexpected status %d: %v", code, body)
	}
	items, ok := body["hosts"].([]any)
	if !ok || len(items) != 2 {
		t.Fatalf("unexpected hosts %v", body["hosts"])
	}
	prod, _ := items[0].(map[string]any)
	if prod["name"] != "prod" || prod["address"] != "10.0.0.10:2222" || prod["user"] != "deploy" {
		t.Errorf("unexpected host %v", prod)
	}
	if prod["forwards"].(float64) != 1 {
		t.Errorf("the number of rules is %v", prod["forwards"])
	}
	if prod["skip"] != nil && prod["skip"] != "" {
		t.Errorf("the host was marked as skipped: %v", prod["skip"])
	}
	secret, _ := items[1].(map[string]any)
	if secret["skip"] == nil || secret["skip"] == "" {
		t.Errorf("the host behind a jump host was not marked: %v", secret)
	}
}

// TestTheSSHImportAddsTheHosts checks that the chosen hosts and their
// forwarding rules end up in the configuration.
func TestTheSSHImportAddsTheHosts(t *testing.T) {
	ts, path := testServer(t)
	ts.srv.sshConfig = sshConfigFile(t,
		"Host prod",
		"    HostName 10.0.0.10",
		"    User deploy",
		"    LocalForward 8080 127.0.0.1:80",
	)

	code, body := post(t, ts, "/api/ssh-import", map[string]any{"names": []string{"prod"}})
	if code != http.StatusOK {
		t.Fatalf("unexpected status %d: %v", code, body)
	}
	if body["imported"].(float64) != 1 {
		t.Errorf("the host was not imported: %v", body)
	}
	if body["tunnels"].(float64) != 1 {
		t.Errorf("the rule was not imported: %v", body)
	}

	cfg, err := config.Load(path)
	if err != nil {
		t.Fatalf("load the configuration: %v", err)
	}
	if len(cfg.Hosts) != 1 {
		t.Fatalf("unexpected hosts %+v", cfg.Hosts)
	}
	if cfg.Hosts[0].Name != "prod" || cfg.Hosts[0].Host != "10.0.0.10" {
		t.Errorf("unexpected host %+v", cfg.Hosts[0])
	}
	if len(cfg.Tunnels) != 1 || cfg.Tunnels[0].Type != config.ForwardLocal {
		t.Fatalf("unexpected tunnels %+v", cfg.Tunnels)
	}
	if cfg.Tunnels[0].Listen != "127.0.0.1:8080" || cfg.Tunnels[0].Target != "127.0.0.1:80" {
		t.Errorf("unexpected tunnel %+v", cfg.Tunnels[0])
	}
}

// TestTheSSHImportRefusesAnUnknownHost checks that a name that is not in the
// file is refused.
func TestTheSSHImportRefusesAnUnknownHost(t *testing.T) {
	ts, _ := testServer(t)
	ts.srv.sshConfig = sshConfigFile(t, "Host prod", "    HostName 10.0.0.10")

	code, _ := post(t, ts, "/api/ssh-import", map[string]any{"names": []string{"nope"}})
	if code != http.StatusBadRequest {
		t.Errorf("unexpected status %d", code)
	}
}

// TestThePageHasTheImportButton makes sure that the interface offers the
// import of the hosts of OpenSSH.
func TestThePageHasTheImportButton(t *testing.T) {
	ts, _ := testServer(t)
	resp, err := http.Get(ts.URL + "/")
	if err != nil {
		t.Fatalf("get the index: %v", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(resp.Body)
	if err != nil {
		t.Fatalf("read the index: %v", err)
	}
	for _, part := range []string{`openSSHImport()`, `id="sshdlg"`, `id="sshlist"`, `applySSHImport()`} {
		if !bytes.Contains(body, []byte(part)) {
			t.Errorf("the index is missing %s", part)
		}
	}
}
