# ssh-tunnel

**English** | [简体中文](README.md)

<img src="assets/banner.svg" alt="ssh-tunnel" width="720">

A Go-based SSH port-forwarding and proxy manager (SOCKS5 / HTTP CONNECT) with a native UI,
system tray, and CLI. It supports automatic reconnect, keepalive, host key verification,
and autostart.

## Features

- Local / remote port forwarding and a SOCKS5 / HTTP proxy;
- Live connection status, reconnect on a ladder of delays (3s, 6s, 15s, 30s, 60s by default,
  counted from the start again once a connection held long enough), and a 30s keepalive;
- Failures are shown with a reason and a hint: authentication failure, changed host key,
  local port already in use, and so on;
- Import of the hosts and the forwarding rules of the OpenSSH `~/.ssh/config`;
- Native window (WebView2 on Windows), system tray, and single-instance mode;
- Simplified Chinese / English UI and CLI, with system / dark / light themes;
- Host key verification with TOFU; changed keys are rejected;
- Autostart via the Windows registry, or XDG / systemd / crontab on Linux.

## Installation

Requires Go 1.26 or newer.

```bash
git clone <repo> && cd ssh-tunnel
make build            # bin/ssh-tunnel
make build-windows    # bin/ssh-tunnel.exe
```

Or run `go build -o ssh-tunnel ./cmd/ssh-tunnel`.

Windows needs the WebView2 runtime. Native windows on Linux / macOS require cgo, gtk3, and
webkit2gtk-4.0; build them with `make build-webview`. The default build falls back to the
system browser when no native window is available.

## Quick start

### 1. Prepare authentication

```bash
ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519
```

### 2. Create a configuration

```bash
./ssh-tunnel
```

The default configuration is `~/.config/ssh-tunnel/config.json`; `ssh-tunnel config path`
prints the actual path. If the new location is empty, the legacy
`~/.ssh-tunnel/config.json` is copied there automatically.

Example:

```json
{
  "hosts": [
    {
      "id": "h1a2b3c4d",
      "name": "prod",
      "host": "10.0.0.10",
      "port": 22,
      "auth": { "type": "key", "user": "root", "keyPath": "~/.ssh/id_ed25519" }
    }
  ],
  "tunnels": [
    {
      "id": "t5e6f7a8b",
      "hostId": "h1a2b3c4d",
      "name": "website",
      "type": "local",
      "listen": "127.0.0.1:8080",
      "target": "127.0.0.1:80",
      "autoStart": true
    }
  ]
}
```

Hosts store addresses and credentials; tunnels store mappings. `autoStart` connects the tunnel
when the program starts. An empty `name` falls back to the address, or to the type plus the
listen address. Legacy `profiles` configurations are migrated automatically.

Tunnel types:

| Type | Meaning | `listen` | `target` |
| --- | --- | --- | --- |
| `local` | Local forwarding | Local listen address | Remote target address |
| `remote` | Remote forwarding | Remote listen address | Local target address |
| `socks5` | SOCKS5 proxy | Local listen address | Optional; empty for a dynamic proxy |
| `http` | HTTP CONNECT proxy | Local listen address | Optional; empty for a dynamic proxy |

Authentication:

- `key`: private key; `keyPath` points to the key file, and the passphrase is optional;
- `password`: password;
- `agent`: use the ssh-agent pointed to by `SSH_AUTH_SOCK`.

