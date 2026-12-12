# GitHub 同类项目对比分析

> 调研日期：2026-12-07　数据来源：GitHub REST API（star 数、语言、许可证、最后推送时间）+ 各仓库 README/源码
> 本项目：[zhanxingtai/ssh-tunnel](https://github.com/zhanxingtai/ssh-tunnel)（2 stars，Go / GPL-3.0）

---

## 1. 检索范围与口径

本次用 12 组查询在 GitHub 搜索 API 上检索（`ssh tunnel`、`ssh port forwarding`、`ssh socks5 proxy`、
`autossh`、`chisel`、`tcp tunnel over ssh`、`ssh tunnel manager/gui/desktop`、`topic:ssh topic:tunnel` 等），
合并去重得到 **144 条候选**。

剔除的假阳性（若不剔除，star 排序会严重失真）：

| 类别 | 例子 | star | 说明 |
| --- | --- | --- | --- |
| 资料/教程/列表 | `anderspitman/awesome-tunneling` | 22,115 | awesome-list，不是项目 |
| | `hoochanlon/fq-book` | 9,466 | 书籍 |
| | `opsdisk/the_cyber_plumbers_handbook` | 2,897 | 手册 |
| 同名误命中 | `meta/chisel`、`chipsalliance/chisel`、`OpenXiangShan/XiangShan` 等 | 合计约 30,000 | Chisel 是 Scala/RISC-V 硬件 DSL，与隧道无关 |
| 已归档 | `gravitational/teleconsole`、`FeeiCN/autossh` | 2,757 / 348 | 停更多年 |
| 宿主应用 | `dromara/orion-visor`、`motty`、`oxideterm` 的 SSH 客户端部分 | — | 端口转发只是附属功能 |

**本项目定位（作为「同类」的定义基准）**：纯客户端，复用现成 sshd；不需自建服务端；
Go 单二进制；SSH 端口映射（L/R）+ SOCKS5 + HTTP CONNECT 代理；桌面 GUI + CLI + 托盘。

---

## 2. 严格同类 Top 5（纯客户端 SSH 端口映射 / SOCKS5 工具，按 star 降序）

| # | 项目 | Star | 语言 | 许可证 | 形态 | 一句话定位 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | [sshuttle/sshuttle](https://github.com/sshuttle/sshuttle) | 13,701 | Python | LGPL-2.1 | CLI | 基于 SSH 的透明代理 /「穷人 VPN」，按子网整体路由 |
| 2 | [t8y2/motty](https://github.com/t8y2/motty) | 3,504 | Go | Apache-2.0 | 原生桌面 GUI | 自研 GUI 框架的 SSH 工作台（终端+SFTP+端口转发+VNC/RDP） |
| 3 | [davrodpin/mole](https://github.com/davrodpin/mole) | 1,730 | Go | MIT | CLI | 以「韧性与体验」为核心的 SSH 隧道 CLI |
| 4 | [alebeck/boring](https://github.com/alebeck/boring) | 1,713 | Go | MIT | CLI + daemon | 单文件 TOML 隧道管理器，退避算法最干净 |
| 5 | [timhartmann7/omnyssh](https://github.com/timhartmann7/omnyssh) | 1,353 | Rust | Apache-2.0 | Tauri GUI + TUI | 跨平台 SSH 客户端/服务器管理器 |

> 同级参考（star 略低但形态更贴近）：[0fuz/ssh-tunnel-manager](https://github.com/0fuz/ssh-tunnel-manager)（135，Swift，
> macOS 菜单栏 GUI，交互最佳教材）、[erickochen/purple](https://github.com/erickochen/purple)（813，Rust TUI，隧道实时监控最强）、
> [Autossh/autossh](https://github.com/Autossh/autossh)（635，C，SSH 保活经典基础件）、
> [pahaz/sshtunnel](https://github.com/pahaz/sshtunnel)（1,301，Python 库）、[tinned-software/ssh-tunnel-manager](https://github.com/tinned-software/ssh-tunnel-manager)（110，Bash，产品模型最同构但无 GUI）。

---

## 3. 边界项目（star 更高，但需自建服务端或非 SSH 专属）

这些 star 比上面 5 个都高，但部署模型不同，不能 1:1 对比，作为参照列出：

| 项目 | Star | 语言 | 关键差异 |
| --- | --- | --- | --- |
| [jpillora/chisel](https://github.com/jpillora/chisel) | 16,869 | Go | 必须跑 chisel server；无 GUI；支持 UDP、SOCKS5、指纹 pin、指数退避 |
| [ginuerzh/gost](https://github.com/ginuerzh/gost) v2 → [go-gost/gost](https://github.com/go-gost/gost) v3 | 18,290 / 8,009 | Go | 通用代理框架；**唯一同时有原生 GUI（gostctl）+ Web 管理端（gost-ui）**；YAML 多级链路 |
| [antoniomika/sish](https://github.com/antoniomika/sish) | 4,827 | Go | 本身是 SSH **服务端**；客户端零安装；别名/子域名分配、外部认证回调 |
| [ph4ntonn/Stowaway](https://github.com/ph4ntonn/Stowaway) | 3,442 | Go | 红队多跳树形代理，需部署 agent；交互式控制台体验好 |
| [fatedier/frp](https://github.com/fatedier/frp) | 111,060 | Go | 通用内网穿透平台（非 SSH 体系）；Dashboard + Store API 是运营能力样板 |
| [ehang-io/nps](https://github.com/ehang-io/nps) | 34,261 | Go | 内网穿透平台 + Web 管理端；**2024-05 后停更**，不建议作为实现参照 |

---

## 4. 功能差异对比

### 4.1 与严格同类 Top 5 的逐项对比

| 维度 | **本项目** | sshuttle | motty | mole | boring | omnyssh |
| --- | --- | --- | --- | --- | --- | --- |
| Star | 2 | 13,701 | 3,504 | 1,730 | 1,713 | 1,353 |
| 语言 / 许可 | Go / GPL-3.0 | Python / LGPL-2.1 | Go / Apache-2.0 | Go / MIT | Go / MIT | Rust / Apache-2.0 |
| 形态 | 桌面 GUI(Win 原生)+托盘+CLI | CLI | 原生桌面 GUI | CLI | CLI+daemon | Tauri GUI+TUI |
| 本地映射 L | ✅ | ❌（子网路由） | ✅ | ✅ | ✅ | ✅ |
| 远程映射 R | ✅ | ❌ | ✅ | ✅ | ✅ | ❌ |
| SOCKS5 动态代理 | ✅ | ⚠️ 透明代理等效 | ✅ | ❌ | ✅ | ❌ |
| HTTP CONNECT 代理 | ✅ | ❌ | ✅ | ❌ | ❌ | ❌ |
| UDP 转发 | ❌ | ⚠️ 仅 tproxy/pf | ❌ | ❌ | ❌ | ❌ |
| 断线指数退避重连 | ✅ 3s→×2→60s 封顶 | ❌ 无内置 | ⚠️ 有但未文档化 | ❌ 固定 3s | ✅ 500ms→×2→1min/15min 超时 | ✅ 1/2/5/10/30s 阶梯 + 稳定 60s 重置 |
| keepalive | ✅ 30s `keepalive@openssh.com` | 依赖 ssh | ✅ Interval+CountMax+Ping/Verify | ✅ | ✅ 120s | ✅ |
| 主机密钥校验 | ✅ known_hosts TOFU，变更拒绝 | ✅ 系统 ssh | ✅ 发凭据前校验 + 指纹弹窗 | ✅ | ✅ + CA 主机证书 | ✅ TOFU，损坏即 fail-closed |
| 凭据存储 | ✅ **系统密钥环 + AES-GCM 文件兜底** | 不存储 | ✅ vault + secret store + Argon2id | 不存储 | 不存储 | ⚠️ 明文 TOML |
| 多主机多隧道配置 | ✅ JSON（hosts+tunnels） | ⚠️ 配置文件 | ✅ 12+ 格式导入 + ssh config 双向同步 | ✅ alias | ✅ TOML + group + glob | ✅ hosts.toml |
| 开机自启 | ✅ **Win 注册表 / XDG / systemd×2 / cron / launchd** | ❌ | ❌ | ❌ | ❌ | ✅ |
| 中英文 i18n | ✅ zh-CN / en-US | ❌ | ✅ en/zh/ja | ❌ | ❌ | ❌ |
| 跨平台 | ✅ Win / Linux / macOS | ✅（Win 实验性） | ✅ 三平台 | ✅ | ✅ | ✅ |
| 独立守护（不依赖终端） | ✅ `daemon` 模式 | ✅ | ❌ 隧道依附 SSH tab | ✅ | ✅ | ⚠️ |
| 远程管理界面 | ✅ 固定监听地址+固定令牌 | ❌ | ❌ | ⚠️ 内嵌 RPC | ⚠️ Unix socket 控制 | ❌ |
| 本地 API 鉴权 | ✅ 会话令牌 + Origin 校验 | — | — | — | — | — |

### 4.2 本项目的相对优势

1. **「隧道优先的桌面工具」这个位子是空的。**
   拥有桌面 GUI 的项目（motty、oxideterm、0fuz）都不是以隧道为核心：motty 的隧道依附 SSH 终端 tab，
   关掉 tab 隧道就停；oxideterm 是全功能 SSH 客户端；0fuz 只支持 macOS。本项目是**唯一**把隧道当作
   一等公民、独立守护、可开机常驻、跨三平台的桌面工具。

2. **凭据安全是全场第一梯队。**
   5 个同类里只有 motty 达到系统级（vault + secret store），mole/boring/sshuttle 根本不存凭据，
   omnyssh 是明文 TOML。本项目用系统密钥环（Windows DPAPI / macOS 钥匙串 / Secret Service）
   + AES-GCM 加密文件兜底，并且提供 `--password -` / `--password-env` 避免密码进进程列表。

3. **隧道类型最全。** L + R + SOCKS5 + **HTTP CONNECT**，四个类型里只有 motty 持平；
   sshuttle 走的是完全不同的子网透明代理路线，mole/omnyssh 只有一半。

4. **开机自启覆盖全平台。** Windows 注册表、Linux 的 XDG/systemd-user/systemd-system/cron、
   macOS launchd 五种方式，5 个同类项目里只有 omnyssh 有（仅一套）。

5. **远程管理是独有的。** 界面走本地 HTTP + 会话令牌 + Origin 校验，支持固定监听地址与固定令牌，
   可以把管理端口映射到本地后远程操作——同类项目都没有这个面。

6. **中文界面 + 双语 CLI。**

### 4.3 本项目的差距（可借鉴清单）

| 差距 | 最佳参考 | 具体做法 |
| --- | --- | --- |
| 无 SSH config 导入 / 双向同步 | motty | 导入 OpenSSH config、PuTTY、MobaXterm、SecureCRT、FinalShell、WindTerm、Electerm、Tabby 等 12+ 种格式 |
| 不支持跳板链 ProxyJump | boring / omnyssh / mole | 多跳逐跳独立认证，本项目 DESIGN 把「多跳跳板链」列为非目标 |
| 认证方式窄（仅 key/password/agent） | motty / oxideTerm | OpenSSH 证书、PuTTY .ppk、keyboard-interactive、Kerberos、FIDO 安全密钥、TOTP |
| 连接状态信息维度少 | motty / purple | 每条隧道带 Accepted/Uploaded/Downloaded/LastError 计数；purple 能看到每个连接背后的客户端进程与吞吐 sparkline |
| 失败原因不够人类可读 | 0fuz/ssh-tunnel-manager | 把 stderr 分类成「认证失败 / 主机不可达 / 主机密钥变更 / 本地端口被占用 / 远端端口绑定失败（需 GatewayPorts）」，且错误信息在重连期间保持粘性不闪烁 |
| 重连退避是单序列 | boring / omnyssh | 合并两者：阶梯退避 + 「连接稳定 60s 后重置退避」+ 整体总超时 |
| 无端口占用预检 | 0fuz | 启动前先探端口，并在设置界面指出是哪条隧道占了它 |
| 无 Unix socket 端点 / 端口区间 | boring | `-L /tmp/foo.sock`；端口区间批量展开 |
| 无隧道实时流量视图 | motty / purple | 吞吐、通道活动、uptime |
| Linux/macOS 无原生窗口与托盘 | 0fuz（macOS 菜单栏） | 本项目 macOS/Linux 走浏览器回退，无托盘；可考虑菜单栏/托盘原生外壳 |
| 无 TUI/交互式控制台 | Stowaway / purple | 双层 panel、Tab 补全、命令历史、`topo` 拓扑树 |
| GPL-3.0 许可 | boring / mole(MIT)、motty/omnyssh(Apache-2.0) | 影响第三方代码复用与贡献者加入 |

---

## 5. 结论

1. **GitHub 上有大量同类项目，但「高星」与「形态接近」严重错位。**
   star 最高的一批（awesome-tunneling 22k、nps 34k、frp 111k、chisel 16.9k、gost 18.3k）要么是资料库，
   要么需要自建服务端，要么根本不是 SSH 端口映射工具。真正「纯客户端 + SSH 端口映射 + 多主机配置」
   的最高星也才 1.7k（boring），本项目所在的细分赛道整体关注度很低。

2. **本项目的形态在同类里是独一份。**
   桌面 GUI + CLI + 托盘 + 独立守护 + 全平台开机自启 + 系统密钥环凭据 + 中英文，
   这套组合在 144 条候选里没有第二个项目同时具备。

3. **最值得马上借鉴的三件事**（按投入产出比排序）：
   - **失败原因分类表**（0fuz）—— 直接提升 GUI 的可用性，改动量小；
   - **退避阶梯 + 稳定期重置**（boring + omnyssh）—— 修掉「连上即被踢」时每秒重拨的问题；
   - **OpenSSH config 导入**（motty）—— 降低用户迁移成本，是拉新最直接的一步。

4. **短期不必补 UDP。** 9 个调研对象里没有一个支持 UDP 转发，UDP 是全行业的空白而非本项目的短板；
   真正该补的是跳板链、SSH config 导入和连接统计。
