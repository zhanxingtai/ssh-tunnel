package main

import (
	"fmt"
	"strings"

	"ssh-tunnel/internal/console"
	"ssh-tunnel/internal/i18n"
)

type helpChild struct {
	name    string
	summary string
}

type helpTopic struct {
	args     string
	summary  string
	children []helpChild
	options  string
	notes    string
}

func helpText(zh, en string) string {
	if i18n.Get() == i18n.EnUS {
		return en
	}
	return zh
}

func hchild(name, zh, en string) helpChild {
	return helpChild{name: name, summary: helpText(zh, en)}
}

func hopt(spec, zh, en string) string {
	return fmt.Sprintf("  %-31s %s", spec, helpText(zh, en))
}

func hlines(lines ...string) string {
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		if line != "" {
			out = append(out, line)
		}
	}
	return strings.Join(out, "\n")
}

func hargs(en string) string { return en }

func buildHelpTopics() map[string]helpTopic {
	hostOpts := hlines(
		hopt("--name <name>", "显示名（也可作为位置参数给出）", "display name (may also be positional)"),
		hopt("--host <address>", "SSH 服务器地址（必填）", "SSH server address (required)"),
		hopt("--port <port>", "SSH 端口，默认 22", "SSH port, default 22"),
		hopt("--user <user>", "SSH 用户名", "SSH user name"),
		hopt("--auth <type>", "认证方式：password、key 或 agent", "authentication: password, key or agent"),
		hopt("--key <path>", "私钥文件路径（key 认证）", "private key file path (key auth)"),
		hopt("--password <password>", "密码；用 - 从标准输入读取", "password; use - to read from stdin"),
		hopt("--password-env <var>", "从指定环境变量读取密码", "read password from an environment variable"),
		hopt("--passphrase <passphrase>", "私钥口令；用 - 从标准输入读取", "key passphrase; use - to read from stdin"),
		hopt("--passphrase-env <var>", "从指定环境变量读取私钥口令", "read passphrase from an environment variable"),
		hopt("--auto-reconnect", "断线后自动重连", "reconnect automatically after a disconnect"),
		hopt("--no-auto-reconnect", "关闭断线自动重连", "disable automatic reconnect"),
		hopt("--insecure-host-key", "跳过主机密钥校验（不推荐生产环境使用）", "skip host key verification (not recommended)"),
		hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
	)
	tunnelOpts := hlines(
		hopt("--name <name>", "隧道显示名（也可作为位置参数给出）", "display name (may also be positional)"),
		hopt("--host <name|id>", "所属主机的名称或标识", "name or ID of the parent host"),
		hopt("--type <type>", "类型：local、remote、socks5 或 http", "type: local, remote, socks5 or http"),
		hopt("--listen <addr:port>", "监听地址（local 为本机，remote 为远端）", "listen address (local machine or remote server)"),
		hopt("--target <addr:port>", "目标地址；socks5/http 可留空做动态代理", "target address; optional for dynamic socks5/http"),
		hopt("--auto-start", "程序运行时自动启动此隧道", "start this tunnel when the program runs"),
		hopt("--no-auto-start", "关闭自动启动", "disable automatic start"),
		hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
	)
	mechanismNotes := helpText(
		"方式可选：Windows 为 registry；Linux 为 desktop、systemd-user、systemd-system、cron；macOS 为 launchd。省略方式时按当前环境自动选择。",
		"Mechanisms: registry on Windows; desktop, systemd-user, systemd-system or cron on Linux; launchd on macOS. When omitted, the best mechanism for the environment is chosen automatically.",
	)
	tunnelTypeNotes := helpText(
		"隧道类型：local 本地转发（远端服务映射到本地）；remote 远程转发（本地服务映射到远端）；socks5 动态 SOCKS5 代理；http 动态 HTTP CONNECT 代理。\n远程转发的远端监听地址受服务端 sshd_config 的 GatewayPorts 控制。",
		"Tunnel types: local (remote service to local port); remote (local service to remote port); socks5 (dynamic SOCKS5 proxy); http (dynamic HTTP CONNECT proxy).\nA remote forward's listen address is subject to GatewayPorts in the server's sshd_config.",
	)

	hostTopic := helpTopic{
		args:    hargs("<add|edit|remove>"),
		summary: helpText("管理 SSH 主机（ssh-tunnel host 等价于 ssh-tunnel config host）。", "Manage SSH hosts (ssh-tunnel host is equivalent to ssh-tunnel config host)."),
		children: []helpChild{
			hchild("add", "新增主机", "add a host"),
			hchild("edit", "修改已有主机", "edit an existing host"),
			hchild("remove", "删除主机及其隧道", "remove a host and its tunnels"),
		},
		options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
	}
	tunnelTopic := helpTopic{
		args:    hargs("<add|edit|remove>"),
		summary: helpText("管理隧道映射（ssh-tunnel tunnel 等价于 ssh-tunnel config tunnel）。", "Manage tunnels (ssh-tunnel tunnel is equivalent to ssh-tunnel config tunnel)."),
		children: []helpChild{
			hchild("add", "新增隧道", "add a tunnel"),
			hchild("edit", "修改已有隧道", "edit an existing tunnel"),
			hchild("remove", "删除隧道", "remove a tunnel"),
		},
		options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		notes:   tunnelTypeNotes,
	}

	topics := map[string]helpTopic{
		"": {
			summary: helpText("SSH 端口映射与 SOCKS5/HTTP 代理管理工具。不带子命令时默认打开图形界面。", "SSH port forwarding and SOCKS5/HTTP proxy manager. Opens the graphical interface when run without a command."),
			children: []helpChild{
				hchild("ui", "打开图形管理界面（别名 gui）", "open the management interface (alias: gui)"),
				hchild("run", "前台运行指定隧道", "run one tunnel in the foreground"),
				hchild("daemon", "后台运行隧道（无窗口，供自启动使用）", "run tunnels in the background (for autostart)"),
				hchild("tray", "驻留系统托盘", "run in the system tray"),
				hchild("autostart", "配置开机自启动", "manage start-at-login entries"),
				hchild("service", "启动、停止、重启或查看后台实例", "start, stop, restart or inspect the background instance"),
				hchild("config", "管理配置、主机、隧道、令牌与监听地址", "manage configuration, hosts, tunnels, token and address"),
				hchild("host", "管理主机（config host 的快捷方式）", "manage hosts (shortcut for config host)"),
				hchild("tunnel", "管理隧道（config tunnel 的快捷方式）", "manage tunnels (shortcut for config tunnel)"),
				hchild("version", "显示程序版本", "print the program version"),
			},
			options: hlines(
				hopt("--config, -c <file>", "指定配置文件（默认 ~/.config/ssh-tunnel/config.json）", "configuration file (default ~/.config/ssh-tunnel/config.json)"),
				hopt("--addr <addr:port>", "界面监听地址（默认 127.0.0.1:8787）", "interface listen address (default 127.0.0.1:8787)"),
				hopt("--lang <zh-CN|en-US>", "设置输出与界面语言", "set output and interface language"),
				hopt("--no-open", "启动界面时不自动打开窗口或浏览器", "do not open a window or browser automatically"),
			),
			notes: helpText(
				"提示：host 和 tunnel 也可直接作为顶层命令使用，例如 ssh-tunnel host add 与 ssh-tunnel config host add 等价。",
				"Tip: host and tunnel are also top-level aliases, so ssh-tunnel host add is equivalent to ssh-tunnel config host add.",
			),
		},
		"ui": {
			args:    hargs("[--addr <address>] [--config <file>] [--no-open]"),
			summary: helpText("打开图形管理界面（gui 为别名）。Windows 默认使用原生窗口，其它平台默认打开系统浏览器。", "Open the management interface (gui is an alias). Uses the native window on Windows and the system browser on other platforms by default."),
			options: hlines(
				hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
				hopt("--addr <addr:port>", "界面监听地址，优先于配置文件", "interface listen address; overrides the config file"),
				hopt("--no-open", "只启动本地服务，不自动打开窗口/浏览器", "start the server without opening a window or browser"),
			),
		},
		"run": {
			args:    hargs("<name|id> [--config <file>]"),
			summary: helpText("在当前终端前台运行一条隧道，按 Ctrl+C 停止。", "Run one tunnel in the foreground; press Ctrl+C to stop."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
		"daemon": {
			args:    hargs("[--all] [tunnel...] [--config <file>] [--addr <address>]"),
			summary: helpText("后台/常驻运行隧道，供开机自启动或无桌面环境使用。", "Run tunnels in background/daemon mode, for autostart or headless machines."),
			options: hlines(
				hopt("--all", "启动全部隧道（未指定隧道名时生效）", "start all tunnels when no names are given"),
				hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
				hopt("--addr <addr:port>", "同时在该地址开启管理界面（否则 daemon 不开界面）", "also serve the management interface on this address"),
			),
			notes: helpText("不指定隧道名时默认只启动标记了“自动启动”的隧道。", "Without tunnel names, only tunnels marked for automatic start are started."),
		},
		"tray": {
			args:    hargs("[--config <file>]"),
			summary: helpText("启动系统托盘驻留程序并打开管理界面（Windows 支持原生托盘）。", "Run with a system tray icon and the management interface."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
		"version": {
			summary: helpText("打印程序版本号并退出。", "Print the program version and exit."),
		},
		"autostart": {
			args:    hargs("<on|off|status> [mechanism]"),
			summary: helpText("启用、关闭或查看开机自启动。", "Enable, disable or inspect start-at-login registration."),
			children: []helpChild{
				hchild("on", "启用开机自启动", "enable autostart"),
				hchild("off", "关闭开机自启动", "disable autostart"),
				hchild("status", "查看自启动状态", "show autostart status"),
			},
			notes: mechanismNotes,
		},
		"autostart on": {
			args:    hargs("[mechanism]"),
			summary: helpText("为当前桌面用户注册开机自启动。", "Register start-at-login for the current user."),
			notes:   mechanismNotes,
		},
		"autostart off": {
			args:    hargs("[mechanism]"),
			summary: helpText("移除指定的开机自启动项。", "Remove the selected start-at-login entry."),
			notes:   mechanismNotes,
		},
		"autostart status": {
			args:    hargs("[mechanism]"),
			summary: helpText("查看指定开机自启动项是否启用及启动命令。", "Show whether the selected autostart entry is enabled and its command."),
			notes:   mechanismNotes,
		},
		"service": {
			args:    hargs("[--config <file>] <start|stop|restart|status> [mechanism]"),
			summary: helpText("控制已注册的后台实例（与自启动方式联动）。", "Control the registered background instance using its service mechanism."),
			children: []helpChild{
				hchild("start", "启动后台实例", "start the background instance"),
				hchild("stop", "停止后台实例", "stop the background instance"),
				hchild("restart", "重启后台实例", "restart the background instance"),
				hchild("status", "查看后台实例状态", "show background instance status"),
			},
			options: hopt("--config <file>", "配置文件路径（放在操作名之前；start/restart 会传给子进程）", "configuration file (before the action; passed to start/restart child)"),
			notes:   mechanismNotes,
		},
		"config": {
			args:    hargs("<subcommand> [arguments]"),
			summary: helpText("命令行配置管理。host/tunnel 也可直接作为顶层命令使用。", "Command-line configuration management. host and tunnel are also top-level shortcuts."),
			children: []helpChild{
				hchild("path", "显示默认配置文件路径", "print the default configuration path"),
				hchild("list", "列出全部主机与隧道", "list all hosts and tunnels"),
				hchild("show", "以 JSON 显示一个主机或隧道", "show one host or tunnel as JSON"),
				hchild("host", "管理主机", "manage hosts"),
				hchild("tunnel", "管理隧道", "manage tunnels"),
				hchild("token", "管理界面固定访问令牌", "manage the fixed interface access token"),
				hchild("addr", "管理界面监听地址", "manage the interface listen address"),
				hchild("import", "从 OpenSSH 配置导入主机", "import hosts from OpenSSH configuration"),
			},
			options: hopt("--config, -c <file>", "指定配置文件路径（可放在子命令前后）", "configuration file path (before or after the subcommand)"),
		},
		"config path": {
			summary: helpText("打印默认配置文件路径（~/.config/ssh-tunnel/config.json）。", "Print the default configuration path (~/.config/ssh-tunnel/config.json)."),
		},
		"config list": {
			args:    hargs("[--config <file>]"),
			summary: helpText("列出配置文件中的所有主机及其隧道。", "List every host and its tunnels in the configuration."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
		"config show": {
			args:    hargs("<name|id> [--config <file>]"),
			summary: helpText("以格式化 JSON 显示指定主机或隧道（不输出密码和私钥）。", "Print a host or tunnel as JSON (passwords and private keys are not printed)."),
			options: hopt("--config, -c <file>", "指定配置文件路径（放在名称参数之后）", "configuration file path (after the name argument)"),
		},
		"config import": {
			args:    hargs("[name...] [--ssh-config <path>] [--config <file>]"),
			summary: helpText("从 OpenSSH 配置文件导入主机。不带主机别名时只列出可导入项，不修改配置。", "Import hosts from OpenSSH configuration. Without aliases, only lists candidates without changing configuration."),
			options: hlines(
				hopt("--ssh-config <path>", "OpenSSH 配置文件路径（默认 ~/.ssh/config）", "OpenSSH config path (default ~/.ssh/config)"),
				hopt("--config, -c <file>", "目标配置文件路径", "target configuration file path"),
			),
			notes: helpText("需要 ProxyJump 跳板链的主机会被跳过并说明原因；重复的主机不会重复添加。", "Hosts requiring ProxyJump chains are skipped with a reason; duplicate hosts are not added."),
		},
		"config host":   hostTopic,
		"config tunnel": tunnelTopic,
		"config host add": {
			args:    hargs("[name] [options]"),
			summary: helpText("新增一台 SSH 主机。密码与私钥口令优先用环境变量或标准输入提供，避免进入进程列表。", "Add an SSH host. Prefer environment variables or stdin for secrets so they do not appear in the process list."),
			options: hostOpts,
		},
		"config host edit": {
			args:    hargs("<name|id> [options]"),
			summary: helpText("修改已有主机。未给出的选项保持原值；凭据留空保持已存凭据，明确传空字符串则清除。", "Edit a host. Unspecified options keep their current values; omitted credentials are kept."),
			options: hostOpts,
		},
		"config host remove": {
			args:    hargs("<name|id> [--config <file>]"),
			summary: helpText("删除主机、其下所有隧道以及相关凭据（修改前自动备份配置文件）。", "Remove a host, its tunnels and credentials (the previous config file is backed up first)."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
		"config tunnel add": {
			args:    hargs("[name] --host <host> --listen <addr:port> [options]"),
			summary: helpText("在指定主机上新增一条隧道映射。", "Add a tunnel on the selected host."),
			options: tunnelOpts,
			notes:   tunnelTypeNotes,
		},
		"config tunnel edit": {
			args:    hargs("<name|id> [options]"),
			summary: helpText("修改已有隧道。未给出的选项保持原值。", "Edit a tunnel. Unspecified options keep their current values."),
			options: tunnelOpts,
			notes:   tunnelTypeNotes,
		},
		"config tunnel remove": {
			args:    hargs("<name|id> [--config <file>]"),
			summary: helpText("删除指定隧道（修改前自动备份配置文件）。", "Remove a tunnel (the previous config file is backed up first)."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
		"config token": {
			args:    hargs("<set|show|clear>"),
			summary: helpText("管理界面固定访问令牌。令牌保存在凭据存储中，不写入配置文件。", "Manage the fixed interface token. Stored in the credential store, not in the config file."),
			children: []helpChild{
				hchild("set", "设置固定令牌", "set the fixed token"),
				hchild("show", "显示固定令牌", "print the fixed token"),
				hchild("clear", "清除固定令牌", "clear the fixed token"),
			},
		},
		"config token set": {
			args:    hargs("--token <token> | --token - | --token-env <var> [--config <file>]"),
			summary: helpText("设置固定访问令牌（至少 16 个字符），下次启动界面时生效。", "Set the fixed access token (at least 16 characters); applies on next interface start."),
			options: hlines(
				hopt("--token <token>", "直接指定令牌；用 --token - 从标准输入读取", "token value; use --token - to read from stdin"),
				hopt("--token-env <var>", "从环境变量读取令牌（与 --token 二选一）", "read token from an environment variable (alternative to --token)"),
				hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
			),
		},
		"config token show": {
			args:    hargs("[--config <file>]"),
			summary: helpText("打印当前保存的固定访问令牌（未设置时给出提示）。", "Print the stored fixed access token, or a notice if none is set."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
		"config token clear": {
			args:    hargs("[--config <file>]"),
			summary: helpText("清除固定访问令牌，恢复为每次启动随机生成。", "Clear the fixed token and return to a random token per run."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
		"config addr": {
			args:    hargs("<set|show|clear>"),
			summary: helpText("管理管理界面的监听地址（保存在 settings.addr）。", "Manage the management interface listen address (settings.addr)."),
			children: []helpChild{
				hchild("set", "设置监听地址", "set the listen address"),
				hchild("show", "显示当前监听地址", "show the current listen address"),
				hchild("clear", "清除自定义监听地址", "clear the custom listen address"),
			},
			notes: helpText("daemon 只有在配置了非空地址（或命令行给出 --addr）时才开启管理界面。", "The daemon opens the management interface only when a non-empty address is configured or given with --addr."),
		},
		"config addr set": {
			args:    hargs("<addr:port> | --addr <addr:port> [--config <file>]"),
			summary: helpText("设置界面监听地址，例如 127.0.0.1:8787。", "Set the interface listen address, for example 127.0.0.1:8787."),
			options: hlines(
				hopt("--addr <addr:port>", "监听地址（也可作为位置参数给出）", "listen address (may also be positional)"),
				hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
			),
		},
		"config addr show": {
			args:    hargs("[--config <file>]"),
			summary: helpText("打印当前生效的界面监听地址（未设置时显示默认地址）。", "Print the effective interface listen address (or the default when unset)."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
		"config addr clear": {
			args:    hargs("[--config <file>]"),
			summary: helpText("清除自定义监听地址，恢复默认行为（daemon 不再自动开启界面）。", "Clear the custom listen address and restore default behavior."),
			options: hopt("--config, -c <file>", "指定配置文件路径", "configuration file path"),
		},
	}

	// Leaves of service share mechanism notes and a per-action summary.
	serviceActions := []struct{ name, zh, en string }{
		{"start", "启动后台实例；systemd 方式交由 systemd 启动。", "Start the background instance; systemd mechanisms use systemd."},
		{"stop", "停止正在运行的后台实例。", "Stop the running background instance."},
		{"restart", "先停止再启动后台实例。", "Stop and then start the background instance."},
		{"status", "查看后台实例是否正在运行及其 PID/状态。", "Show whether the background instance is running and its state."},
	}
	for _, a := range serviceActions {
		topics["service "+a.name] = helpTopic{
			args:    hargs("[mechanism]"),
			summary: helpText(a.zh, a.en),
			notes:   mechanismNotes + helpText("\n--config 参数需放在操作名之前，例如 ssh-tunnel service --config /path/c.json start。", "\nPut --config before the action, for example ssh-tunnel service --config /path/c.json start."),
		}
	}
	return topics
}

var helpValueFlags = map[string]bool{
	"--config": true, "-c": true, "--addr": true, "--lang": true,
	"--name": true, "--host": true, "--port": true, "--user": true, "--auth": true,
	"--key": true, "--password": true, "--password-env": true,
	"--passphrase": true, "--passphrase-env": true, "--token": true, "--token-env": true,
	"--type": true, "--listen": true, "--target": true, "--ssh-config": true,
}

func canonicalHelpKey(path []string) string {
	parts := append([]string(nil), path...)
	if len(parts) > 0 && parts[0] == "gui" {
		parts[0] = "ui"
	}
	if len(parts) > 0 && (parts[0] == "host" || parts[0] == "tunnel") {
		parts = append([]string{"config"}, parts...)
	}
	return strings.Join(parts, " ")
}

// parseHelpArgs finds -h or --help and resolves the command path in front of
// it. Flag values (for example --password -h) are never mistaken for help flags.
func parseHelpArgs(args []string) (path []string, ok bool, err error) {
	topics := buildHelpTopics()
	current := []string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			break
		}
		if arg == "-h" || arg == "--help" {
			if _, exists := topics[canonicalHelpKey(current)]; !exists {
				return nil, false, i18n.E("err.unknown_command", strings.Join(current, " "))
			}
			return current, true, nil
		}
		if strings.HasPrefix(arg, "-") && arg != "-" {
			if !strings.Contains(arg, "=") && helpValueFlags[arg] && i+1 < len(args) {
				i++
			}
			continue
		}
		candidate := append(append([]string(nil), current...), arg)
		if _, exists := topics[canonicalHelpKey(candidate)]; exists {
			current = candidate
			continue
		}
		currentTopic := topics[canonicalHelpKey(current)]
		if len(currentTopic.children) > 0 {
			return nil, false, i18n.E("err.unknown_command", strings.Join(candidate, " "))
		}
		// Positional arguments such as a host name or mechanism after a leaf
		// command do not change which command's help is shown.
	}
	return nil, false, nil
}

func renderHelp(path []string) string {
	topics := buildHelpTopics()
	topic, ok := topics[canonicalHelpKey(path)]
	if !ok {
		return ""
	}
	command := "ssh-tunnel"
	if len(path) > 0 {
		command += " " + strings.Join(path, " ")
	}
	usageLine := command
	if strings.TrimSpace(topic.args) != "" {
		usageLine += " " + topic.args
	}

	var b strings.Builder
	b.WriteString(helpText("用法:", "Usage:") + "\n  " + usageLine + "\n\n" + topic.summary)
	if len(topic.children) > 0 {
		b.WriteString("\n\n" + helpText("子命令:", "Subcommands:") + "\n")
		width := 0
		for _, child := range topic.children {
			if len(child.name) > width {
				width = len(child.name)
			}
		}
		for i, child := range topic.children {
			fmt.Fprintf(&b, "  %-*s  %s", width, child.name, child.summary)
			if i < len(topic.children)-1 {
				b.WriteByte('\n')
			}
		}
	}
	helpOpt := hopt("-h, --help", "显示当前命令或对应子命令的帮助", "show help for this command or subcommand")
	if topic.options != "" {
		b.WriteString("\n\n" + helpText("选项:", "Options:") + "\n" + topic.options + "\n" + helpOpt)
	} else {
		b.WriteString("\n\n" + helpText("选项:", "Options:") + "\n" + helpOpt)
	}
	if topic.notes != "" {
		b.WriteString("\n\n" + helpText("说明:", "Notes:") + "\n" + topic.notes)
	}
	if len(topic.children) > 0 {
		hintPath := command + " <" + helpText("子命令", "subcommand") + ">"
		b.WriteString("\n\n" + helpText("查看下级帮助: ", "Subcommand help: ") + hintPath + " -h")
	} else {
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func printHelp(path []string) {
	console.Println(renderHelp(path))
}
