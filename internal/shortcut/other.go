//go:build !windows && !linux && !darwin

package shortcut

import "ssh-tunnel/internal/i18n"

func create(_ Options) (string, error) {
	return "", i18n.E("err.shortcut_unsupported")
}
