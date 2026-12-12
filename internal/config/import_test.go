package config

import (
	"os"
	"path/filepath"
	"testing"

	"ssh-tunnel/internal/sshconfig"
)

// keyFile writes a private key in the test directory and returns its path.
func keyFile(t *testing.T) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "id_ed25519")
	if err := os.WriteFile(path, []byte("the key"), 0o600); err != nil {
		t.Fatalf("write the key: %v", err)
	}
	return path
}

func TestImportSSHHostsAddsTheHosts(t *testing.T) {
	cfg := Default()
	key := keyFile(t)

	result := cfg.ImportSSHHosts([]sshconfig.Host{{
		Name:          "prod",
		HostName:      "10.0.0.10",
		Port:          2222,
		User:          "deploy",
		IdentityFiles: []string{key},
	}})

	if len(result.Imported) != 1 {
		t.Fatalf("unexpected result %+v", result)
	}
	if len(cfg.Hosts) != 1 {
		t.Fatalf("unexpected hosts %+v", cfg.Hosts)
	}
	h := cfg.Hosts[0]
	if h.Name != "prod" || h.Host != "10.0.0.10" || h.Port != 2222 {
		t.Errorf("unexpected host %+v", h)
	}
	if h.Auth.User != "deploy" || h.Auth.Type != AuthKey || h.Auth.KeyPath != key {
		t.Errorf("unexpected credentials %+v", h.Auth)
	}
}

// TestImportSSHHostsAddsTheForwardingRules makes sure that the forwarding
// rules of the file become tunnels.
func TestImportSSHHostsAddsTheForwardingRules(t *testing.T) {
	cfg := Default()

	result := cfg.ImportSSHHosts([]sshconfig.Host{{
		Name:     "prod",
		HostName: "10.0.0.10",
		Port:     22,
		User:     "root",
		Forwards: []sshconfig.Forward{
			{Type: sshconfig.ForwardLocal, Listen: "127.0.0.1:8080", Target: "127.0.0.1:80"},
			{Type: sshconfig.ForwardRemote, Listen: "127.0.0.1:8443", Target: "127.0.0.1:443"},
			{Type: sshconfig.ForwardDynamic, Listen: "127.0.0.1:1080"},
		},
	}})

	if len(result.Imported) != 1 || result.Imported[0].Tunnels != 3 {
		t.Fatalf("unexpected result %+v", result)
	}
	if len(cfg.Tunnels) != 3 {
		t.Fatalf("unexpected tunnels %+v", cfg.Tunnels)
	}
	kinds := []string{cfg.Tunnels[0].Type, cfg.Tunnels[1].Type, cfg.Tunnels[2].Type}
	want := []string{ForwardLocal, ForwardRemote, ForwardSocks5}
	for i := range want {
		if kinds[i] != want[i] {
			t.Errorf("the tunnel %d is a %q, want %q", i, kinds[i], want[i])
		}
	}
	if cfg.Tunnels[0].HostID != cfg.Hosts[0].ID {
		t.Errorf("the tunnel does not belong to the host: %+v", cfg.Tunnels[0])
	}
}

// TestImportSSHHostsSkipsTheJumpHosts makes sure that a host behind a jump
// host is not imported: the program cannot reach it yet.
func TestImportSSHHostsSkipsTheJumpHosts(t *testing.T) {
	cfg := Default()

	result := cfg.ImportSSHHosts([]sshconfig.Host{{
		Name:      "prod",
		HostName:  "10.0.0.10",
		Port:      22,
		User:      "root",
		ProxyJump: "bastion",
	}})

	if len(result.Imported) != 0 {
		t.Errorf("the host was imported: %+v", result)
	}
	if len(result.Skipped) != 1 || result.Skipped[0].Name != "prod" {
		t.Fatalf("unexpected result %+v", result)
	}
	if result.Skipped[0].Reason == "" {
		t.Error("the reason is missing")
	}
	if len(cfg.Hosts) != 0 {
		t.Errorf("the host was added: %+v", cfg.Hosts)
	}
}

// TestImportSSHHostsSkipsTheKnownHosts makes sure that a host that is
// already there is not imported twice.
func TestImportSSHHostsSkipsTheKnownHosts(t *testing.T) {
	cfg := Default()
	host := NewHost()
	host.Name = "prod"
	host.Host = "10.0.0.10"
	host.Port = 22
	host.Auth = Auth{Type: AuthPassword, User: "root", Password: "secret"}
	cfg.Hosts = append(cfg.Hosts, host)

	result := cfg.ImportSSHHosts([]sshconfig.Host{{
		Name:     "prod",
		HostName: "10.0.0.10",
		Port:     22,
		User:     "root",
	}})

	if len(result.Imported) != 0 || len(result.Skipped) != 1 {
		t.Fatalf("unexpected result %+v", result)
	}
	if len(cfg.Hosts) != 1 {
		t.Errorf("the host was added twice: %+v", cfg.Hosts)
	}
}

// TestImportSSHHostsSkipsTheHostsWithoutAddress makes sure that a block
// without an address is left out.
func TestImportSSHHostsSkipsTheHostsWithoutAddress(t *testing.T) {
	cfg := Default()

	result := cfg.ImportSSHHosts([]sshconfig.Host{{Name: "prod"}})

	if len(result.Imported) != 0 || len(result.Skipped) != 1 {
		t.Fatalf("unexpected result %+v", result)
	}
	if len(cfg.Hosts) != 0 {
		t.Errorf("the host was added: %+v", cfg.Hosts)
	}
}
