package config

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"ssh-tunnel/internal/i18n"
	"ssh-tunnel/internal/secret"
)

const MaxTransferBytes = 10 << 20

func ValidateSettings(in Settings) error {
	if in.KeepaliveSeconds < 1 || in.KeepaliveSeconds > 3600 {
		return i18n.E("err.setting_out_of_range", i18n.T("field.keepalive"), 1, 3600)
	}
	if in.ConnectTimeoutSeconds < 1 || in.ConnectTimeoutSeconds > 600 {
		return i18n.E("err.setting_out_of_range", i18n.T("field.connect_timeout"), 1, 600)
	}
	if in.ReconnectDelaySeconds < 1 || in.ReconnectDelaySeconds > 3600 {
		return i18n.E("err.setting_out_of_range", i18n.T("field.reconnect_delay"), 1, 3600)
	}
	if in.MaxReconnectDelaySeconds < 1 || in.MaxReconnectDelaySeconds > 86400 {
		return i18n.E("err.setting_out_of_range", i18n.T("field.max_reconnect_delay"), 1, 86400)
	}
	if err := ValidateInterfaceAddr(in.Addr); err != nil {
		return err
	}
	if in.MaxReconnectDelaySeconds < in.ReconnectDelaySeconds {
		return i18n.E("err.setting_max_too_small", i18n.T("field.max_reconnect_delay"), i18n.T("field.reconnect_delay"))
	}
	if strings.TrimSpace(in.Language) != "" && i18n.Normalize(in.Language) == "" {
		return i18n.E("err.unknown_language", in.Language)
	}
	if strings.TrimSpace(in.Theme) != "" && NormalizeTheme(in.Theme) == "" {
		return i18n.E("err.unknown_theme", in.Theme)
	}
	return nil
}

func ParseImport(data []byte, current *Config) (*Config, error) {
	if len(bytes.TrimSpace(data)) == 0 {
		return nil, i18n.E("err.invalid_import_format", errors.New("empty file"))
	}
	if len(data) > MaxTransferBytes {
		return nil, i18n.E("err.invalid_import_format", errors.New("file too large"))
	}
	var doc map[string]json.RawMessage
	if err := json.Unmarshal(data, &doc); err != nil {
		return nil, i18n.E("err.invalid_import_format", err)
	}
	settingsRaw, hasSettings := doc["settings"]
	hostsRaw, hasHosts := doc["hosts"]
	tunnelsRaw, hasTunnels := doc["tunnels"]
	if !hasSettings || !hasHosts || !hasTunnels || !isJSONObject(settingsRaw) ||
		(!isJSONArray(hostsRaw) && !isJSONNull(hostsRaw)) ||
		(!isJSONArray(tunnelsRaw) && !isJSONNull(tunnelsRaw)) {
		return nil, i18n.E("err.invalid_import_format", errors.New("settings, hosts and tunnels fields are required"))
	}

	var file fileConfig
	if err := json.Unmarshal(data, &file); err != nil {
		return nil, i18n.E("err.invalid_import_format", err)
	}
	seenHost := map[string]bool{}
	for _, h := range file.Hosts {
		id := strings.TrimSpace(h.ID)
		if id == "" || seenHost[id] {
			return nil, i18n.E("err.invalid_import_format", errors.New("host IDs must be non-empty and unique"))
		}
		seenHost[id] = true
	}
	seenTunnel := map[string]bool{}
	for _, t := range file.Tunnels {
		id := strings.TrimSpace(t.ID)
		if id == "" || seenTunnel[id] {
			return nil, i18n.E("err.invalid_import_format", errors.New("tunnel IDs must be non-empty and unique"))
		}
		seenTunnel[id] = true
	}

	cfg := &Config{Settings: file.Settings, Hosts: file.Hosts, Tunnels: file.Tunnels}
	if cfg.Hosts == nil {
		cfg.Hosts = []Host{}
	}
	if cfg.Tunnels == nil {
		cfg.Tunnels = []Tunnel{}
	}
	if current != nil {
		cfg.store = current.store
	}
	if err := ValidateSettings(file.Settings); err != nil {
		return nil, i18n.E("err.invalid_import_format", err)
	}
	cfg.ApplyDefaults()
	if err := ValidateSettings(cfg.Settings); err != nil {
		return nil, i18n.E("err.invalid_import_format", err)
	}
	for i := range cfg.Hosts {
		h := &cfg.Hosts[i]
		var errs []error
		if strings.TrimSpace(h.Host) == "" {
			errs = append(errs, i18n.E("err.host_address_required"))
		}
		if h.Port < 1 || h.Port > 65535 {
			errs = append(errs, i18n.E("err.port_out_of_range", h.Port))
		}
		if strings.TrimSpace(h.Auth.User) == "" {
			errs = append(errs, i18n.E("err.ssh_user_required"))
		}
		switch h.Auth.Type {
		case AuthPassword, AuthKey, AuthAgent:
		default:
			errs = append(errs, i18n.E("err.unknown_auth_type", h.Auth.Type))
		}
		if len(errs) > 0 {
			return nil, i18n.E("err.invalid_import_format", i18n.E("err.host_prefix", h.DisplayName(), errs[0]))
		}
	}
	for i := range cfg.Tunnels {
		t := &cfg.Tunnels[i]
		if errs := ValidateTunnel(t); len(errs) > 0 {
			return nil, i18n.E("err.invalid_import_format", i18n.E("err.tunnel_prefix", t.DisplayName(), errs[0]))
		}
		if _, ok := cfg.HostByID(t.HostID); !ok {
			return nil, i18n.E("err.invalid_import_format", i18n.E("err.unknown_host_ref", t.DisplayName(), t.HostID))
		}
	}

	if current != nil {
		cfg.readStoreSecrets()
		cfg.preserveCredentials(current)
	}
	return cfg, nil
}

