// Package sshconfig reads the configuration files of OpenSSH.
//
// The files of the user hold the servers they work with: the address, the
// user, the key and the forwarding rules. Reading them saves the user from
// typing the same information twice.
//
// The parser follows the rules of ssh_config(5) where it matters: the
// keywords are case insensitive, the first value of a keyword wins, a block
// of wildcards only holds defaults, and the values may use the tokens of
// the manual (%h, %r, %p, %u, %l).
package sshconfig

import (
	"bufio"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

// The kinds of forwarding rules.
const (
	// ForwardLocal is a rule that listens locally and reaches the
	// destination through the SSH server.
	ForwardLocal = "local"
	// ForwardRemote is a rule that the SSH server listens on and that
	// reaches a local destination.
	ForwardRemote = "remote"
	// ForwardDynamic is a SOCKS5 proxy: the destination is chosen by the
	// client.
	ForwardDynamic = "dynamic"
)

// maxIncludeDepth is the number of nested Include directives that are
// followed. It keeps a cycle in the files from looping forever.
const maxIncludeDepth = 8

// Forward is a forwarding rule of a host.
type Forward struct {
	// Type is one of ForwardLocal, ForwardRemote and ForwardDynamic.
	Type string
	// Listen is the address the rule listens on. For a remote rule it
	// is the address of the SSH server.
	Listen string
	// Target is the destination of the rule. It is empty for a dynamic
	// rule.
	Target string
}

// Host is a host of an OpenSSH configuration file.
type Host struct {
	// Name is the alias of the host.
	Name string
	// HostName is the address to connect to.
	HostName string
	// Port is the port of the SSH server.
	Port int
	// User is the user to log in as.
	User string
	// IdentityFiles are the private keys the host uses.
	IdentityFiles []string
	// ProxyJump is the jump host of the host. It is empty when the host
	// is reached directly.
	ProxyJump string
	// Forwards are the forwarding rules of the host.
	Forwards []Forward
}

// Address returns the address of the host with its port.
func (h Host) Address() string {
	port := h.Port
	if port == 0 {
		port = 22
	}
	return h.HostName + ":" + strconv.Itoa(port)
}

// DefaultPath returns the path of the configuration file of the user.
func DefaultPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, ".ssh", "config"), nil
}

// Parse reads the given configuration files and returns the hosts they
// describe.
//
// A file that does not exist is skipped: not every user has one.
func Parse(paths []string) ([]Host, error) {
	p := &parser{seen: map[string]bool{}}
	for _, path := range paths {
		if err := p.parseFile(path, 0); err != nil {
			return nil, err
		}
	}
	return p.hosts(), nil
}

// Select returns the hosts with the given names and the names that were not
// found.
func Select(hosts []Host, names []string) ([]Host, []string) {
	var selected []Host
	var missing []string
	for _, name := range names {
		found := false
		for _, h := range hosts {
			if h.Name == name {
				selected = append(selected, h)
				found = true
				break
			}
		}
		if !found {
			missing = append(missing, name)
		}
	}
	return selected, missing
}

// parser collects the blocks of the configuration files.
type parser struct {
	blocks []block
	// seen holds the files that were read, so that a cycle in the
	// Include directives does not loop forever.
	seen map[string]bool
}

// block is a Host block of a configuration file.
type block struct {
	// patterns are the host names the block applies to.
	patterns []string
	// values holds the keywords of the block. A keyword may appear more
	// than once.
	values map[string][]string
	// order holds the keywords in the order they appear in the file. The
	// forwarding rules keep the order of the file, so the tunnels of an
	// import are always in the same order.
	order []string
}

