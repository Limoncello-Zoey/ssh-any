# SSH-Any 运行记忆

2026-12-14 一期已交付双实体 U 盘；热点双向、有线 IPv6 双向及实物拔插恢复、镜像回环已验收。按批准方案实现二期。[二期验收](portable-tests.md)：M1–M4 便携授权、通用终端、主控 Skill、双栈发现已实现。M5a–c 验证隔离双栈自动重连且不重放、[候选介质](phase2-media.md)离线构建与不可写 HOME、主控崩溃后清理；M5d 修复 Windows IPv6 入组，有线及热点接口分别取得广播和组播的本机副本。树莓派管理已恢复，跨设备、原生两端网络及手机热点待验。

- 二期接入目标：明确授权后，普通 SSH 客户端能开交互终端，Agent 能按账户权限执行未预先登记的命令并复用连接。用户可单独唤起 Skill 接入，后续任务自定。一期固定命令模式不满足此标准，旧授权不可直接升级。
- Windows 11 是上位机，WSL2 Ubuntu 用于开发，ARM64 树莓派通过 `ssh pi` 管理。管理前确认走无线，实验数据走各自的本地接口。
- 树莓派的 `wifi-link-watchdog.service` 已屏蔽且未运行。`sshany-hotspot` 优先自动连接，原无线配置可回退。
- 有线保留两端原生配置。从链路建立就开始观察，允许无地址、无法互通。禁止测试前补地址或预配互通。
- 2026-12-14 07:07（北京时间）树莓派启动，07:10 确认严格校验的 `ssh pi` 管理恢复，回程走 `tailscale0`，`wlan0` 在线；故障起始时间未确认。[当前二期候选 `7873443`](phase2-media.md)已在 Windows exFAT 和树莓派 VFAT 独立校验，仍不是同一只盘跨设备验收。
- M5e：用户已授权本次及同类验收。Windows 原生→树莓派经现有热点双栈自动发现，IPv4、IPv6 分别建立主控会话；IPv6 同会话多命令和原生 OpenSSH PTY 通过。拒绝试验、临时服务和公钥清理通过；接下来反向验收。
- M5f：树莓派→Windows 初期双栈 TCP 超时，未改网络的复测两族均收到 SSH 握手；IPv4 同会话多命令和原生 OpenSSH 的 Windows 交互终端通过。拒绝、退出、公钥清理及两盘校验通过。快速输入后立即 EOF 的 PTY 探针待单独回归。M5g：有线有载波，Pi `eth0` 无原生地址，未预配地址。
- M5f 后修正主控启动诊断：多行失败原因在主控进程回传时不再只留下超时首行。Linux 和原生 Windows 跨进程回归通过；盘上 `1924181` 候选未替换。
- M5h：Windows ConPTY 立即 EOF 时丢弃已排队输入，原生测试复现并修复，三轮与既有终端测试均通过。`7873443` 反向热点复测双栈发现成功、TCP 超时，未到 EOF 探针；此前有节奏输入的实机成功仍有效。未改网络，临时服务、钥匙已清理。
- M5g 复验：Pi 有线载波有、原生地址无，`-link wired` 授权后保持等待；Windows 双种扫描未见该身份、有线限定接入超时，不回退热点。
- M5i：随后 Pi `eth0` 自然取得 IPv6 链路本地地址；`7873443` Windows→Pi 经原生有线自动发现并核验身份，同会话多命令、Windows OpenSSH PTY、断开及清理通过。物理拔插、同一盘跨设备、手机热点仍待验。
- M5j：Pi→Windows 有线复测时，Windows 本机验证原生有线 IPv6 和 IPv4 监听可达；树莓派报告等待地址并超时，复核 `eth0` 仍有载波但无地址，未进行反向终端测试。清理和清单校验通过，未改地址、路由或防火墙。下一步需用户配合，保持无线管理，协调物理拔插；同盘跨设备后再做手机热点。
- M5j 后续：Pi 有线 IPv6 链路本地地址自然恢复后，反向发现找到 Windows 有线监听，本机 SSH banner 可读，但 Pi 原生 TCP 及主控均超时，清理后 Pi 地址仍在。不归因于缺地址或防火墙。临时进程、公钥清理及两盘校验通过；实物拔插和同盘换机仍等现场配合。
- 2026-12-14 晚间：Windows `E:` 已挂载到 WSL `/mnt/e`。无载波时 Pi 候选启动并等待、Windows 原生主控报告等待网络；窗口内未观察到插线。验收脚本去掉 `jq` 依赖，短时复验超时和清理通过；两盘清单一致，尚未验收首次插线及实物拔插。
- M5k：2026-12-14 21:43（北京时间），用户现场插线后，Pi 从无载波等待进入链路本地 IPv6 就绪；Windows 原生有线接口 22 自动发现、核验身份并执行 `id -un`。首次插线通过；窗口内未观察到载波下降及 SSH 断开，拔插恢复仍待独立测试。临时服务、密钥已清理，两盘校验和 Tailscale 管理正常。
- M5k 恢复预检：21:43:41 插线后约 45 秒，Pi 有线原生配置失败并丢失地址，两端仍有载波。保持插线启动的复验未能先建 SSH；临时服务和钥匙均已清理，保留原生网络配置。
- M5l：2026-12-14 21:52（北京时间）实物拔线后确认载波消失和 SSH 断开；插回后 Windows 自动经有线 IPv6 恢复同一 RunID 和指纹，不重新授权，命令及 OpenSSH PTY 通过。IP 不变、监听端口变化；改 IP 恢复已有 M5a 隔离证据，本轮不计实机改址。进程、临时配置和钥匙已清理，两盘校验与 Tailscale 管理正常。下一步复核反向接入，再做 Agent 双向、同盘换机与手机热点。
- M5m：`7873443` Pi→Windows 原生有线 IPv6 复验通过：自动发现、核验指纹、同会话两条命令；Pi OpenSSH `-tt` 连续发命令后立即结束输入，Windows `cmd.exe` 展开 `%COMSPEC%` 并正常退出。未改网络，测试服务、密钥及临时配置已清理，两盘校验与 Tailscale 管理正常。此轮不解释先前 TCP 超时，也不替代热点复测或自然语言 Agent 验收。
- [同盘换机](phase2-media.md#same-drive-field-check-in-progress)：2026-12-14 22:15:58（北京时间）Pi 启动后管理 SSH 恢复。A 未接，22:21:54 B 单盘插入并正常枚举，UUID 与 Windows 一致，一期和 `7873443` 校验通过，从 B 直接运行 ARM64 `-h` 成功，授权后的 SSH 会话仍待实测。插入窗口未见 USB 重置、过流、欠压或 I/O 错误，`get_throttled=0x0`，SoC 57–58°C；上次启动日志未保留，黑屏根因未确认。
- 2026-12-16 04:16–04:18（北京时间）同盘验收预检：Windows 原生及 WSL 对树莓派管理 TCP/22 均超时，Tailscale ping 超时，状态仍显示中继；E: 无就绪卷，本次未能核实 B 在 Pi 上的挂载。Windows 本地 `7873443` 18 项校验与隔离主控空状态通过；[恢复后按 UUID 验收 B 盘](phase2-media.md#same-drive-field-check-in-progress)。
- Agent 流程明确区分首次接入与 `Connected:false` 但仍有 `RunID` 的掉线状态，补齐撤销后断开和重启后重新授权的指引。[双向 Agent 现场验收步骤](portable-tests.md#agent-field-procedure-run-once-in-each-physical-role) 已写明；未作为实机通过记录。
- 从 `663a92c` 干净源码离线构建 `dist/phase2-docs-663a92c`，18 项校验通过，九个程序与实测的 `7873443` 逐字节相同；新版 Agent 指南已入包，尚未写入两盘。树莓派管理 SSH 仍在握手前断开，等待本地恢复。
- 只读日志复核：`eth0` 原生配置反复开始 45 秒 DHCPv4 事务并以 `ip-config-unavailable` 失败，未改配置。[二期有线现场步骤](portable-tests.md#ethernet-field-procedure-insertion-and-same-run-recovery) 分别记录首次插线、掉线、同身份自动恢复和手动重发现。
- 本机 `/mnt/e` 为 exFAT。树莓派 `/media/zoey/5CB2-F83E` 为 VFAT，已实测普通用户执行脚本和 ARM64 程序。
- M5b ARM64 补验：树莓派从 VFAT 执行 `7873443`，普通用户以不可写 `/sys` 作 HOME 和工作目录，核验临时指纹后 SSH 回环连接、`whoami`、临时公钥及测试进程清理、盘上清单前后校验均通过。仍不是同一物理盘换机。
- M1/M5c ARM64 补验：树莓派原生回环通过拒绝、授权取消和临时身份生命周期；盘上 `7873443` 主控通过跨进程命令、同身份重新发现、拒绝新身份和崩溃后配置清理。显式回环地址，不计物理链路恢复。
- M7h/W02：树莓派先安排本地恢复，断开无线后启动 RC3，实测等待地址、重加入原热点、Windows 发现并交接；恢复同一 IPv4，不计 W03。见 [网络矩阵](network-tests.md)。
- M7i/W03、D03：树莓派网络命名空间实测改址后旧候选失效、新旧两路独立更新、两路均完成交接。`scripts/test-isolated-paths.sh` 可复跑。物理热点改址及双链路广播待实测。
- M7j/W04：同一隔离脚本验证丢广播可手动交接，同时丢 TCP 则超时且不回退；删除规则后可重发现。实际热点客户端隔离、手机热点 W05 尚未观察。
- `cmd/sshany-net` 已在 Windows x64、WSL2 Linux x64 和树莓派 Linux ARM64 运行。M7g 真实拔插：Windows 保留原生 IPv4，树莓派短暂具备 IPv6 链路本地后再次无地址。M7n 重新插回时地址自然恢复。管理与公网正常。
- Go 工具链在本机用户目录下（`~/.local/lib/sshany-toolchain/usr/lib/go-1.26/bin`），未系统安装。临时构建与本机测试日志不得提交。
- 两只 U 盘有 `SSH-Any-M1` 诊断预览和 `SSH-Any-M3` 探针预览，非正式发行。三平台均从介质以普通用户启动临时 Host，验证审批、探针和退出清理。树莓派另观察到有线 `UP` 但无地址。
- Windows 和树莓派热点双向交接已通过；WSL 路由不能替代 Windows 原生热点路径。显式系统 SSH 兼容入口经树莓派现有 OpenSSH 实测通过，临时 Host 仅绑定回环，双指纹核对，无系统服务改动。见 [系统 SSH 验收](system-ssh-tests.md)。
- `sshany-control discover_ssh_hosts` 的 Windows 原生真实收包已在 M4a 通过，M4b 重试时新旧接收器均为空。暂以独立手动接入验证确认，不计为自动发现闭环。见 [网络矩阵](network-tests.md)。
- `-serve -interface NAME` 仅在选定接口 IPv4 就绪后监听和广播。树莓派 VFAT 有 `SSH-Any-M4` 预览；Windows 绑定热点接口的 SSH 确认获响应，原连接继续可用，关闭后重置停播状态。有线只有 IPv6 链路本地或无地址时独立等待，IPv6 自动发现待评估。
- `sshany-control.exe serve` 提供持久标准输入/输出会话。WSL 驱动 Windows 原生进程→树莓派的手动配对、探针、确认已验证；拒绝错误接口、指纹和会话。Windows 原生进程不依赖 WSL 的网络路由。
- 同一已确认 SSH 会话中，`upload_file_and_verify` 已通过热点实机验证空文件、中文及空格路径、二进制及 32 MiB 文件。需下位机明确允许 `-receive-dir`（支持硬链接的本地文件系统）。见 [传输验收](transfer-tests.md)。
- `run_remote_command` 仅运行下位机本地清单中的固定命令。热点实机验证分离输出、非零退出、截断、超时和原会话复用；Linux 与 Windows 本机进程清理通过。见 [命令验收](command-tests.md)。
- 发行包包含 `host_skill/ssh-any` 的 Skill、参考和报告脚本。通过热点完整实测；M4b 的间歇广播空结果仍保留。见 [Skill 验收](skill-tests.md)。
- M7o：报告助手新增命令预期断言；实体 RC3 在 Windows 热点同一发现会话完成分离输出、非零、超时、截断、超时后复用及三类文件独立校验，见 [Skill 验收](skill-tests.md)。新助手未写入 RC3。
- M7p：反向热点同会话完成 Windows 命令边界、超时后复用与 NTFS 三类文件独立校验；Go、Skill、双端观察及 ARM64 隔离回归通过。
- 热点上传中强制结束下位机后，重启清理专用暂存区，保留原文件，并用新会话完成原目标路径的重传。Windows/Linux 本机租约互斥通过。见 [恢复验收](recovery-tests.md)。
- SSH 保活请求无响应时释放旧会话并恢复可发现状态；Linux/Windows 原生回环用真实 SSH 模拟无响应已通过。
- M7k/E07：RC3 隔离实测活动会话遇虚拟链路断开后撤监听、旧会话不可用，恢复后新发现和文件校验成功。见 [恢复验收](recovery-tests.md)；不代替物理拔插。
- M7l/E05、E06：隔离实测双端 IPv6-only 手动双向交接通过、自动发现无候选；不兼容 IPv4 报 `peer_outside_local_prefix`。仍不代表物理严格 IPv6-only、反向或不兼容前缀实测。
- `/mnt/e/SSH-Any-RC1` 和树莓派 VFAT 的 `SSH-Any-RC1` 分别校验 20 文件；默认交互启动、批准、监听、退出满足两只介质三平台验证。内含使用说明和兼容性矩阵，暂非正式发行。
- M7c 实机有线恢复模拟中，Windows 原生 IPv4 与树莓派 IPv6-only 不互通，IPv4 双向发现为空。原生 IPv6 地址可在有线接口 21 手动完成 Windows→树莓派交接；未预配网络，非物理插拔。见 [网络矩阵](network-tests.md)。
- M7e 曾在无地址时按设计等待。M7m 在原生 IPv6 链路本地地址恢复后实测树莓派→Windows 经 `eth0` 完整手动交接。M7n 同方向保持活动会话后实物拔插，旧会话失效、重新手动配对与文件校验通过。见 [恢复验收](recovery-tests.md)。
- 一期目录 `SSH-Any-Phase1` 已在两盘独立校验：各 30 文件、清单一致、密钥目录为空、三平台普通用户诊断通过，含新版助手与验收记录。详见 [交付记录](phase1-media.md) 和 [验收矩阵](release-audit.md)；[RC3](rc3-media.md)、[RC2](rc2-media.md) 保留。
- RC2 后的发现工具每路径记录首、末收包时间；原生热点接收实测和缓存过期回归通过。
- 采用每次手动启动的便携模式，连接确认后停止广播，结束交接时清理。六个接口名称依开发文档。

索引：[工作约定](../AGENTS.md) · [网络矩阵](network-tests.md) · [介质验收](media-tests.md) · [历史](history.md) · [原设计](../design-doc.md) · [开发接口](../develop-doc.md)
