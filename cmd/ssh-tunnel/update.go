package main

import (
	"context"
	"path/filepath"

	"ssh-tunnel/internal/gui"
	"ssh-tunnel/internal/manager"
)

func setupUpdater(server *gui.Server, cfgPath, runtimeFile string, mgr *manager.Manager) {
	helperPath := prepareRestartHelper(cfgPath)
	server.EnableUpdater(filepath.Join(filepath.Dir(cfgPath), "update-state.json"), func() error {
		return startRestartAfterExit(helperPath, cfgPath, runtimeFile, mgr)
	})
	server.StartUpdater(context.Background())
}
