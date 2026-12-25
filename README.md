# ssh-tunnel

[English](README.en.md) | **简体中文**

<img src="assets/banner.svg" alt="ssh-tunnel" width="720">

用 Go 实现的 SSH 端口映射与代理管理工具（SOCKS5 / HTTP CONNECT），提供原生管理界面、系统托盘和命令行。
支持自动重连、保活、主机密钥校验与开机自启动。

## 功能

- 本地 / 远程端口映射与 SOCKS5 / HTTP 代理；
- 连接状态实时展示，断线后按阶梯退避重连（默认 3s → 6s → 15s → 30s → 60s），连接稳定后重新计数，默认 30s 保活；
- 失败原因分类显示：认证失败、主机密钥变更、本地端口被占用、远端绑定失败等，每类原因都有固定的说明与处理建议；
- 从 OpenSSH 的 `~/.ssh/config` 导入主机与转发规则；
- 原生窗口（Windows WebView2）与系统托盘，单实例运行；
- 界面与命令行支持简体中文 / English，支持跟随系统 / 深色 / 浅色主题；
- 主机密钥校验，未知主机 TOFU，密钥变更拒绝连接；
- Windows 注册表自启动；Linux 支持 XDG、systemd 用户 / 系统服务与 crontab。

## 安装

需要 Go 1.26 及以上。

```bash
git clone <repo> && cd ssh-tunnel
make build            # bin/ssh-tunnel
make build-windows    # bin/ssh-tunnel.exe
```

也可以直接 `go build -o ssh-tunnel ./cmd/ssh-tunnel`。

Windows 需要 WebView2 运行时；Linux / macOS 的原生窗口需要 cgo、gtk3 与 webkit2gtk-4.0，
可用 `make build-webview` 构建。默认构建在没有原生窗口时回退到系统浏览器。

## 快速开始

### 1. 准备认证

```bash
ssh-keygen -t ed25519 -f ~/.ssh/id_ed25519
```

### 2. 新建配置

```bash
./ssh-tunnel
```

默认配置为 `~/.config/ssh-tunnel/config.json`，`ssh-tunnel config path` 可打印实际路径。
旧版的 `~/.ssh-tunnel/config.json` 会在新位置为空时自动复制过来。

配置示例：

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

主机保存地址和认证信息；隧道保存映射关系，`autoStart` 表示程序运行时自动连接。
`name` 留空时分别回退为地址、类型加监听地址。旧版 `profiles` 会自动迁移成主机与隧道。

隧道类型：

| 类型 | 含义 | `listen` | `target` |
| --- | --- | --- | --- |
| `local` | 本地转发 | 本地监听地址 | 远端目标地址 |
| `remote` | 远程转发 | 远端监听地址 | 本地目标地址 |
| `socks5` | SOCKS5 代理 | 本地监听地址 | 可选，留空为动态代理 |
| `http` | HTTP CONNECT 代理 | 本地监听地址 | 可选，留空为动态代理 |

认证方式：

- `key`：私钥，`keyPath` 指向私钥文件，私钥口令可选；
- `password`：密码；
- `agent`：使用 `SSH_AUTH_SOCK` 指向的 ssh-agent。

