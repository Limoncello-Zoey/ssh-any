# SSH-Any 一期双介质交付

2026-12-14 CST。构建输入为 `4c5ed92`，使用 Go 1.26.8 和本地模块缓存执行 `GOPROXY=off sh scripts/build-release.sh`，分别输出到两个新目录。两次构建均通过包内校验，`SHA256SUMS` 逐字节一致，其 SHA-256 为 `21b21797f41360ce56e650f7f59b8d472cd4085449242a81b4d5d49d6d063153`。预编译程序与已实测的 RC3 程序逐个比较一致；一期包加入更新后的报告助手、兼容性说明和验收记录。

| 介质 | 从盘独立校验 | 普通用户启动诊断 |
| --- | --- | --- |
| Windows `E:\SSH-Any-Phase1`（exFAT；WSL `/mnt/e/SSH-Any-Phase1`） | `sha256sum --strict -c --quiet SHA256SUMS` 返回 0；30 个文件全部覆盖，无额外文件，`resources/keys` 为空 | Windows x64、WSL2 Linux x64 |
| 树莓派 `/media/zoey/5CB2-F83E/SSH-Any-Phase1`（VFAT） | 同一命令返回 0；30 个文件全部覆盖，无额外文件，`resources/keys` 为空；清单与 Windows 盘一致 | Linux ARM64 |

三平台均以 `-status` 核对了系统、架构、盘上可执行路径、未提升权限和非空接口列表。保留两盘原有 RC3。Windows 公网仍经 `WLAN` 并返回 HTTPS 200；树莓派仍通过 `wlan0` 管理，系统 SSH 为 `active`、PID `1027`。未切换网络。

一期验收依据：[逐项网络矩阵](release-audit.md)、[双向热点与功能回归](skill-tests.md)、[原生有线和虚拟兼容](network-tests.md)、[实际拔插和故障恢复](recovery-tests.md)以及[既有系统 SSH 兼容](system-ssh-tests.md)。手机热点 W05 按用户确认顺延至下一期；未自然出现的物理条件与隔离验证分别记载。不将任何隔离结果宣称为物理网络通过。
