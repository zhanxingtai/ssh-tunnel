package gui

import (
	"context"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"ssh-tunnel/internal/updater"
	"ssh-tunnel/internal/version"
)

func TestFailedUpdateCheckReturnsCleanStatus(t *testing.T) {
	ts, _ := testServer(t)
	failServer := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "offline", http.StatusBadGateway)
	}))
	defer failServer.Close()

	u := updater.New(updater.Options{
		CurrentVersion: version.Version,
		StatePath:      filepath.Join(t.TempDir(), "update-state.json"),
		APIURL:         failServer.URL,
		Client:         failServer.Client(),
	})
	_ = u.CheckDaily(context.Background())
	ts.srv.mu.Lock()
	ts.srv.updater = u
	ts.srv.mu.Unlock()

	code, body := get(t, ts, "/api/update")
	if code != http.StatusOK {
		t.Fatalf("status endpoint failed: %d", code)
	}
	if body["available"] != false || body["state"] != updater.StateIdle {
		t.Fatalf("status endpoint exposed availability after failed check: %v", body)
	}
	if errVal, ok := body["error"]; ok && errVal != "" {
		t.Fatalf("status endpoint exposed check error text: %v", body["error"])
	}

	_, html := getRaw(t, ts, "/")
	page := string(html)
	start := strings.Index(page, "async function refreshUpdate()")
	end := strings.Index(page[start:], "function renderUpdateNotice()")
	if start < 0 || end < 0 {
		t.Fatal("refreshUpdate function not found")
	}
	bodyText := page[start : start+end]
	if strings.Contains(bodyText, "alert(") || strings.Contains(bodyText, "console.") {
		t.Error("automatic update refresh must not alert or log to the console on failure")
	}
}
