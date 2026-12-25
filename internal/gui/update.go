package gui

import (
	"context"
	"net/http"

	"ssh-tunnel/internal/i18n"
	"ssh-tunnel/internal/updater"
	"ssh-tunnel/internal/version"
)

func (s *Server) EnableUpdater(statePath string, restart func() error) {
	s.updater = updater.New(updater.Options{
		CurrentVersion: version.Version,
		StatePath:      statePath,
		Restart:        restart,
	})
}

func (s *Server) StartUpdater(ctx context.Context) {
	s.mu.Lock()
	u := s.updater
	s.mu.Unlock()
	if u != nil {
		u.Start(ctx)
	}
}

func (s *Server) updateStatus(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	u := s.updater
	s.mu.Unlock()
	if u == nil {
		s.writeJSON(w, updater.Status{CurrentVersion: version.Version, State: updater.StateIdle})
		return
	}
	s.writeJSON(w, u.Status())
}

func (s *Server) upgradeNow(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	u := s.updater
	s.mu.Unlock()
	if u == nil {
		s.writeError(w, http.StatusBadRequest, i18n.E("err.update_not_available"))
		return
	}
	if err := u.StartUpgrade(); err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeJSON(w, u.Status())
}

func (s *Server) restartUpdated(w http.ResponseWriter, _ *http.Request) {
	s.mu.Lock()
	u := s.updater
	s.mu.Unlock()
	if u == nil {
		s.writeError(w, http.StatusBadRequest, i18n.E("err.update_not_ready"))
		return
	}
	if err := u.Restart(); err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return
	}
	s.writeJSON(w, map[string]string{"result": "ok"})
}
