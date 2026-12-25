package gui

import (
	"os"
	"strings"
	"testing"
)

func TestCreateDesktopShortcutEndpoint(t *testing.T) {
	ts, _ := testServer(t)
	desktop := t.TempDir()
	ts.srv.shortcutDesktopDir = desktop

	code, res := post(t, ts, "/api/desktop-shortcut", nil)
	if code != 200 {
		t.Fatalf("create shortcut failed: %d %v", code, res)
	}
	path, _ := res["path"].(string)
	if path == "" || !strings.HasPrefix(path, desktop) {
		t.Fatalf("shortcut path is not on the desktop override: %q", path)
	}
	if info, err := os.Stat(path); err != nil || info.IsDir() && !strings.HasSuffix(path, ".app") {
		t.Fatalf("shortcut was not created: %v", err)
	}
}

func TestAutostartCardIsStartupWithShortcutButton(t *testing.T) {
	ts, _ := testServer(t)
	_, htmlBytes := getRaw(t, ts, "/")
	page := string(htmlBytes)
	_, jsBytes := getRaw(t, ts, "/i18n.js")
	js := string(jsBytes)

	for _, text := range []string{
		`'ui.section_autostart': '启动方式'`,
		`'ui.section_autostart': 'Startup'`,
		`'ui.create_desktop_shortcut':`,
		`'ui.desktop_shortcut_created': 'SSH-Tunnel 桌面快捷方式已创建'`,
		`'ui.desktop_shortcut_created': 'SSH-Tunnel desktop shortcut created'`,
	} {
		if !strings.Contains(js, text) {
			t.Errorf("i18n script is missing %s", text)
		}
	}

	sectionIdx := strings.Index(page, `data-i18n="ui.section_autostart"`)
	if sectionIdx < 0 {
		t.Fatal("autostart section heading is missing")
	}
	headStart := strings.LastIndex(page[:sectionIdx], `<div class="section-head">`)
	if headStart < 0 || sectionIdx-headStart > 200 {
		t.Fatal("startup heading is not inside the section header")
	}
	buttonIdx := strings.Index(page[sectionIdx:], `id="desktop-shortcut-btn"`)
	if buttonIdx < 0 {
		t.Fatal("desktop shortcut button is missing")
	}
	rest := page[sectionIdx:]
	buttonAbs := sectionIdx + buttonIdx
	gridIdx := strings.Index(rest, `<div class="grid">`)
	if gridIdx < 0 || !(sectionIdx < buttonAbs && buttonAbs < sectionIdx+gridIdx) {
		t.Error("shortcut button is not at the top right before the settings grid")
	}
	buttonStart := strings.LastIndex(page[:buttonAbs+50], "<button")
	if buttonStart < 0 {
		t.Fatal("shortcut button opening tag not found")
	}
	buttonTagEnd := strings.Index(page[buttonStart:], ">")
	if buttonTagEnd < 0 || strings.Contains(page[buttonStart:buttonStart+buttonTagEnd], "title=") {
		t.Error("shortcut button should not carry a native title attribute alongside the custom tooltip")
	}
	for _, marker := range []string{
		`onclick="createDesktopShortcut()" data-tooltip="ui.create_desktop_shortcut"`,
		`<span data-icon="desktop"></span>`,
		`tip.className = 'hover-tip hidden'`,
		`event.target.closest('[data-tooltip]')`,
		"api('desktop-shortcut', { method: 'POST' })",
	} {
		if !strings.Contains(page, marker) {
			t.Errorf("shortcut UI is missing %q", marker)
		}
	}
}
