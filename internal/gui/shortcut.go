package gui

import (
	"net/http"
	"path/filepath"
	"sync"

	"ssh-tunnel/internal/shortcut"
)

var shortcutMu sync.Mutex

func (s *Server) createDesktopShortcut(w http.ResponseWriter, _ *http.Request) {
	shortcutMu.Lock()
	defer shortcutMu.Unlock()

	icon, err := assets.ReadFile("assets/icon.svg")
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	path, err := shortcut.Create(shortcut.Options{
		StateDir:   filepath.Dir(s.cfgPath),
		DesktopDir: s.shortcutDesktopDir,
		IconSVG:    icon,
	})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.writeJSON(w, map[string]any{"result": "ok", "path": path})
}