密码、私钥内容与私钥口令**不保存在配置文件里**，而是放在系统密钥环中
（Windows 凭据管理器 / macOS 钥匙串 / Linux Secret Service）；系统没有可用密钥环时，
退回到配置目录下的加密文件 `secrets.enc`。详见 [安全说明](#安全说明)。

### 3. 使用

```bash
./ssh-tunnel                            # 打开图形界面
./ssh-tunnel run website                # 前台运行单个隧道
./ssh-tunnel daemon [--all] [隧道...]    # 后台运行隧道（--all 启动全部隧道）
./ssh-tunnel tray                       # 驻留系统托盘（Windows）
./ssh-tunnel autostart on|off|status [方式]
./ssh-tunnel service start|stop|restart|status [方式]
./ssh-tunnel config list|show|host|tunnel|addr|token|import
./ssh-tunnel config path
./ssh-tunnel host|tunnel ...                 # 分别等价于 config host / config tunnel
./ssh-tunnel version
./ssh-tunnel -h                              # 或 --help，显示主命令帮助
./ssh-tunnel host -h                         # 显示 host 子命令帮助
./ssh-tunnel host add --help                 # 显示 add 子命令帮助
./ssh-tunnel config token set -h             # 任意子命令层级都可用 -h / --help
```

帮助中的参数占位符统一使用英文（如 `[name]`、`[options]`、`<file>`）。帮助参数 `-h` / `--help` 支持逐级查看帮助（也兼容旧式输入位置，如 `host edit NAME -h`）；
原 `help` 子命令已由 `-h` / `--help` 取代。全局参数：`--config <文件>`、`--addr <地址>`、`--no-open`、`--lang <zh-CN|en-US>`。
`--config` 可以放在子命令前后。

## 界面

界面包含「隧道」「日志」「设置」三个页签，支持中英文切换和跟随系统 / 深色 / 浅色主题，
页头显示当前版本与官网链接。「隧道」按主机分组，可展开查看、启停、编辑或删除隧道；
「日志」实时显示连接与转发事件。

隧道出错时，名称下方直接显示失败原因与处理建议（例如「认证失败：用户名、密码或私钥不正确。」），
重连期间原因仍然保留，直到连接恢复。原始错误信息留在日志里。

主机列表下方有「从 SSH 配置导入」按钮：程序读取 `~/.ssh/config`，列出里面的主机与转发规则，
勾选后一并导入。文件只读，不会被改写；需要跳板主机（`ProxyJump`）的主机会被标出来并跳过，
因为本程序还不支持跳板链。

「设置」可修改语言、主题、开机自启动、保活间隔、连接超时与重连参数（含新建主机的
「断线后自动重连」默认值），还可设置界面的监听地址与固定访问令牌。连接与重连参数保存后，
运行中的隧道会自动重启一次。同一 `user@host:port` 不能重复添加。

Windows 只有启动项一种自启动方式，界面会隐藏“方式”选择；Linux 可在 XDG、systemd 与
crontab 间选择。

远程部署时，界面只监听本机的回环地址。先用隧道把管理端口映射到本地（例如本地
`127.0.0.1:8788` → 远端 `127.0.0.1:8787`），再打开带令牌的地址即可，
隧道用哪个本地端口都不影响界面的增删改。程序启动时打印的地址里带的是 5 分钟有效的
短时票据；整个进程生命周期内都有效的会话令牌写在配置目录下的 `runtime.json` 里
（`url` 字段），远程部署可以用它打开界面。

### 固定监听地址与固定令牌

界面监听地址按这个顺序确定：命令行的 `--addr` > 配置文件里的 `settings.addr` >
默认的 `127.0.0.1:8787`。

配置文件里 `settings.addr` 留空时，界面用默认地址，`daemon` 模式也不开启界面——没有
桌面的机器不需要它。设了地址之后，`daemon` 会在这个地址上开启管理界面，方便远程管理：

```bash
ssh-tunnel config addr set 127.0.0.1:8787   # daemon 也会开启界面
ssh-tunnel config addr show
ssh-tunnel config addr clear                # 回到默认，daemon 不再开启界面
```

会话令牌默认每次启动随机生成。设了固定令牌之后，每次启动都用同一个，地址不再变化：

```bash
ssh-tunnel config token set --token-env SSH_TUNNEL_TOKEN   # 从环境变量读，避免进进程列表
ssh-tunnel config token show
ssh-tunnel config token clear                              # 恢复成每次随机生成
```

令牌是机密，和密码一样存在系统密钥环里（不可用时退回加密文件），**不写进
`config.json`**。令牌至少 16 个字符，设置后在下一次启动时生效。

## 命令行管理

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

主机选项：`--name`、`--host`、`--port`、`--user`、`--auth`、`--key`、`--password`、
`--passphrase`、`--auto-reconnect`、`--no-auto-reconnect`、`--insecure-host-key`。

凭据的给法（三选一，后者不会把密码留在进程列表里）：

```bash
# 1) 直接给（会出现在进程列表里）
ssh-tunnel config host add prod --host 10.0.0.10 --user root --password 密码

# 2) 从标准输入读
echo -n 密码 | ssh-tunnel config host add prod --host 10.0.0.10 --user root --password -

# 3) 从环境变量读
SSH_TUNNEL_PASSWORD=密码 ssh-tunnel config host add prod \
  --host 10.0.0.10 --user root --password-env SSH_TUNNEL_PASSWORD
```

私钥口令同理：`--passphrase`、`--passphrase -`、`--passphrase-env <变量名>`。

`config show` 只列出存了哪几类凭据，不打印凭据本身。

隧道选项：`--name`、`--host`、`--type`、`--listen`、`--target`、`--auto-start`、
`--no-auto-start`。

## 从 OpenSSH 配置导入

`~/.ssh/config` 里已经写着那些服务器。导入把它们读进来，连同里面的转发规则：

```bash
# 不带名字：只列出，不写入
ssh-tunnel config import

# 按名字导入
ssh-tunnel config import prod web

# 换一个文件
ssh-tunnel config import --ssh-config /etc/ssh/ssh_config
```

导入的规则：

| OpenSSH 里的写法 | 导入之后 |
| --- | --- |
| `Host prod` + `HostName` | 一台主机，显示名用别名 |
| `User` / `Port` | 主机的用户与端口 |
| `IdentityFile` | 私钥认证（文件不存在时退回默认私钥或 SSH Agent） |
| `LocalForward` | 一条本地转发隧道 |
| `RemoteForward` | 一条远程转发隧道 |
| `DynamicForward` | 一条 SOCKS5 代理隧道 |
| `ProxyJump` | 跳过，并说明需要跳板主机 |

文件只读，不会被改写。已经存在同地址同用户的主机会被跳过。
解析遵循 ssh_config(5) 的规则：关键字不区分大小写，同一个关键字取**第一个**出现的值，
`Host *` 这类通配块只提供默认值，`%h`、`%r`、`%p` 等记号会被展开。

服务管理：

```bash
ssh-tunnel autostart on systemd-user
ssh-tunnel autostart status
ssh-tunnel autostart off systemd-user
ssh-tunnel service start|stop|restart|status
```

systemd 由服务管理器启停；cron 与 desktop 方式直接启停后台进程，PID 记录在
`~/.config/ssh-tunnel/daemon.pid`。

## Windows

- `make build-windows` 生成 `bin/ssh-tunnel.exe`，需要 WebView2 运行时；
- 发行包为 `ssh-tunnel-windows-x64.zip`；
- 运行后打开原生窗口并驻留托盘，关闭窗口只缩到托盘，从托盘菜单选择「退出」才结束程序；
- `ssh-tunnel.exe tray` 只驻留托盘，不打开窗口；
- 托盘与窗口模式都是单实例；
- 开机自启动可在「设置」页勾选，或运行 `ssh-tunnel autostart on`，写入
  `HKCU\Software\Microsoft\Windows\CurrentVersion\Run`。

## macOS

- 发行包为 `ssh-tunnel-darwin-arm64.tar.gz`（Apple 芯片）与 `ssh-tunnel-darwin-x64.tar.gz`
  （Intel），解压后直接运行 `./ssh-tunnel`；
- 界面在系统默认浏览器里打开（与 Linux 的回退形态相同），程序本身不装原生窗口；
- 开机自启动用 launchd 的登录项：在「设置」页勾选，或运行 `ssh-tunnel autostart on`，
  写入 `~/Library/LaunchAgents/com.ssh-tunnel.plist`，登录后自动运行 `ssh-tunnel daemon`；
- 密码等凭据存在登录钥匙串里；首次访问时钥匙串可能弹一次授权提示，允许即可。

## Linux 开机自启动

有桌面会话时使用 XDG 自启动；无桌面环境时可选：

| 方式 | 位置 | 权限 | 说明 |
| --- | --- | --- | --- |
| `systemd-user` | `~/.config/systemd/user/ssh-tunnel.service` | 普通用户 | 需配合 `loginctl enable-linger <用户>` |
| `systemd-system` | `/etc/systemd/system/ssh-tunnel.service` | 管理员 | 系统级服务，带 `User=` |
| `cron` | 用户 crontab 的 `@reboot` | 普通用户 | 零依赖 |

省略方式时按环境自动选择。自启动拉起的是 `ssh-tunnel daemon`，只启动标记了自动启动的隧道，
状态变化写入日志。

## 用户数据目录

所有用户数据位于 `~/.config/ssh-tunnel/`：

| 文件 | 说明 |
| --- | --- |
| `config.json` | 配置（不含密码与私钥） |
| `backups/` | 配置备份（按下方保留策略自动清理） |
| `update-state.json` | 每日更新检查日期与发现的新版本信息 |
| `ssh-tunnel-restart.log` | 升级重启助手与新进程启动阶段的输出（便于排查重启失败） |
| `restart-helper-<pid>.exe` | 升级重启时使用的临时助手副本（下次启动自动清理旧副本） |
| `secrets.enc` / `secrets.key` | 加密文件兜底时存放的凭据及其密钥 |
| `ssh-tunnel.log` | 运行日志 |
| `ssh-tunnel.lock` | 单实例锁（unix） |
| `daemon.pid` | 后台实例的进程号 |
| `runtime.json` | 运行实例信息（界面地址、PID） |

备份保留策略：最近 7 个自然日（含今天）的备份全部保留；更早的备份按自然日分组、每天最多保留最新 1 个，并只保留其中最新的 N 个，其中 `N = max(0, 7 - 最近 7 天有备份的自然日数)`。最近 7 天内同一天的多个备份不会因此删除，所以备份文件总数可能超过 7 个。

Windows 对应 `C:\Users\<用户名>\.config\ssh-tunnel\`。

## 失败原因与重连策略

出错时，界面按原因显示固定的一句话，原始错误信息留在日志里：

| 原因 | 界面显示 | 处理建议 |
| --- | --- | --- |
| `auth` | 认证失败 | 检查用户名、密码或私钥 |
| `host_key` | 主机密钥与记录的不一致 | 确认服务器是否换了密钥，必要时删除 known_hosts 里的旧记录 |
| `key_file` | 私钥不可用 | 私钥文件读不出来或无法解析 |
| `config` | 本地设置有误，重试不会成功 | 检查主机的认证信息与 known_hosts 文件 |
| `protocol` | 协议不兼容 | 客户端与服务端没有共同算法 |
| `unreachable` / `refused` / `dns` | 主机不可达 / 连接被拒绝 / 域名解析失败 | 检查地址、端口与网络 |
| `timeout` | 连接超时 | 握手没有在规定时间内完成 |
| `port_in_use` | 本地端口被占用 | 换一个监听端口 |
| `remote_bind` | 远端端口绑定失败 | 端口可能被占用，或服务端的 `GatewayPorts` 不允许绑定该地址 |
| `target` | 目标不可达 | 隧道已建立，但目标地址连不上 |
| `permission` / `network` / `closed` | 权限不足 / 网络中断 / 连接已关闭 | — |

重连按阶梯退避，间隔依次是「重连间隔」乘以 1、2、5、10、30，最后停在「最大重连间隔」；
默认配置下就是 3s → 6s → 15s → 30s → 60s。连接稳定保持 60 秒以上后重新计数，
下次断开只等最短的间隔：短暂的网络抖动不会把等待时间推到上限。

## 安全说明

- 密码、私钥内容与私钥口令存在系统密钥环里（Windows 凭据管理器 / macOS 钥匙串 /
  Linux Secret Service），不在配置文件中；系统没有可用密钥环时，存到配置目录下的
  AES-GCM 加密文件 `secrets.enc`（密钥在 `secrets.key`，权限 0600）。
  设置环境变量 `SSH_TUNNEL_KEYRING=0` 可以完全不用密钥环。
  升级时旧配置文件里的明文凭据会自动搬进密钥环，并从配置文件里删除；
- 图形界面的本地接口需要会话令牌（打开页面的地址里带的是一张 5 分钟有效的短时票据，
  换来的会话令牌存在浏览器的 Cookie 里），并校验请求来源，凭据本身不会发给浏览器；
- 命令行里可以用 `--password -`（从标准输入读）或 `--password-env <变量名>`
  （从环境变量读），避免密码出现在进程列表中；
- 配置文件权限 0600，里面只有地址、用户名与私钥路径；建议优先使用私钥或 ssh-agent；
- 首次连接未知主机时写入 `~/.ssh/known_hosts`（TOFU），之后密钥变化会被拒绝；
- `insecureHostKey: true` 会跳过校验，仅建议临时测试使用；
- 远程端口映射默认只监听 `127.0.0.1`，监听 `0.0.0.0` 前请确认远端防火墙。

## License

本项目采用 [GNU General Public License v3.0](https://www.gnu.org/licenses/gpl-3.0.html) 授权。
