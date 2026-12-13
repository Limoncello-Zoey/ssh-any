# RC3 双介质验证记录

2026-12-14 CST。RC3 包含 `e81c762` 时的程序和验收记录，以及本次更新的发行兼容性说明。相同源码以 Go 1.26.8 和 `GOPROXY=off` 分别构建到两个新目录；构建内校验均通过，`SHA256SUMS` 逐字节一致。清单 SHA-256：`7a0a447482f1983b994239459f3acd399a44d81e88c1ac283afce7a08f43e921`。

| 介质 | 独立校验 | 从介质启动 |
| --- | --- | --- |
| Windows `E:\SSH-Any-RC3`（exFAT，WSL `/mnt/e/SSH-Any-RC3`） | `sha256sum --strict -c --quiet SHA256SUMS` 返回 0；清单覆盖 30 个文件，除清单外无额外文件；`resources/keys` 为空 | Windows x64 和 WSL2 Linux x64 的 `-status` 分别确认平台、介质路径、非提升权限和非空接口列表。 |
| 树莓派 `/media/zoey/5CB2-F83E/SSH-Any-RC3`（VFAT） | 同一命令从 VFAT 目录返回 0；30 个文件、无额外文件、密钥目录为空；盘上清单摘要与 Windows 一致 | Linux ARM64 的 `-status` 确认平台、介质路径、非提升权限和非空接口列表。 |

构建前 Go 测试、Linux 与 Windows x64 `go vet`、Skill 报告脚本测试通过。保留两盘的 RC2，不覆盖旧目录。与 RC2 相比，RC3 收录发现路径首末包时间、显式系统 SSH 兼容入口和真实物理插线记录；本轮没有运行新的完整交接。剩余正式验收项见[分项进度](release-audit.md)。
