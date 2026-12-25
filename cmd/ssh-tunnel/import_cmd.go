package main

import (
	"flag"

	"ssh-tunnel/internal/config"
	"ssh-tunnel/internal/console"
	"ssh-tunnel/internal/i18n"
	"ssh-tunnel/internal/sshconfig"
)

// configImport handles the "config import" command: the hosts of the
// configuration file of OpenSSH.
//
// Without a name the command only lists the hosts it found, so that the
// user sees what is there before anything is written. With names it adds
// the hosts and the forwarding rules that came with them.
func configImport(args []string) error {
	fs := flag.NewFlagSet("config import", flag.ContinueOnError)
	var configFile, sshConfig string
	fs.StringVar(&configFile, "config", "", "配置文件路径")
	fs.StringVar(&sshConfig, "ssh-config", "", "OpenSSH 配置文件路径")
	flagArgs, positional := splitArgs(fs, args)
	if err := fs.Parse(flagArgs); err != nil {
		return err
	}

	source := sshConfig
	if source == "" {
		source, _ = sshconfig.DefaultPath()
	}
	hosts, err := sshconfig.Parse([]string{source})
	if err != nil {
		return err
	}
	if len(hosts) == 0 {
		return i18n.E("err.import_no_hosts", source)
	}

	if len(positional) == 0 {
		printSSHHosts(source, hosts)
		return nil
	}

	path := configFile
	if path == "" {
		path = globalPath
	}
	if path == "" {
		path, _ = config.DefaultPath()
	}
	cfg, err := config.Load(path)
	if err != nil {
		return err
	}
	applyLanguage(cfg)

	selected, missing := sshconfig.Select(hosts, positional)
	for _, name := range missing {
		console.Errorf("%s\n", i18n.T("msg.import_unknown_host", name))
	}
	result := cfg.ImportSSHHosts(selected)
	if err := cfg.SaveWithBackup(path); err != nil {
		return err
	}

	tunnels := 0
	for _, h := range result.Imported {
		tunnels += h.Tunnels
	}
	console.Printf("%s\n", i18n.T("msg.import_done", len(result.Imported), tunnels))
	if len(result.Skipped) > 0 {
		console.Printf("%s\n", i18n.T("msg.import_skipped", len(result.Skipped)))
		for _, s := range result.Skipped {
			console.Printf("%s\n", i18n.T("msg.import_skipped_host", s.Name, s.Reason))
		}
	}
	return nil
}

// printSSHHosts lists the hosts of an OpenSSH configuration file.
func printSSHHosts(source string, hosts []sshconfig.Host) {
	console.Println(i18n.T("msg.import_source", source))
	for _, h := range hosts {
		note := ""
		switch {
		case h.ProxyJump != "":
			note = i18n.T("msg.import_jump", h.ProxyJump)
		case len(h.IdentityFiles) > 0:
			note = i18n.T("msg.import_key", h.IdentityFiles[0])
		}
		if len(h.Forwards) > 0 {
			if note != "" {
				note += " · "
			}
			note += i18n.T("msg.import_forwards", len(h.Forwards))
		}
		console.Printf("%s\n", i18n.T("msg.import_line", h.Name, h.Address(), h.User, note))
	}
	console.Println(i18n.T("msg.import_hint"))
}
