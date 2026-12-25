package gui

import (
	"strings"
	"testing"

	"ssh-tunnel/internal/version"
)

func TestUpdateEndpointsAndVersionTagUI(t *testing.T) {
	ts, _ := testServer(t)
	code, body := get(t, ts, "/api/update")
	if code != 200 || body["currentVersion"] != version.Version || body["state"] != "idle" {
		t.Fatalf("unexpected update status: %d %v", code, body)
	}
	if code, _ := post(t, ts, "/api/update/upgrade", nil); code != 400 {
		t.Fatalf("upgrade without an available release returned %d", code)
	}
	if code, _ := post(t, ts, "/api/update/restart", nil); code != 400 {
		t.Fatalf("restart before update ready returned %d", code)
	}

	_, html := getRaw(t, ts, "/")
	page := string(html)
	for _, marker := range []string{
		".version-tag.has-update",
		`onclick="clickVersionTag()"`,
		`id="updatedlg"`,
		"getElementById('versiontag')",
		"tag.classList.add('has-update')",
	} {
		if !strings.Contains(page, marker) {
			t.Errorf("page is missing %q", marker)
		}
	}
	navStart := strings.Index(page, `<nav class="tabs">`)
	versionIdx := strings.Index(page, `id="versiontag"`)
	if versionIdx < 0 || navStart < 0 || versionIdx >= navStart {
		t.Error("version tag is not in the title bar before the tabs row")
	}
	if strings.Contains(page, `id="update-notice"`) || strings.Contains(page, "getElementById('update-notice')") {
		t.Error("tabs row update notice should not exist")
	}
}
