# M5：命令验证

下位机通过 `-command-file` 显式批准本次可运行的命令清单。JSON 字典把命令名映射到绝对可执行文件路径和固定参数，例如 `{"architecture":["/usr/bin/uname","-m"]}`。远端仅传命令名、超时秒数和输出上限，不传 Shell 片段或额外参数。命令在当前普通用户身份下运行；未指定清单或尚未确认 SSH 会话时不允许执行。

2026-12-14 CST。树莓派从 VFAT 的 `SSH-Any-M5-Command` 启动。WSL2 驱动 Windows 原生工具，手动配对并使用热点接口 14。`run_remote_command` 在确认前被拒绝；确认后仍拒绝未列入清单的命令。

| 用例 | 实机响应或独立核验 |
| --- | --- |
| 双流和非零退出 | `stdout=out`、`stderr=err`、`exit_code=7` |
| 输出限制 | 128 字节输出限制为 19 字节，`truncated=true`、`exit_code=0` |
| 超时和进程清理 | `timeout_sec=1` 返回 `timed_out=true`、`exit_code=-1`；等待超过子进程原定写入时刻，标记文件不存在 |
| 会话复用 | 超时后在原连接上运行另一条授权命令，输出 `aarch64`、`exit_code=0` |

Linux 和 Windows 原生 `TestApprovedCommandResultsAndProcessCleanup` 均通过，覆盖两路输出、截断、超时和子进程终止。Linux 使用进程组；Windows 为暂停启动的进程分配 Job 后恢复执行。本轮未验证 Windows 下位机 LAN 命令会话。

测试 Host 正常关闭，测试密钥和配置清理。树莓派默认路由仍经 `wlan0`，系统 SSH 持续为 `active`（主进程 `1027`）。本次手动接入不计为无线自动发现闭环。
