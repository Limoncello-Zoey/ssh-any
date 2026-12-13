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