func (c *Config) readStoreSecrets() {
	if c.store == nil {
		return
	}
	for i := range c.Hosts {
		h := &c.Hosts[i]
		for _, f := range secret.Fields {
			if credential(h.Auth, f) != "" {
				c.markLoaded(h.ID, f)
				continue
			}
			stored, ok, err := c.store.Get(h.ID, f)
			if err != nil {
				if c.credentialErr == nil {
					c.credentialErr = i18n.E("err.read_secret", err)
				}
				continue
			}
			if ok {
				setCredential(&h.Auth, f, stored)
				c.markLoaded(h.ID, f)
			}
		}
	}
}

func (c *Config) preserveCredentials(current *Config) {
	newIDs := map[string]bool{}
	for i := range c.Hosts {
		h := &c.Hosts[i]
		newIDs[h.ID] = true
		var previous *Host
		for j := range current.Hosts {
			old := &current.Hosts[j]
			if old.ID == h.ID {
				previous = old
				break
			}
		}
		if previous == nil {
			for j := range current.Hosts {
				old := &current.Hosts[j]
				if strings.EqualFold(old.Host, h.Host) && old.Port == h.Port && old.Auth.User == h.Auth.User {
					previous = old
					break
				}
			}
		}
		if previous == nil {
			continue
		}
		copyMissingCredentials(&h.Auth, previous.Auth)
	}
	for _, old := range current.Hosts {
		if !newIDs[old.ID] {
			c.removed = append(c.removed, old.ID)
		}
	}
}

func copyMissingCredentials(dst *Auth, src Auth) {
	if dst.Password == "" {
		dst.Password = src.Password
	}
	if dst.KeyText == "" {
		dst.KeyText = src.KeyText
	}
	if dst.Passphrase == "" {
		dst.Passphrase = src.Passphrase
	}
}

func ExportData(cfg *Config) ([]byte, error) {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encode config: %w", err)
	}
	return append(data, '\n'), nil
}

func isJSONObject(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) >= 2 && trimmed[0] == '{' && trimmed[len(trimmed)-1] == '}'
}

func isJSONArray(raw json.RawMessage) bool {
	trimmed := bytes.TrimSpace(raw)
	return len(trimmed) >= 2 && trimmed[0] == '[' && trimmed[len(trimmed)-1] == ']'
}

func isJSONNull(raw json.RawMessage) bool {
	return bytes.Equal(bytes.TrimSpace(raw), []byte("null"))
}