Passwords, private key texts and passphrases are **not kept in the configuration file**. They
live in the keyring of the system (Windows credential manager, macOS keychain, Linux secret
service); a machine without a usable keyring falls back to the encrypted file `secrets.enc`
next to the configuration file. See [Security notes](#security-notes).

### 3. Usage

```bash
./ssh-tunnel                            # open the UI
./ssh-tunnel run website                # run one tunnel in the foreground
./ssh-tunnel daemon [--all] [tunnel...] # run tunnels in the background (--all starts every tunnel)
./ssh-tunnel tray                       # stay in the system tray (Windows)
./ssh-tunnel autostart on|off|status [method]
./ssh-tunnel service start|stop|restart|status [method]
./ssh-tunnel config list|show|host|tunnel|addr|token|import
./ssh-tunnel config path
./ssh-tunnel host|tunnel ...                 # shortcuts for config host / config tunnel
./ssh-tunnel version
./ssh-tunnel -h                              # or --help, top-level help
./ssh-tunnel host -h                         # help for the host command
./ssh-tunnel host add --help                 # help for the add subcommand
./ssh-tunnel config token set -h             # -h / --help works at every level
```

Parameter placeholders in help are always English (`[name]`, `[options]`, `<file>`). `-h` / `--help` shows hierarchical help for every command and subcommand (positional arguments
before it are ignored, e.g. `host edit NAME -h`). It replaces the former `help` subcommand.
Global options: `--config <file>`, `--addr <address>`, `--no-open`, and
`--lang <zh-CN|en-US>`. `--config` may appear before or after the subcommand.

## Interface

The UI has **Tunnels**, **Logs**, and **Settings** tabs, supports Chinese / English and
system / dark / light themes, and shows the current version and website link in the header.
**Tunnels** is grouped by host and lets you expand, start, stop, edit, or delete tunnels;
**Logs** shows connection and forwarding events in real time.

When a tunnel fails, the reason and a hint are written under its name (for instance
"authentication failed: check the user name, the password and the private key"). The reason
stays visible while the tunnel retries and clears once the connection is back; the raw error
stays in the log.

The host list has an **Import from the SSH configuration** button: the program reads
`~/.ssh/config`, lists the hosts and the forwarding rules it finds, and adds the ones that
are ticked. The file is only read, never written. The hosts that need a jump host
(`ProxyJump`) are marked and skipped, because jump chains are not supported yet.

**Settings** changes the language, theme, autostart, keepalive interval, connection timeout,
and reconnect options (including the "reconnect after a failure" default of new hosts), and
holds the listen address of the interface and the fixed access token.
Saving connection or reconnect settings restarts running tunnels once.
The same `user@host:port` cannot be added twice.

Windows has only one autostart method, so the method selector is hidden; Linux can choose
between XDG, systemd, and crontab.

On a remote deployment the interface only listens on the loopback address of the machine.
Map the management port to the local one through a tunnel (for example local
`127.0.0.1:8788` → remote `127.0.0.1:8787`), then open the address that carries the token;
the local port of the tunnel does not matter. The address the program prints holds a ticket
that is valid for 5 minutes; the session token, which stays valid for the whole life of the
process, is written in the `runtime.json` of the configuration directory (the `url` field).

### Fixed listen address and fixed token

The listen address of the interface is taken from the first source that names one: the
`--addr` option of the command line, then `settings.addr` of the configuration file, then
the default `127.0.0.1:8787`.

While `settings.addr` is empty, the interface uses the default address and the `daemon`
mode opens none: a machine without a desktop does not need one. Once an address is set, the
daemon opens the management interface on it, which helps to manage a machine remotely:

```bash
ssh-tunnel config addr set 127.0.0.1:8787   # the daemon opens the interface too
ssh-tunnel config addr show
ssh-tunnel config addr clear                # back to the default, the daemon opens none
```

The session token is made up for every run by default. With a fixed token the same one is
used every time, so the address does not change:

```bash
ssh-tunnel config token set --token-env SSH_TUNNEL_TOKEN   # read from the environment
ssh-tunnel config token show
ssh-tunnel config token clear                              # back to a random token
```

The token is a secret: like a password, it lives in the system keyring (in an encrypted file
when there is none) and is **never written to `config.json`**. It needs at least 16
characters and takes effect on the next start.

## CLI management

```bash
ssh-tunnel config list
ssh-tunnel config show prod
ssh-tunnel config host add prod \
  --host 10.0.0.10 --port 22 --user deploy --auth key --key ~/.ssh/id_ed25519
ssh-tunnel config host edit prod --port 2200
ssh-tunnel config host remove prod

ssh-tunnel config tunnel add website \
  --host prod --type local --listen 127.0.0.1:8080 --target 127.0.0.1:80 --auto-start
ssh-tunnel config tunnel add proxy \
  --host prod --type socks5 --listen 127.0.0.1:1080
ssh-tunnel config tunnel edit website --target 127.0.0.1:8081
ssh-tunnel config tunnel remove website
```

Host options: `--name`, `--host`, `--port`, `--user`, `--auth`, `--key`, `--password`,
`--passphrase`, `--auto-reconnect`, `--no-auto-reconnect`, `--insecure-host-key`.

Ways of giving a credential (the last two keep it out of the process list):

```bash
# 1) directly (it shows up in the process list)
ssh-tunnel config host add prod --host 10.0.0.10 --user root --password PASSWORD

# 2) from the standard input
echo -n PASSWORD | ssh-tunnel config host add prod --host 10.0.0.10 --user root --password -

# 3) from an environment variable
SSH_TUNNEL_PASSWORD=PASSWORD ssh-tunnel config host add prod \
  --host 10.0.0.10 --user root --password-env SSH_TUNNEL_PASSWORD
```

The passphrase works the same way: `--passphrase`, `--passphrase -`, `--passphrase-env <name>`.
`config show` lists the kinds of credential that are stored, never their values.

Tunnel options: `--name`, `--host`, `--type`, `--listen`, `--target`, `--auto-start`,
`--no-auto-start`.

## Import from the OpenSSH configuration

The servers the user works with are already written in `~/.ssh/config`. The import reads
them, together with the forwarding rules that are in there:

```bash
# without a name: only list them, nothing is written
ssh-tunnel config import

# import the named hosts
ssh-tunnel config import prod web

# use another file
ssh-tunnel config import --ssh-config /etc/ssh/ssh_config
```

| Written in OpenSSH | Imported as |
| --- | --- |
| `Host prod` + `HostName` | a host, named after the alias |
| `User` / `Port` | the user and the port of the host |
| `IdentityFile` | key authentication (the default key or the SSH agent when the file is gone) |
| `LocalForward` | a local forward |
| `RemoteForward` | a remote forward |
| `DynamicForward` | a SOCKS5 proxy |
| `ProxyJump` | skipped, with the reason |

The file is only read, never written. A host that is already there is skipped.
The parser follows ssh_config(5): the keywords are case insensitive, the **first** value of
a keyword wins, a block of wildcards only holds defaults, and the tokens `%h`, `%r`, `%p`
are expanded.

Service management:

```bash
ssh-tunnel autostart on systemd-user
ssh-tunnel autostart status
ssh-tunnel autostart off systemd-user
ssh-tunnel service start|stop|restart|status
```

systemd modes are managed by systemd; cron and desktop modes start and stop the background
process directly, with the PID recorded in `~/.config/ssh-tunnel/daemon.pid`.

## Windows

- `make build-windows` produces `bin/ssh-tunnel.exe` and requires the WebView2 runtime;
- The release archive is `ssh-tunnel-windows-x64.zip`;
- Running it opens the native window and keeps a tray icon; closing the window only minimizes
  to the tray, and **Exit** from the tray menu terminates the program;
- `ssh-tunnel.exe tray` stays in the tray without opening a window;
- Tray and window modes are single-instance;
- Enable autostart on the **Settings** page or with `ssh-tunnel autostart on`; it writes to
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`.

## macOS

- The archives are `ssh-tunnel-darwin-arm64.tar.gz` (Apple silicon) and
  `ssh-tunnel-darwin-x64.tar.gz` (Intel); unpack them and run `./ssh-tunnel`;
- The interface opens in the default browser (the same fallback as on Linux); the program
  itself ships no native window;
- The autostart uses a launchd login item: tick it on the settings page or run
  `ssh-tunnel autostart on`, which writes `~/Library/LaunchAgents/com.ssh-tunnel.plist` and
  starts `ssh-tunnel daemon` at login;
- The credentials live in the login keychain; the keychain may ask for permission the first
  time it is read.

## Linux autostart

Use XDG autostart when a desktop session is available. On headless machines, choose one of:

| Method | Location | Permission | Description |
| --- | --- | --- | --- |
| `systemd-user` | `~/.config/systemd/user/ssh-tunnel.service` | Regular user | Also run `loginctl enable-linger <user>` |
| `systemd-system` | `/etc/systemd/system/ssh-tunnel.service` | Administrator | System service with `User=` |
| `cron` | User crontab `@reboot` | Regular user | No dependencies |

If the method is omitted, it is selected from the environment. Autostart launches
`ssh-tunnel daemon`, which starts only tunnels marked for autostart and writes status changes
to the log.

## User data directory

All user data lives in `~/.config/ssh-tunnel/`:

| File | Description |
| --- | --- |
| `config.json` | Configuration (without passwords and private keys) |
| `backups/` | Configuration backups (pruned automatically by the retention policy below) |
| `update-state.json` | Last daily update-check date and the discovered release |
| `ssh-tunnel-restart.log` | Output from the update restart helper and new process startup (for diagnosing restart failures) |
| `restart-helper-<pid>.exe` | Temporary helper binary used during upgrade restart (stale copies are cleaned up on the next start) |
| `secrets.enc` / `secrets.key` | The encrypted credentials and their key, used by the fallback |
| `ssh-tunnel.log` | Runtime log |
| `ssh-tunnel.lock` | Single-instance lock (unix) |
| `daemon.pid` | The process number of the background instance |
| `runtime.json` | Running instance information (UI address, PID) |

Backup retention: every backup in the last 7 calendar days (including today) is kept. Older backups are grouped by calendar day with at most the newest one kept per day, and only the newest `N` of those daily backups are kept, where `N = max(0, 7 - number of calendar days in the last 7 days that have a backup)`. Multiple backups on one recent day are all kept, so the total number of files can exceed 7.

On Windows this is `C:\Users\<user>\.config\ssh-tunnel\`.

## Failure reasons and reconnects

The interface shows a fixed sentence per reason; the raw error stays in the log:

| Reason | Shown as | What to do |
| --- | --- | --- |
| `auth` | authentication failed | check the user name, the password and the private key |
| `host_key` | the host key does not match the recorded one | confirm whether the server changed its key, then remove the old entry of known_hosts |
| `key_file` | the private key is unusable | the key file cannot be read or parsed |
| `config` | the local settings are wrong, retrying will not help | check the credentials of the host and the known_hosts file |
| `protocol` | no common algorithm with the server | try a newer server or client |
| `unreachable` / `refused` / `dns` | the host is unreachable / the connection was refused / the name could not be resolved | check the address, the port and the network |
| `timeout` | the connection timed out | the handshake did not finish in time |
| `port_in_use` | the local port is already in use | pick another listen address |
| `remote_bind` | the remote port could not be bound | the port may be taken, or `GatewayPorts` of the server does not allow that address |
| `target` | the destination is unreachable | the tunnel is up but the target cannot be reached |
| `permission` / `network` / `closed` | permission denied / the network broke / the connection was closed | — |

The retries follow a ladder: the delay is the *reconnect interval* times 1, 2, 5, 10 and 30,
and stops at the *maximum reconnect interval*. With the default settings that is 3s, 6s, 15s,
30s and 60s. A connection that held for more than 60 seconds starts the count over, so a
short outage does not push the wait to its maximum.

## Security notes

- Passwords, private key texts and passphrases are kept in the keyring of the system (Windows
  credential manager, macOS keychain, Linux secret service), not in the configuration file. A
  machine without a usable keyring stores them in the AES-GCM encrypted file `secrets.enc` of
  the configuration directory (its key is `secrets.key`, mode 0600). The environment variable
  `SSH_TUNNEL_KEYRING=0` keeps every credential out of the keyring.
  The plain text credentials of the older configuration files are moved to the keyring and
  removed from the file when the program starts;
- The local interface of the graphical mode needs a session token (the address that opens the
  page carries a ticket that is valid for five minutes; the session token itself lives in a
  cookie of the browser) and checks the origin of the requests; the credentials themselves are
  never sent to the browser;
- On the command line, `--password -` (standard input) and `--password-env <name>`
  (environment variable) keep the password out of the process list;
- The configuration file has mode 0600 and holds only addresses, user names and key paths;
  prefer keys or ssh-agent;
- The first connection to an unknown host is written to `~/.ssh/known_hosts` (TOFU); later key
  changes are rejected;
- `insecureHostKey: true` skips verification; use it only for temporary testing;
- Remote port forwarding listens only on `127.0.0.1` by default; confirm the remote firewall
  policy before listening on `0.0.0.0`.

## License

This project is licensed under the
[GNU General Public License v3.0](https://www.gnu.org/licenses/gpl-3.0.html).
