package config

import (
	"bytes"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"testing"
	"time"
)

func TestSaveWithBackupKeepsPreviousFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	cfg := Default()
	if err := cfg.Save(path); err != nil {
		t.Fatal(err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	h := NewHost()
	h.Host = "example.com"
	h.Auth.Password = "secret"
	cfg.UpsertHost(h)
	if err := cfg.SaveWithBackup(path); err != nil {
		t.Fatal(err)
	}

	backups, err := filepath.Glob(filepath.Join(dir, BackupDirName, "*.json"))
	if err != nil || len(backups) != 1 {
		t.Fatalf("expected one backup, got %v (%v)", backups, err)
	}
	got, err := os.ReadFile(backups[0])
	if err != nil || !bytes.Equal(got, before) {
		t.Fatalf("backup does not match the previous file: %v", err)
	}
	info, _ := os.Stat(backups[0])
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o077 != 0 {
		t.Errorf("backup is readable by other users: %v", info.Mode())
	}
}

func TestPruneBackupsRetention(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	bdir := filepath.Join(dir, BackupDirName)
	if err := os.MkdirAll(bdir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local)
	put := func(name string, at time.Time) string {
		p := filepath.Join(bdir, name)
		if err := os.WriteFile(p, []byte(name), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		return p
	}

	day := func(offset, hour int) time.Time {
		return time.Date(now.Year(), now.Month(), now.Day()-offset, hour, 0, 0, 0, time.Local)
	}
	// Two recent calendar days used: 7 - 2 = 5 daily slots remain for older backups.
	recent1 := put("config-recent-1.json", day(0, 8))
	recent2 := put("config-recent-2.json", day(0, 11))
	recent3 := put("config-recent-3.json", day(2, 9))
	var olderKeep []string
	for offset := 7; offset <= 11; offset++ {
		olderKeep = append(olderKeep, put("config-day-"+strconv.Itoa(offset)+".json", day(offset, 20)))
	}
	duplicateMorning := put("config-day-7-morning.json", day(7, 8))
	beyondQuota1 := put("config-day-12.json", day(12, 20))
	beyondQuota2 := put("config-day-20.json", day(20, 20))
	unrelated := filepath.Join(bdir, "manual.json")
	if err := os.WriteFile(unrelated, []byte("keep"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := PruneBackups(path, now); err != nil {
		t.Fatal(err)
	}
	for _, keep := range append(append([]string{recent1, recent2, recent3}, olderKeep...), unrelated) {
		if _, err := os.Stat(keep); err != nil {
			t.Errorf("%s should have been kept: %v", filepath.Base(keep), err)
		}
	}
	for _, remove := range []string{duplicateMorning, beyondQuota1, beyondQuota2} {
		if _, err := os.Stat(remove); !os.IsNotExist(err) {
			t.Errorf("%s should have been removed (err=%v)", filepath.Base(remove), err)
		}
	}
	if err := PruneBackups(filepath.Join(t.TempDir(), "missing.json"), now); err != nil {
		t.Errorf("missing backup directory should not fail: %v", err)
	}
}

func TestPruneBackupsFullWeekLeavesNoOlderSlots(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.json")
	bdir := filepath.Join(dir, BackupDirName)
	if err := os.MkdirAll(bdir, 0o700); err != nil {
		t.Fatal(err)
	}
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.Local)
	var recent []string
	for offset := 0; offset < 7; offset++ {
		at := time.Date(now.Year(), now.Month(), now.Day()-offset, 10, 0, 0, 0, time.Local)
		p := filepath.Join(bdir, "config-day-"+strconv.Itoa(offset)+".json")
		if err := os.WriteFile(p, []byte("recent"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Chtimes(p, at, at); err != nil {
			t.Fatal(err)
		}
		recent = append(recent, p)
	}
	oldPath := filepath.Join(bdir, "config-old.json")
	oldTime := time.Date(now.Year(), now.Month(), now.Day()-7, 10, 0, 0, 0, time.Local)
	if err := os.WriteFile(oldPath, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(oldPath, oldTime, oldTime); err != nil {
		t.Fatal(err)
	}

	if err := PruneBackups(path, now); err != nil {
		t.Fatal(err)
	}
	for _, p := range recent {
		if _, err := os.Stat(p); err != nil {
			t.Errorf("recent backup %s should be kept: %v", filepath.Base(p), err)
		}
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Errorf("older backup should be removed when no slots remain (err=%v)", err)
	}
}
