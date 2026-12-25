package config

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"

	"ssh-tunnel/internal/secret"
)

type transferStore struct {
	dir   string
	items map[string]string
}

func newTransferStore(dir string) *transferStore {
	return &transferStore{dir: dir, items: map[string]string{}}
}

func (s *transferStore) key(id string, f secret.Field) string { return id + ":" + string(f) }
func (s *transferStore) Get(id string, f secret.Field) (string, bool, error) {
	v, ok := s.items[s.key(id, f)]
	return v, ok, nil
}
func (s *transferStore) Put(id string, f secret.Field, v string) error {
	s.items[s.key(id, f)] = v
	return nil
}
func (s *transferStore) Delete(id string, f secret.Field) error {
	delete(s.items, s.key(id, f))
	return nil
}
func (s *transferStore) DeleteHost(id string) error {
	for k := range s.items {
		if strings.HasPrefix(k, id+":") {
			delete(s.items, k)
		}
	}
	return nil
}
func (s *transferStore) Dir() string { return s.dir }

func validTransferConfig(t *testing.T) ([]byte, *Config) {
	t.Helper()
	cfg := Default()
	h := NewHost()
	h.ID = "h1"
	h.Name = "server"
	h.Host = "192.0.2.1"
	h.Auth.User = "admin"
	h.Auth.Password = "top-secret-password"
	hid := cfg.UpsertHost(h)
	tun := NewTunnel(hid)
	tun.ID = "t1"
	tun.Listen = "127.0.0.1:18080"
	tun.Target = "127.0.0.1:8080"
	cfg.UpsertTunnel(tun)
	data, err := ExportData(cfg)
	if err != nil {
		t.Fatal(err)
	}
	return data, cfg
}

func TestParseImportValidation(t *testing.T) {
	valid, _ := validTransferConfig(t)
	_ = valid

	cases := map[string]string{
		"malformed":       `{"settings":`,
		"empty object":    `{}`,
		"wrong hosts":     `{"settings":{},"hosts":"bad","tunnels":[]}`,
		"null settings":   `{"settings":null,"hosts":[],"tunnels":[]}`,
		"zero settings":   `{"settings":{},"hosts":[],"tunnels":[]}`,
		"trailing JSON":   string(valid) + `{}`,
		"duplicate hosts": `{"settings":{"keepaliveSeconds":30,"connectTimeoutSeconds":10,"reconnectDelaySeconds":3,"maxReconnectDelaySeconds":60},"hosts":[{"id":"a","host":"x","port":22,"auth":{"type":"agent","user":"u"}},{"id":"a","host":"y","port":22,"auth":{"type":"agent","user":"u"}}],"tunnels":[]}`,
		"missing ref":     `{"settings":{"keepaliveSeconds":30,"connectTimeoutSeconds":10,"reconnectDelaySeconds":3,"maxReconnectDelaySeconds":60},"hosts":[{"id":"h","host":"x","port":22,"auth":{"type":"agent","user":"u"}}],"tunnels":[{"id":"t","hostId":"nope","type":"local","listen":"127.0.0.1:1","target":"127.0.0.1:2"}]}`,
		"bad tunnel addr": `{"settings":{"keepaliveSeconds":30,"connectTimeoutSeconds":10,"reconnectDelaySeconds":3,"maxReconnectDelaySeconds":60},"hosts":[{"id":"h","host":"x","port":22,"auth":{"type":"agent","user":"u"}}],"tunnels":[{"id":"t","hostId":"h","type":"local","listen":"bad","target":"127.0.0.1:2"}]}`,
	}
	for name, raw := range cases {
		t.Run(name, func(t *testing.T) {
			if _, err := ParseImport([]byte(raw), nil); err == nil {
				t.Fatalf("invalid input %s was accepted", name)
			}
		})
	}

	empty, err := ParseImport([]byte(`{"settings":{"keepaliveSeconds":30,"connectTimeoutSeconds":10,"reconnectDelaySeconds":3,"maxReconnectDelaySeconds":60},"hosts":null,"tunnels":null}`), nil)
	if err != nil || len(empty.Hosts) != 0 || len(empty.Tunnels) != 0 {
		t.Fatalf("null lists from a fresh config should normalize to empty slices: %v", err)
	}
}

func TestTransferRoundTripPreservesAndCleansCredentials(t *testing.T) {
	dir := t.TempDir()
	store := newTransferStore(dir)
	cfg := Default()
	h := NewHost()
	h.ID = "h1"
	h.Host = "192.0.2.20"
	h.Auth = Auth{Type: AuthPassword, User: "root", Password: "keep-me-secret"}
	cfg.UpsertHost(h)
	cfg.SetStore(store)
	path := filepath.Join(dir, "config.json")
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}

	exported, err := ExportData(cfg)
	if err != nil || bytes.Contains(exported, []byte("keep-me-secret")) {
		t.Fatalf("export must not contain plaintext credentials: %v", err)
	}
	imported, err := ParseImport(exported, cfg)
	if err != nil {
		t.Fatal(err)
	}
	if imported.Hosts[0].Auth.Password != "keep-me-secret" {
		t.Fatal("stored password was not retained for the imported host")
	}

	withInlineSecret := bytes.Replace(exported, []byte(`"type": "password"`), []byte(`"type": "password", "password": "from-file"`), 1)
	if _, err := ParseImport(withInlineSecret, cfg); err != nil {
		t.Fatal(err)
	}
	if store.items["h1:password"] != "keep-me-secret" {
		t.Fatal("parsing or previewing an import must not write credentials to the store")
	}

	otherID := strings.Replace(string(exported), `"id": "h1"`, `"id": "h2"`, 1)
	crossID, err := ParseImport([]byte(otherID), imported)
	if err != nil || crossID.Hosts[0].Auth.Password != "keep-me-secret" {
		t.Fatalf("credentials should follow the same server and user: missing=%v err=%v", crossID.Hosts[0].Auth.Password == "", err)
	}
	if err := crossID.Save(path); err != nil {
		t.Fatal(err)
	}
	if _, ok := store.items["h1:password"]; ok {
		t.Fatal("credentials of a removed host ID were not cleaned up")
	}
}
