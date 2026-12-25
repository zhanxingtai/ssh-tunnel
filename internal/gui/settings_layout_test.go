package gui

import (
	"strings"
	"testing"
)

func TestSettingsSaveBarIsBorderlessAndOffScrollbar(t *testing.T) {
	ts, _ := testServer(t)
	_, html := getRaw(t, ts, "/")
	page := string(html)
	for _, marker := range []string{
		"position: absolute; right: 32px; bottom: 12px;",
		"background: transparent; box-shadow: none;",
		`class="settings-scroll"`,
	} {
		if !strings.Contains(page, marker) {
			t.Errorf("settings save layout is missing %q", marker)
		}
	}
}
