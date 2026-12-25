package config

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"ssh-tunnel/internal/i18n"
)

const (
	BackupDirName = "backups"
	backupPrefix  = "config-"
	backupSuffix  = ".json"

	backupRecentDays  = 7
	backupDailyBudget = 7
)

func backupDir(path string) string {
	return filepath.Join(filepath.Dir(path), BackupDirName)
}

func Backup(path string) (string, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return "", nil
	}
	if err != nil {
		return "", i18n.E("err.config_backup_failed", err)
	}
	dir := backupDir(path)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", i18n.E("err.config_backup_failed", err)
	}
	stamp := time.Now().Format("20060102-150405.000000000")
	backupPath := filepath.Join(dir, backupPrefix+stamp+backupSuffix)
	for i := 0; ; i++ {
		if i > 0 {
			backupPath = filepath.Join(dir, backupPrefix+stamp+"-"+strconv.Itoa(i)+backupSuffix)
		}
		f, err := os.OpenFile(backupPath, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", i18n.E("err.config_backup_failed", err)
		}
		_, writeErr := f.Write(data)
		closeErr := f.Close()
		if writeErr != nil || closeErr != nil {
			os.Remove(backupPath)
			if writeErr == nil {
				writeErr = closeErr
			}
			return "", i18n.E("err.config_backup_failed", writeErr)
		}
		break
	}
	if err := PruneBackups(path, time.Now()); err != nil {
		return backupPath, i18n.E("err.config_backup_failed", err)
	}
	return backupPath, nil
}

func (c *Config) SaveWithBackup(path string) error {
	if _, err := Backup(path); err != nil {
		return err
	}
	return c.Save(path)
}

func PruneBackups(path string, now time.Time) error {
	dir := backupDir(path)
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	type item struct {
		path    string
		modTime time.Time
	}
	loc := now.Location()
	today := time.Date(now.In(loc).Year(), now.In(loc).Month(), now.In(loc).Day(), 0, 0, 0, 0, loc)
	recentStart := today.AddDate(0, 0, -(backupRecentDays - 1))
	recentDays := map[string]bool{}
	var older []item
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasPrefix(entry.Name(), backupPrefix) || !strings.HasSuffix(entry.Name(), backupSuffix) {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				continue
			}
			return err
		}
		modTime := info.ModTime().In(loc)
		full := filepath.Join(dir, entry.Name())
		if !modTime.Before(recentStart) {
			recentDays[modTime.Format("2006-01-02")] = true
			continue
		}
		older = append(older, item{path: full, modTime: modTime})
	}

	remaining := backupDailyBudget - len(recentDays)
	if remaining < 0 {
		remaining = 0
	}
	sort.Slice(older, func(i, j int) bool { return older[i].modTime.After(older[j].modTime) })
	seenDay := map[string]bool{}
	kept := 0
	for _, entry := range older {
		day := entry.modTime.Format("2006-01-02")
		if !seenDay[day] && kept < remaining {
			seenDay[day] = true
			kept++
			continue
		}
		if err := os.Remove(entry.path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return err
		}
	}
	return nil
}
