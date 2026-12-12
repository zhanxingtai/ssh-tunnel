package config

import (
	"os"
	"path/filepath"
	"strings"

	"ssh-tunnel/internal/i18n"
	"ssh-tunnel/internal/sshconfig"
)

// defaultIdentityFiles are the keys OpenSSH tries when a host does not name
// one. The first one that exists is used.
var defaultIdentityFiles = []string{"id_ed25519", "id_ecdsa", "id_rsa", "id_dsa"}

// ImportResult tells what happened to the hosts of an OpenSSH configuration
// file.
type ImportResult struct {
	// Imported holds the names of the hosts that were added, with the
	// number of tunnels that came with them.
	Imported []ImportedHost
	// Skipped holds the hosts that were not added, with the reason.
	Skipped []SkippedHost
}

// ImportedHost is a host that was added to the configuration.
type ImportedHost struct {
	// Name is the alias of the host.
	Name string `json:"name"`
	// Tunnels is the number of forwarding rules that came with it.
	Tunnels int `json:"tunnels"`
}

// SkippedHost is a host that was not imported.
type SkippedHost struct {
	// Name is the alias of the host.
	Name string `json:"name"`
	// Reason tells why the host was not imported.
	Reason string `json:"reason"`
}

// ImportSSHHosts adds the hosts of an OpenSSH configuration file to the
// configuration.
//
// The hosts that are already there are left alone. The ones that cannot be
// reached yet — the ones behind a jump host — are skipped with their
// reason: importing them would create hosts that never connect.
func (c *Config) ImportSSHHosts(hosts []sshconfig.Host) ImportResult {
	var result ImportResult
	for _, sh := range hosts {
		if strings.TrimSpace(sh.HostName) == "" {
			result.Skipped = append(result.Skipped, SkippedHost{
				Name:   sh.Name,
				Reason: i18n.T("msg.import_no_address"),
			})
			continue
		}
		if strings.TrimSpace(sh.ProxyJump) != "" {
			result.Skipped = append(result.Skipped, SkippedHost{
				Name:   sh.Name,
				Reason: i18n.T("msg.import_needs_jump", sh.ProxyJump),
			})
			continue
		}
		h := HostFromSSH(sh)
		if c.HostExists(h) {
			result.Skipped = append(result.Skipped, SkippedHost{
				Name:   sh.Name,
				Reason: i18n.T("msg.import_already_there"),
			})
			continue
		}
		id := c.UpsertHost(h)
		tunnels := 0
		for _, f := range sh.Forwards {
			t, ok := tunnelFromSSH(id, f)
			if !ok {
				continue
			}
			c.UpsertTunnel(t)
			tunnels++
		}
		result.Imported = append(result.Imported, ImportedHost{Name: sh.Name, Tunnels: tunnels})
	}
	return result
}

// HostFromSSH turns a host of an OpenSSH configuration file into a host of
// this program. It is used to tell the user that a host is already there.
func HostFromSSH(sh sshconfig.Host) Host {
	h := NewHost()
	h.Name = sh.Name
	h.Host = strings.TrimSpace(sh.HostName)
	h.Port = sh.Port
	h.Auth.User = strings.TrimSpace(sh.User)
	if h.Auth.User == "" {
		h.Auth.User = "root"
	}
	h.Auth.Type = authTypeFromSSH(sh.IdentityFiles)
	h.Auth.KeyPath = keyPathFromSSH(sh.IdentityFiles)
	return h
}

// authTypeFromSSH picks the authentication of an imported host. A host that
// names a key uses it, the others fall back to the default key of the user
// or to the agent.
func authTypeFromSSH(identityFiles []string) string {
	if keyPathFromSSH(identityFiles) != "" {
		return AuthKey
	}
	if defaultKeyPath() != "" {
		return AuthKey
	}
	return AuthAgent
}

// keyPathFromSSH returns the key of an imported host: the first one of the
// configuration file that exists on the disk.
func keyPathFromSSH(identityFiles []string) string {
	for _, path := range identityFiles {
		path = expandHome(path)
		if path == "" {
			continue
		}
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return defaultKeyPath()
}

// defaultKeyPath returns the default key of the user, the one OpenSSH tries
// when a host does not name one.
func defaultKeyPath() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	for _, name := range defaultIdentityFiles {
		path := filepath.Join(home, ".ssh", name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return ""
}

// expandHome replaces the leading ~ of a path with the home directory.
func expandHome(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		return filepath.Join(home, path[2:])
	}
	return path
}

// tunnelFromSSH turns a forwarding rule of an OpenSSH configuration file
// into a tunnel of this program.
func tunnelFromSSH(hostID string, f sshconfig.Forward) (Tunnel, bool) {
	t := NewTunnel(hostID)
	switch f.Type {
	case sshconfig.ForwardLocal:
		t.Type = ForwardLocal
	case sshconfig.ForwardRemote:
		t.Type = ForwardRemote
	case sshconfig.ForwardDynamic:
		t.Type = ForwardSocks5
	default:
		return Tunnel{}, false
	}
	t.Listen = f.Listen
	t.Target = f.Target
	NormalizeTunnel(&t)
	if errs := ValidateTunnel(&t); len(errs) > 0 {
		return Tunnel{}, false
	}
	return t, true
}
