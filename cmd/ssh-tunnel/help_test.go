package main

import (
	"bytes"
	"io"
	"os"
	"strings"
	"testing"

	"ssh-tunnel/internal/i18n"
)

func captureRunOutput(t *testing.T, fn func() error) (string, error) {
	t.Helper()
	old := os.Stdout
	r, w, err := os.Pipe()
	if err != nil {
		t.Fatal(err)
	}
	os.Stdout = w
	done := make(chan string, 1)
	go func() {
		var buf bytes.Buffer
		_, _ = io.Copy(&buf, r)
		_ = r.Close()
		done <- buf.String()
	}()
	runErr := fn()
	_ = w.Close()
	os.Stdout = old
	return <-done, runErr
}

func TestParseHelpArgs(t *testing.T) {
	cases := []struct {
		args []string
		want []string
		ok   bool
		err  bool
	}{
		{args: []string{"-h"}, want: nil, ok: true},
		{args: []string{"--help"}, want: nil, ok: true},
		{args: []string{"host", "-h"}, want: []string{"host"}, ok: true},
		{args: []string{"tunnel", "--help"}, want: []string{"tunnel"}, ok: true},
		{args: []string{"gui", "-h"}, want: []string{"gui"}, ok: true},
		{args: []string{"config", "host", "-h"}, want: []string{"config", "host"}, ok: true},
		{args: []string{"host", "add", "--help"}, want: []string{"host", "add"}, ok: true},
		{args: []string{"config", "host", "edit", "my-host", "-h"}, want: []string{"config", "host", "edit"}, ok: true},
		{args: []string{"--config", "/tmp/c.json", "host", "-h"}, want: []string{"host"}, ok: true},
		{args: []string{"--password", "-h", "host", "add", "--help"}, want: []string{"host", "add"}, ok: true},
		{args: []string{"service", "start", "systemd-user", "-h"}, want: []string{"service", "start"}, ok: true},
		{args: []string{"config", "token", "set", "--help"}, want: []string{"config", "token", "set"}, ok: true},
		{args: []string{"--", "-h"}, ok: false},
		{args: []string{"version"}, ok: false},
		{args: []string{"bogus", "-h"}, err: true},
		{args: []string{"config", "bogus", "--help"}, err: true},
	}
	for _, tc := range cases {
		got, ok, err := parseHelpArgs(tc.args)
		if (err != nil) != tc.err || ok != tc.ok {
			t.Errorf("parseHelpArgs(%v) = (%v, %v, %v), want ok=%v err=%v", tc.args, got, ok, err, tc.ok, tc.err)
			continue
		}
		if tc.ok && strings.Join(got, " ") != strings.Join(tc.want, " ") {
			t.Errorf("parseHelpArgs(%v) path = %v, want %v", tc.args, got, tc.want)
		}
	}
}

func TestEveryHelpTopicRendersInBothLocales(t *testing.T) {
	previous := i18n.Get()
	defer i18n.Set(previous)

	for _, locale := range []string{i18n.ZhCN, i18n.EnUS} {
		i18n.Set(locale)
		topics := buildHelpTopics()
		for key, topic := range topics {
			var path []string
			if key != "" {
				path = strings.Fields(key)
			}
			text := renderHelp(path)
			if !strings.Contains(text, "-h, --help") {
				t.Errorf("%s topic %q lacks help option", locale, key)
			}
			wantHeader := "用法:"
			if locale == i18n.EnUS {
				wantHeader = "Usage:"
			}
			if !strings.Contains(text, wantHeader) || !strings.Contains(text, topic.summary) {
				t.Errorf("%s topic %q is missing header or summary:\n%s", locale, key, text)
			}
			usageLine := strings.Split(text, "\n")[1]
			if strings.Contains(usageLine, `"`) || strings.Contains(usageLine, `\`) {
				t.Errorf("usage line contains a stray quote or backslash: %s", usageLine)
			}
			for _, r := range usageLine {
				if r > 127 {
					t.Errorf("%s topic %q usage syntax is not English/ASCII: %s", locale, key, usageLine)
					break
				}
			}
			if len(topic.children) > 0 {
				wantChildren := "子命令:"
				if locale == i18n.EnUS {
					wantChildren = "Subcommands:"
				}
				if !strings.Contains(text, wantChildren) {
					t.Errorf("topic %q missing children section", key)
				}
			}
		}
	}

	i18n.Set(i18n.ZhCN)
	if got := renderHelp([]string{"host", "add"}); !strings.Contains(got, "ssh-tunnel host add") {
		t.Fatalf("alias help does not use the alias path:\n%s", got)
	}
}

func TestRunHierarchicalHelpAndAliases(t *testing.T) {
	previousLang := i18n.Get()
	defer i18n.Set(previousLang)

	commands := [][]string{
		{"-h"}, {"--help"}, {"ui", "-h"}, {"gui", "--help"}, {"run", "-h"}, {"daemon", "--help"},
		{"tray", "-h"}, {"version", "--help"},
		{"autostart", "-h"}, {"autostart", "on", "-h"}, {"autostart", "off", "--help"}, {"autostart", "status", "-h"},
		{"service", "-h"}, {"service", "start", "-h"}, {"service", "stop", "-h"}, {"service", "restart", "-h"}, {"service", "status", "-h"},
		{"config", "-h"}, {"config", "path", "-h"}, {"config", "list", "-h"}, {"config", "show", "x", "-h"},
		{"config", "import", "-h"}, {"config", "host", "-h"}, {"config", "host", "add", "-h"},
		{"config", "host", "edit", "-h"}, {"config", "host", "remove", "-h"},
		{"config", "tunnel", "-h"}, {"config", "tunnel", "add", "-h"},
		{"config", "tunnel", "edit", "-h"}, {"config", "tunnel", "remove", "-h"},
		{"config", "token", "-h"}, {"config", "token", "set", "-h"}, {"config", "token", "show", "-h"}, {"config", "token", "clear", "-h"},
		{"config", "addr", "-h"}, {"config", "addr", "set", "-h"}, {"config", "addr", "show", "-h"}, {"config", "addr", "clear", "-h"},
		{"host", "-h"}, {"host", "add", "-h"}, {"host", "edit", "web", "--help"}, {"tunnel", "add", "--help"},
	}
	for _, args := range commands {
		out, err := captureRunOutput(t, func() error { return run(append([]string(nil), args...)) })
		if err != nil {
			t.Errorf("run(%v) returned error: %v", args, err)
		}
		if !strings.Contains(out, "用法:") || !strings.Contains(out, "ssh-tunnel") {
			t.Errorf("run(%v) did not print help:\n%s", args, out)
		}
	}

	out, err := captureRunOutput(t, func() error { return run([]string{"--lang", "en-US", "config", "tunnel", "add", "--help"}) })
	if err != nil || !strings.Contains(out, "Usage:") || !strings.Contains(out, "Options:") {
		t.Fatalf("English help failed: err=%v\n%s", err, out)
	}
	i18n.Set(i18n.ZhCN)

	if _, err := captureRunOutput(t, func() error { return run([]string{"help"}) }); err == nil {
		t.Error("legacy help subcommand should no longer be accepted")
	}
}
