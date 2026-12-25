package gui

import (
	"encoding/json"
	"net/http"
	"strings"

	"ssh-tunnel/internal/config"
	"ssh-tunnel/internal/i18n"
	"ssh-tunnel/internal/sshconfig"
)

// sshImportView is a host of an OpenSSH configuration file, the way the
// interface shows it.
type sshImportView struct {
	// Name is the alias of the host.
	Name string `json:"name"`
	// Address is the address of the host with its port.
	Address string `json:"address"`
	// User is the user to log in as.
	User string `json:"user"`
	// KeyPath is the private key of the host, when it names one.
	KeyPath string `json:"keyPath,omitempty"`
	// Forwards is the number of forwarding rules of the host.
	Forwards int `json:"forwards"`
	// Skip tells why the host cannot be imported. It is empty when the
	// host can be imported.
	Skip string `json:"skip,omitempty"`
}

// sshImportList is the answer of the interface.
type sshImportList struct {
	// Source is the file the hosts come from.
	Source string `json:"source"`
	// Hosts are the hosts of the file.
	Hosts []sshImportView `json:"hosts"`
}

// sshImportResult tells what the import did.
type sshImportResult struct {
	// Imported is the number of hosts that were added.
	Imported int `json:"imported"`
	// Tunnels is the number of tunnels that came with them.
	Tunnels int `json:"tunnels"`
	// Skipped holds the hosts that were not added.
	Skipped []config.SkippedHost `json:"skipped"`
}

// sshConfigFile returns the configuration file of OpenSSH that the import
// reads.
func (s *Server) sshConfigFile() (string, error) {
	if s.sshConfig != "" {
		return s.sshConfig, nil
	}
	return sshconfig.DefaultPath()
}

// listSSHImport returns the hosts of the configuration file of OpenSSH.
//
// The file is only read: nothing is written to it.
func (s *Server) listSSHImport(w http.ResponseWriter, r *http.Request) {
	source, err := s.sshConfigFile()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	hosts, err := sshconfig.Parse([]string{source})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}

	s.mu.Lock()
	cfg := s.mgr.Config()
	s.mu.Unlock()

	list := sshImportList{Source: source, Hosts: []sshImportView{}}
	for _, h := range hosts {
		view := sshImportView{
			Name:     h.Name,
			Address:  h.Address(),
			User:     h.User,
			Forwards: len(h.Forwards),
		}
		if len(h.IdentityFiles) > 0 {
			view.KeyPath = h.IdentityFiles[0]
		}
		switch {
		case strings.TrimSpace(h.HostName) == "":
			view.Skip = i18n.T("msg.import_no_address")
		case strings.TrimSpace(h.ProxyJump) != "":
			view.Skip = i18n.T("msg.import_needs_jump", h.ProxyJump)
		case cfg.HostExists(config.HostFromSSH(h)):
			view.Skip = i18n.T("msg.import_already_there")
		}
		list.Hosts = append(list.Hosts, view)
	}
	s.writeJSON(w, list)
}

// importSSHHosts adds the hosts of the configuration file of OpenSSH.
func (s *Server) importSSHHosts(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Names []string `json:"names"`
	}
	if err := json.NewDecoder(r.Body).Decode(&in); err != nil {
		s.writeError(w, http.StatusBadRequest, err)
		return
	}
	source, err := s.sshConfigFile()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	hosts, err := sshconfig.Parse([]string{source})
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	selected, _ := sshconfig.Select(hosts, in.Names)
	if len(selected) == 0 {
		s.writeError(w, http.StatusBadRequest, i18n.E("err.import_no_hosts", source))
		return
	}

	s.mu.Lock()
	cfg := s.mgr.Config()
	result := cfg.ImportSSHHosts(selected)
	err = cfg.SaveWithBackup(s.cfgPath)
	s.mu.Unlock()
	if err != nil {
		s.writeError(w, http.StatusInternalServerError, err)
		return
	}
	s.mgr.Reload(cfg)

	answer := sshImportResult{Skipped: result.Skipped}
	if answer.Skipped == nil {
		answer.Skipped = []config.SkippedHost{}
	}
	for _, h := range result.Imported {
		answer.Imported++
		answer.Tunnels += h.Tunnels
	}
	s.writeJSON(w, answer)
}
