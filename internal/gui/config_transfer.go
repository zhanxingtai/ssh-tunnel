package gui

import (
	"io"
	"net/http"
	"time"

	"ssh-tunnel/internal/config"
	"ssh-tunnel/internal/i18n"
)

func (s *Server) previewConfigImport(w http.ResponseWriter, r *http.Request) {
	data, err := readConfigBody(w, r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, i18n.E("err.invalid_import_format", err))
		return
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	cfg, err := config.ParseImport(data, s.mgr.Config())
	if err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeJSON(w, map[string]any{
		"hosts":    len(cfg.Hosts),
		"tunnels":  len(cfg.Tunnels),
		"language": cfg.Settings.LanguageOrDetect(),
		"theme":    cfg.Settings.ThemeOrAuto(),
	})
}

func (s *Server) importConfigFile(w http.ResponseWriter, r *http.Request) {
	if r.URL.Query().Get("confirm") != "true" {
		s.writeError(w, http.StatusBadRequest, i18n.E("err.confirm_required"))
		return
	}
	data, err := readConfigBody(w, r)
	if err != nil {
		s.writeError(w, http.StatusBadRequest, i18n.E("err.invalid_import_format", err))
		return
	}

	s.mu.Lock()
	cfg, err := config.ParseImport(data, s.mgr.Config())
	if err != nil {
		s.mu.Unlock()
		s.writeError(w, http.StatusBadRequest, err)
		return
	}
	backupPath, err := config.Backup(s.cfgPath)
	if err == nil {
		err = cfg.Save(s.cfgPath)
	}
	s.mu.Unlock()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	s.mgr.StopAll()
	s.mgr.Reload(cfg)
	s.mgr.StartAuto()
	i18n.Set(cfg.Settings.LanguageOrDetect())
	s.writeJSON(w, map[string]any{
		"result":     "ok",
		"backupPath": backupPath,
		"hosts":      len(cfg.Hosts),
		"tunnels":    len(cfg.Tunnels),
		"language":   cfg.Settings.LanguageOrDetect(),
		"theme":      cfg.Settings.ThemeOrAuto(),
	})
}

func (s *Server) exportConfigFile(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	data, err := config.ExportData(s.mgr.Config())
	s.mu.Unlock()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	name := "ssh-tunnel-config-" + time.Now().Format("20060102-150405") + ".json"
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="`+name+`"`)
	w.Write(data)
}

func readConfigBody(w http.ResponseWriter, r *http.Request) ([]byte, error) {
	r.Body = http.MaxBytesReader(w, r.Body, config.MaxTransferBytes)
	defer r.Body.Close()
	return io.ReadAll(r.Body)
}
