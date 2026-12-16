# SSH-Any · 用 U 盘临时接入另一台电脑

在目标设备上启动便携程序、确认授权，就能从同一局域网里的另一台电脑打开 SSH 终端，或让 Agent 在同一个会话里继续工作。关闭目标设备上的程序即可撤销访问。被控端无需安装常驻 SSH 服务。

**已经拿到 U 盘？** 打开 `SSH-Any-Phase2`，从[中文安装与使用指南](docs/quickstart.md)开始。首次使用要在主控电脑上初始化密钥，再把带有公钥的 `usb` 目录交给被控端。两只交付盘的二期目录内容相同，彼此没有预先配对。

适合在可信网络中临时维护设备。Windows 11 x64 与树莓派 Linux ARM64 已实测双向连接，包括 Windows 热点、手机热点和直连网线。Linux x64 的验证环境是 WSL。首次使用推荐两台设备加入同一允许互访的热点；直连网线要等系统自行取得可用地址。

| 你想做什么 | 从这里开始 |
| --- | --- |
| 第一次连接、反向控制、排查连不上 | [用户指南](docs/quickstart.md) |
| 让 Agent 先接入，稍后再分配任务 | [Agent 操作指南](SKILL.md) |
| 查平台限制、网络实测、一期回退 | [兼容性](docs/phase2-compatibility.md) · [验收矩阵](docs/portable-tests.md) |
| 查已交付版本、介质和清单摘要 | [二期发行记录](docs/phase2-release.md) |

## 从源码构建

使用已编译的发行包可跳过本节。在 Linux 或 WSL 中准备 Go 1.26 工具链、Bash、GNU coreutils 和 `go.mod` 所需模块。在仓库根目录执行：

```bash
bash scripts/build-portable.sh --release
```

输出为 `dist/SSH-Any-Phase2`，包含三平台程序、使用说明、Skill 和校验清单。已有同名目录时，脚本拒绝覆盖。可改用 `bash scripts/build-portable.sh --release dist/phase2-new` 指定新目录。源码目录本身不含编译好的主控和 Host。
