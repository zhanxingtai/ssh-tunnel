package sshconfig

import (
	"os"
	"path/filepath"
	"testing"
)

// write writes the lines in a file of the test directory and returns its
// path.
func write(t *testing.T, dir, name string, lines ...string) string {
	t.Helper()
	path := filepath.Join(dir, name)
	content := ""
	for _, line := range lines {
		content += line + "\n"
	}
	if err := os.WriteFile(path, []byte(content), 0o600); err != nil {
		t.Fatalf("write %s: %v", name, err)
	}
	return path
}

// hostOf returns the host with the given name.
func hostOf(t *testing.T, hosts []Host, name string) Host {
	t.Helper()
	for _, h := range hosts {
		if h.Name == name {
			return h
		}
	}
	t.Fatalf("the host %q is missing", name)
	return Host{}
}

func TestParseReadsTheHosts(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"# the servers of the user",
		"Host prod",
		"    HostName 10.0.0.10",
		"    User deploy",
		"    Port 2222",
		"    IdentityFile ~/.ssh/id_ed25519",
		"",
		"Host web",
		"    HostName web.example.com",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(hosts) != 2 {
		t.Fatalf("unexpected number of hosts: %d (%v)", len(hosts), hosts)
	}
	prod := hostOf(t, hosts, "prod")
	if prod.HostName != "10.0.0.10" || prod.User != "deploy" || prod.Port != 2222 {
		t.Errorf("unexpected host %+v", prod)
	}
	if len(prod.IdentityFiles) != 1 || prod.IdentityFiles[0] != "~/.ssh/id_ed25519" {
		t.Errorf("unexpected keys %v", prod.IdentityFiles)
	}
	web := hostOf(t, hosts, "web")
	if web.HostName != "web.example.com" {
		t.Errorf("unexpected host %+v", web)
	}
	if web.Port != 22 {
		t.Errorf("the port is %d, want 22", web.Port)
	}
}

// TestParseIgnoresTheWildcardBlocks makes sure that a block of wildcards
// only holds the defaults of the other hosts.
func TestParseIgnoresTheWildcardBlocks(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"Host *",
		"    User root",
		"    Port 2200",
		"",
		"Host prod",
		"    HostName 10.0.0.10",
		"",
		"Host web-*",
		"    HostName web.example.com",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(hosts) != 1 {
		t.Fatalf("unexpected number of hosts: %d (%v)", len(hosts), hosts)
	}
	prod := hostOf(t, hosts, "prod")
	if prod.User != "root" || prod.Port != 2200 {
		t.Errorf("the defaults were not applied: %+v", prod)
	}
	if prod.HostName != "10.0.0.10" {
		t.Errorf("unexpected host %+v", prod)
	}
}

// TestTheFirstValueWins makes sure that the parser follows the rule of
// OpenSSH: the first value of a keyword is the one that counts.
func TestTheFirstValueWins(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"Host prod",
		"    HostName first.example.com",
		"    HostName second.example.com",
		"",
		"Host prod",
		"    HostName third.example.com",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	prod := hostOf(t, hosts, "prod")
	if prod.HostName != "first.example.com" {
		t.Errorf("the host name is %q, want %q", prod.HostName, "first.example.com")
	}
}

// TestTheKeywordsAreCaseInsensitive makes sure that a file written with
// another case is read.
func TestTheKeywordsAreCaseInsensitive(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"host prod",
		"  hostname 10.0.0.10",
		"  PORT 2222",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	prod := hostOf(t, hosts, "prod")
	if prod.HostName != "10.0.0.10" || prod.Port != 2222 {
		t.Errorf("unexpected host %+v", prod)
	}
}

