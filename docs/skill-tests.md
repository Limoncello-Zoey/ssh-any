# M5：Skill 与完整热点交接

2026-12-14 CST，Windows 11 x64（26200）、树莓派 Linux ARM64（6.18.50+rpt-rpi-2712）。树莓派从 VFAT 的 `SSH-Any-M5-Skill` 预览启动；WSL2 通过发行包内 `resources/skill/ssh-any/scripts/handover.mjs` 驱动 Windows 原生控制器。测试时树莓派 `wlan0` 为 `192.168.137.29/24`，Windows 热点接口 14 为 `192.168.137.1/24`；没有配置实验网段，也没有经过 Tailscale 传输工件。

| 验收 | 实测结果 |
| --- | --- |
| W01 发现与配对 | 清空候选后重新从 Windows UDP 套接字发现树莓派。记录到的最后一次候选报文为 03:20:52 CST；未记录第一包精确时刻。实测按接口 14 配对，逐轮核对本机显示的主机指纹与 nonce。 |
| SSH 与确认 | 实际 TCP 路径为 `192.168.137.1` → `192.168.137.29:33119`。探针返回 Linux/arm64、普通用户。`send_connection_ack` 返回成功。 |
| 命令与传输 | 同一会话运行本地批准的 `architecture`，输出 `aarch64`、退出码 0；10 字节二进制文件上传到带中文和空格的相对路径，回执的两端 SHA-256 一致，`handover_complete=true`。 |
| 手动接入对照 | 同一轮服务关闭前另开工作进程，用独立选定地址执行手动流程，报告标明 `source=manual`。两端另用 `sha256sum` 重读手动模式文件确认一致。 |
| 停播实机复测 | 新服务轮次先收到本轮候选，进行配对与确认；等 400 ms 后以同一 Windows 工作进程观察 3 秒，无该轮候选。同一 SSH 会话执行 `architecture` 成功。关闭会话后另起发现窗口收到相同 nonce；树莓派日志对应 `paused: true` 与 `paused: false`。 |
| 退出清理 | 测试 Host 退出，无暂存文件，测试密钥和文件清理。树莓派系统 SSH 一直 `active`，PID `1027` 未变，默认路由仍走 `wlan0`。 |

测前已处于 Windows 热点连接状态，本轮未实施无线切换，不覆盖 W02、W03 或手机热点。M4b 的间歇性广播丢失有记录，这轮成功不证明所有广播环境可靠。有线物理插拔、Windows 下位机反向与故障恢复仍需单独验收。

Skill 在 `host_skill/ssh-any`；构建包含 Skill、工具参考和可运行脚本。验证包括 `quick_validate.py`、`node --test host_skill/ssh-any/scripts/handover.test.mjs`、运行发行包实测。编排单元测试覆盖不跨接口或改走手动、一个已确认会话串接命令与上传、命令验收失败时保留部分证据并停止上传。

## M7o：在同一交接中校验命令边界与三类工件

2026-12-14 CST，运行号 `sshany-acceptance.iUoM21B4`。使用两只实体 U 盘的 RC3 程序及更新后的仓库报告助手，在既有 Windows 热点上从新发现开始。Windows 11 26200、树莓派 Linux 6.18.50 ARM64；绑定 Windows 原生接口 14，`192.168.137.1` → `192.168.137.29:36831`，首包 `04:54:09.525`、末包 `04:54:15.510`。独立核对 Host 身份，成功确认并记录停播事件。

同一会话逐项断言：`stdout=out`、`stderr=err`、退出码 7；预期 3 秒超时且退出码 -1；长输出精确截断为 `abcdefghi`；再执行 `uname -m` 得到 `aarch64`。接着上传空文件、包含 5 字节二进制且目标路径含中文和空格的文件，以及 32 MiB 工件。三项的源端与落盘 SHA-256 独立计算一致，报告 `handover_complete=true`。监听关闭、工件与测试密钥清理，树莓派无线默认出口与系统 SSH 状态不变，Windows 仍经 `WLAN` 并返回 HTTPS 200。本轮未切换热点或额外注入中断；停播的独立收包与故障恢复见前期试验。

## M7p：一期反向热点回归

2026-12-14 CST，运行号 `sshany-phase1-reverse.3tsQpbf8`。保留既有网络，从实体 RC3 启动 Windows 热点接口 14 上的普通用户 Host；树莓派从 VFAT 运行控制器，仅选 `wlan0`。首包 `04:58:38.430`、末包 `04:58:45.618`，实际从 `192.168.137.29` 连接至 `192.168.137.1:55987`。核对身份、环境探针和确认均成功；Windows Host 记录停播。

同一会话中 Windows 命令的 stdout、stderr 和退出码 7 与预期一致，超时返回 -1，长输出截断为 9 字节；超时后 `whoami` 仍成功。空文件、含中文与空格路径的二进制文件、32 MiB 文件写入 Windows NTFS，三项源端与落盘 SHA-256 均独立核对。Windows 临时 Host 退出，测试密钥和文件清理；Windows 外网经 `WLAN`、HTTPS 200，树莓派默认出口经 `wlan0`、系统 SSH `active` 且 PID `1027` 不变。

同轮源码 Go 测试（非缓存）、两平台 `go vet`、7 项报告助手用例、双端有线观察脚本模拟通过。树莓派隔离回归 `sshany-paths-5azK0eNE` 通过旧地址过期、双路径、广播与 TCP 受限、断链接回、不兼容 IPv4 和双端 IPv6-only；未改实际网卡或路由。
