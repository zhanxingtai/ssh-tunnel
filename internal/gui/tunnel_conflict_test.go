package gui

import (
	"strings"
	"testing"
)

func TestLocalForwardPortConflictWarnsButServerAllowsIt(t *testing.T) {
	ts, _ := testServer(t)
	password := "pw"
	code, host := post(t, ts, "/api/hosts", map[string]any{
		"name": "host", "host": "192.0.2.60", "port": 22,
		"auth": map[string]any{"type": "password", "user": "root", "password": password},
	})
	if code != 200 {
		t.Fatalf("create host failed: %d %v", code, host)
	}
	hostID := host["id"].(string)
	for i := 0; i < 2; i++ {
		code, res := post(t, ts, "/api/tunnels", map[string]any{
			"name": strings.Repeat("a", i+1), "hostId": hostID, "type": "local",
			"listen": "127.0.0.1:18090", "target": "127.0.0.1:8080",
		})
		if code != 200 {
			t.Fatalf("tunnel %d with an occupied local port was blocked: %d %v", i, code, res)
		}
	}
	if got := len(ts.srv.mgr.Config().Tunnels); got != 2 {
		t.Fatalf("expected 2 tunnels to be stored, got %d", got)
	}

	_, html := getRaw(t, ts, "/")
	page := string(html)
	_, js := getRaw(t, ts, "/i18n.js")
	for _, marker := range []string{"'ui.local_port_conflict_confirm':"} {
		if strings.Count(string(js), marker) != 2 {
			t.Errorf("expected Chinese and English translations for %s", marker)
		}
	}
	start := strings.Index(page, "async function saveTunnel()")
	end := strings.Index(page[start:], "/* ---------- 日志")
	if start < 0 || end < 0 {
		t.Fatal("saveTunnel function not found")
	}
	body := page[start : start+end]
	promptIdx := strings.Index(body, "if (!confirm(t('ui.local_port_conflict_confirm'")
	apiIdx := strings.Index(body, "await api('tunnels'")
	if promptIdx < 0 || apiIdx < 0 || promptIdx >= apiIdx {
		t.Errorf("port conflict prompt must precede tunnel creation and only return on cancel: prompt=%d api=%d", promptIdx, apiIdx)
	}
}