// parseFile reads one configuration file.
func (p *parser) parseFile(path string, depth int) error {
	if depth > maxIncludeDepth {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		abs = path
	}
	if p.seen[abs] {
		return nil
	}
	p.seen[abs] = true

	f, err := os.Open(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	defer f.Close()

	lines, err := readLines(f)
	if err != nil {
		return err
	}

	base := filepath.Dir(abs)
	current := -1
	for _, line := range lines {
		key, value, ok := splitDirective(line)
		if !ok {
			continue
		}
		switch strings.ToLower(key) {
		case "host":
			p.blocks = append(p.blocks, block{
				patterns: strings.Fields(value),
				values:   map[string][]string{},
			})
			current = len(p.blocks) - 1
		case "match":
			// The conditions of a Match block are not evaluated: the
			// block is skipped until the next Host.
			current = -1
		case "include":
			if err := p.include(value, base, depth); err != nil {
				return err
			}
		default:
			if current < 0 {
				continue
			}
			k := strings.ToLower(key)
			if _, ok := p.blocks[current].values[k]; !ok {
				p.blocks[current].order = append(p.blocks[current].order, k)
			}
			p.blocks[current].values[k] = append(p.blocks[current].values[k], value)
		}
	}
	return nil
}

// include reads the files of an Include directive.
func (p *parser) include(value, base string, depth int) error {
	for _, pattern := range strings.Fields(value) {
		path := expandHome(pattern)
		if !filepath.IsAbs(path) {
			// OpenSSH looks for a relative pattern in the directory of
			// the user.
			home, err := os.UserHomeDir()
			if err != nil {
				continue
			}
			path = filepath.Join(home, ".ssh", path)
		}
		matches, err := filepath.Glob(path)
		if err != nil {
			continue
		}
		if len(matches) == 0 {
			// A pattern without a wildcard that does not exist is
			// simply skipped.
			if _, err := os.Stat(path); err != nil {
				continue
			}
			matches = []string{path}
		}
		for _, match := range matches {
			if err := p.parseFile(match, depth+1); err != nil {
				return err
			}
		}
	}
	return nil
}

// hosts builds the hosts of the blocks. Only the blocks that name a host
// are used: a block of wildcards holds the defaults of the others.
func (p *parser) hosts() []Host {
	var out []Host
	for _, b := range p.blocks {
		for _, name := range b.patterns {
			if isWildcard(name) {
				continue
			}
			out = append(out, p.build(name))
		}
	}
	return out
}

// build collects the values that apply to a host.
func (p *parser) build(name string) Host {
	h := Host{Name: name, Port: 0}
	seen := map[string]bool{}
	for _, b := range p.blocks {
		if !b.matches(name) {
			continue
		}
		for _, key := range b.order {
			values := b.values[key]
			switch key {
			case "hostname":
				if !setOnce(seen, key) {
					continue
				}
				h.HostName = values[0]
			case "port":
				if !setOnce(seen, key) {
					continue
				}
				if port, err := strconv.Atoi(values[0]); err == nil {
					h.Port = port
				}
			case "user":
				if !setOnce(seen, key) {
					continue
				}
				h.User = values[0]
			case "proxyjump":
				if !setOnce(seen, key) {
					continue
				}
				h.ProxyJump = values[0]
			case "identityfile":
				h.IdentityFiles = append(h.IdentityFiles, values...)
			case "localforward", "remoteforward", "dynamicforward":
				for _, value := range values {
					if f, ok := parseForward(key, value); ok {
						h.Forwards = append(h.Forwards, f)
					}
				}
			}
		}
	}
	h.HostName = expandTokens(h.HostName, h)
	h.User = expandTokens(h.User, h)
	for i, key := range h.IdentityFiles {
		h.IdentityFiles[i] = expandTokens(key, h)
	}
	if h.Port == 0 {
		h.Port = 22
	}
	return h
}

// setOnce reports whether the keyword was already set. The first value of a
// keyword wins, like in OpenSSH.
func setOnce(seen map[string]bool, key string) bool {
	if seen[key] {
		return false
	}
	seen[key] = true
	return true
}

// matches reports whether the block applies to a host.
func (b *block) matches(name string) bool {
	positive := false
	hasPositive := false
	for _, pattern := range b.patterns {
		if strings.HasPrefix(pattern, "!") {
			if matchPattern(strings.TrimPrefix(pattern, "!"), name) {
				return false
			}
			continue
		}
		hasPositive = true
		if matchPattern(pattern, name) {
			positive = true
		}
	}
	if !hasPositive {
		// A list of negations only matches what it does not exclude.
		return true
	}
	return positive
}

// isWildcard reports whether a pattern matches more than one host.
func isWildcard(pattern string) bool {
	return strings.ContainsAny(pattern, "*?")
}

// matchPattern matches a host name against the pattern of a block. The
// wildcards of OpenSSH are the ones of the shell.
func matchPattern(pattern, name string) bool {
	if !isWildcard(pattern) {
		return pattern == name
	}
	var sb strings.Builder
	sb.WriteString("^")
	for _, r := range pattern {
		switch r {
		case '*':
			sb.WriteString(".*")
		case '?':
			sb.WriteString(".")
		default:
			sb.WriteString(regexp.QuoteMeta(string(r)))
		}
	}
	sb.WriteString("$")
	re, err := regexp.Compile(sb.String())
	if err != nil {
		return false
	}
	return re.MatchString(name)
}

// parseForward turns the value of a forwarding keyword into a rule.
func parseForward(key, value string) (Forward, bool) {
	fields := strings.Fields(value)
	if len(fields) == 0 {
		return Forward{}, false
	}
	kind := ForwardLocal
	switch key {
	case "remoteforward":
		kind = ForwardRemote
	case "dynamicforward":
		kind = ForwardDynamic
	}
	host, port, ok := splitAddress(fields[0])
	if !ok {
		return Forward{}, false
	}
	listen := net.JoinHostPort(host, port)
	if kind == ForwardDynamic {
		return Forward{Type: kind, Listen: listen}, true
	}
	if len(fields) < 2 {
		return Forward{}, false
	}
	target, ok := splitTarget(fields[1])
	if !ok {
		return Forward{}, false
	}
	return Forward{Type: kind, Listen: listen, Target: target}, true
}

// splitAddress splits the address of a forwarding rule into its host and
// its port. A rule without a host listens on the loopback address.
func splitAddress(value string) (string, string, bool) {
	if host, port, err := net.SplitHostPort(value); err == nil {
		return host, port, true
	}
	if _, err := strconv.Atoi(value); err == nil {
		return "127.0.0.1", value, true
	}
	return "", "", false
}

// splitTarget splits the destination of a forwarding rule. A destination
// without a host is the loopback address.
func splitTarget(value string) (string, bool) {
	host, port, err := net.SplitHostPort(value)
	if err != nil {
		return "", false
	}
	if host == "" {
		host = "127.0.0.1"
	}
	return net.JoinHostPort(host, port), true
}

// expandTokens replaces the tokens of the ssh_config manual.
func expandTokens(value string, h Host) string {
	if !strings.Contains(value, "%") {
		return value
	}
	host := h.HostName
	if host == "" {
		host = h.Name
	}
	local, err := user.Current()
	localUser := ""
	if err == nil {
		localUser = local.Username
	}
	hostname, err := os.Hostname()
	if err != nil {
		hostname = "localhost"
	}
	replacer := strings.NewReplacer(
		"%%", "\x00",
		"%h", host,
		"%r", h.User,
		"%p", strconv.Itoa(h.Port),
		"%u", localUser,
		"%l", hostname,
	)
	return strings.ReplaceAll(replacer.Replace(value), "\x00", "%")
}

// expandHome replaces the leading ~ of a path with the home directory.
func expandHome(path string) string {
	if !strings.HasPrefix(path, "~") {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return path
	}
	if path == "~" {
		return home
	}
	if strings.HasPrefix(path, "~/") || strings.HasPrefix(path, `~\`) {
		return filepath.Join(home, path[2:])
	}
	return path
}

// readLines reads the lines of a file and joins the ones that end with a
// backslash.
func readLines(f *os.File) ([]string, error) {
	var lines []string
	var pending string
	scanner := bufio.NewScanner(f)
	scanner.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if pending != "" {
			line = strings.TrimSpace(pending + " " + line)
			pending = ""
		}
		if strings.HasSuffix(line, `\`) {
			pending = strings.TrimSuffix(line, `\`)
			continue
		}
		if line == "" {
			continue
		}
		lines = append(lines, stripComment(line))
	}
	if err := scanner.Err(); err != nil {
		return nil, err
	}
	if pending != "" {
		lines = append(lines, stripComment(pending))
	}
	return lines, nil
}

// splitDirective splits a line into its keyword and its value.
func splitDirective(line string) (string, string, bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return "", "", false
	}
	if i := strings.IndexAny(line, " \t="); i >= 0 {
		key := strings.TrimSpace(line[:i])
		value := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line[i:]), "="))
		if key == "" {
			return "", "", false
		}
		return key, value, true
	}
	return line, "", true
}

// stripComment removes the comment of a line. A hash only starts a comment
// at the beginning of the line or after a space: it belongs to the value
// otherwise.
func stripComment(line string) string {
	for i := 0; i < len(line); i++ {
		if line[i] != '#' {
			continue
		}
		if i == 0 || line[i-1] == ' ' || line[i-1] == '\t' {
			return strings.TrimSpace(line[:i])
		}
	}
	return line
}