func TestParseReadsTheForwardingRules(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"Host prod",
		"    HostName 10.0.0.10",
		"    LocalForward 8080 127.0.0.1:80",
		"    LocalForward 127.0.0.1:9090 :3000",
		"    RemoteForward 8443 127.0.0.1:443",
		"    DynamicForward 1080",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	prod := hostOf(t, hosts, "prod")
	if len(prod.Forwards) != 4 {
		t.Fatalf("unexpected number of rules: %v", prod.Forwards)
	}
	if f := prod.Forwards[0]; f.Type != ForwardLocal || f.Listen != "127.0.0.1:8080" || f.Target != "127.0.0.1:80" {
		t.Errorf("unexpected rule %+v", f)
	}
	if f := prod.Forwards[1]; f.Listen != "127.0.0.1:9090" || f.Target != "127.0.0.1:3000" {
		t.Errorf("unexpected rule %+v", f)
	}
	if f := prod.Forwards[2]; f.Type != ForwardRemote || f.Listen != "127.0.0.1:8443" || f.Target != "127.0.0.1:443" {
		t.Errorf("unexpected rule %+v", f)
	}
	if f := prod.Forwards[3]; f.Type != ForwardDynamic || f.Listen != "127.0.0.1:1080" || f.Target != "" {
		t.Errorf("unexpected rule %+v", f)
	}
}

// TestParseFollowsTheIncludeDirective makes sure that the files of an
// Include directive are read.
func TestParseFollowsTheIncludeDirective(t *testing.T) {
	dir := t.TempDir()
	write(t, dir, "extra.conf",
		"Host web",
		"    HostName web.example.com",
	)
	path := write(t, dir, "config",
		"Include "+filepath.Join(dir, "extra.conf"),
		"",
		"Host prod",
		"    HostName 10.0.0.10",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(hosts) != 2 {
		t.Fatalf("unexpected number of hosts: %d (%v)", len(hosts), hosts)
	}
	if got := hostOf(t, hosts, "web").HostName; got != "web.example.com" {
		t.Errorf("the host name is %q", got)
	}
}

// TestParseReadsTheJumpHost makes sure that a host behind a jump host is
// marked: the program cannot reach it yet.
func TestParseReadsTheJumpHost(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"Host prod",
		"    HostName 10.0.0.10",
		"    ProxyJump bastion",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if got := hostOf(t, hosts, "prod").ProxyJump; got != "bastion" {
		t.Errorf("the jump host is %q, want %q", got, "bastion")
	}
}

// TestParseExpandsTheTokens makes sure that the tokens of the manual are
// replaced.
func TestParseExpandsTheTokens(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"Host prod",
		"    HostName 10.0.0.10",
		"    User deploy",
		"    IdentityFile ~/.ssh/id_%h",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	prod := hostOf(t, hosts, "prod")
	if len(prod.IdentityFiles) != 1 {
		t.Fatalf("unexpected keys: %v", prod.IdentityFiles)
	}
	if prod.IdentityFiles[0] != "~/.ssh/id_10.0.0.10" {
		t.Errorf("the key is %q, want %q", prod.IdentityFiles[0], "~/.ssh/id_10.0.0.10")
	}
}

// TestParseIgnoresAMissingFile makes sure that a user without a
// configuration file is not stopped.
func TestParseIgnoresAMissingFile(t *testing.T) {
	hosts, err := Parse([]string{filepath.Join(t.TempDir(), "nothing")})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(hosts) != 0 {
		t.Errorf("unexpected hosts: %v", hosts)
	}
}

// TestParseIgnoresTheNegatedPatterns makes sure that a host that is
// excluded by a block does not get its values.
func TestParseIgnoresTheNegatedPatterns(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"Host * !secret",
		"    User root",
		"",
		"Host secret",
		"    HostName 10.0.0.10",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	secret := hostOf(t, hosts, "secret")
	if secret.User != "" {
		t.Errorf("the excluded host got the values of the block: %+v", secret)
	}
}

// TestParseJoinsTheContinuedLines makes sure that a value split over two
// lines is read.
func TestParseJoinsTheContinuedLines(t *testing.T) {
	dir := t.TempDir()
	path := write(t, dir, "config",
		"Host prod \\",
		"     web",
		"    HostName 10.0.0.10",
	)

	hosts, err := Parse([]string{path})
	if err != nil {
		t.Fatalf("parse: %v", err)
	}
	if len(hosts) != 2 {
		t.Fatalf("unexpected number of hosts: %d (%v)", len(hosts), hosts)
	}
	if got := hostOf(t, hosts, "web").HostName; got != "10.0.0.10" {
		t.Errorf("the host name is %q", got)
	}
}
