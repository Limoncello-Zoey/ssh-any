# SSH-Any 二期发行记录

发行目录：`SSH-Any-Phase2`。构建输入为 `98e62e821b2296273968dd2145030f47b8894168`，Go 1.26.8（Linux x64）。从该提交分别导出两份源码，在本地模块缓存可用的环境中，用 `GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off` 执行 `bash scripts/build-portable.sh --release <新目录>`。两次清单逐字节相同。

- 发行目录：本机 `dist/SSH-Any-Phase2`。覆盖 Windows x64、Linux x64、Linux ARM64 的 Host、主控与初始化器，包含 Skill、使用说明、兼容性表和二期现场记录。
- `SHA256SUMS` 的 SHA-256：`07f95b657a86146ec2d44f3ec2ccc824b332764d5f07145e68fad032e5d546bb`。全部 19 个条目严格校验通过，无清单外文件或符号链接。包内密钥目录只有说明文件；九个程序逐字节等同于实测的 `7873443` 候选。
- 离线 `go test ./...` 通过。本机以普通用户分别运行 Windows x64 与 WSL Linux x64 的正式包 Host `-h`，均正常退出；该启动检查不替代实机 SSH 会话。
- 在 Windows x64 和 WSL Linux x64 上，用正式包的独立临时副本分别通过 `TestMediaBinaryWithUnwritableHome` 和 `TestControllerAcrossProcesses`。前者验证不可写用户目录下通过授权、核对指纹并运行 `whoami`；后者验证跨进程命令和会话恢复。Windows 主控测试从原生盘符工作目录启动，避免 `cmd.exe` 为 WSL UNC 工作目录另发诊断。测试在回环链路上进行，正式包和副本的清单复验通过，未留下临时公钥。

实机依据：[二期验收](portable-tests.md)包含同只 U 盘跨设备、真实 Agent 跨轮观察、原生有线和实物拔插、Windows 热点双向、改址同授权恢复和手机热点双向。实机 Agent 的后续只读操作由 Agent 选定；实机掉线时没有在途命令，不重放由隔离测试验证。手机热点反向仅记录经 IPv6 完成的 SSH，会话前的双栈 TCP 探测有超时。适用范围见[兼容性表](phase2-compatibility.md)。

## 实体介质

| 介质 | 二期正式包 | 一期回退 |
| --- | --- | --- |
| B（`E2C5-082C`，exFAT） | 已写入树莓派上的 B 盘，从盘复验同一清单、全部 19 项、文件集合与密钥说明；普通用户 ARM64 Host `-h` 通过。 | 原始清单和 30 项从盘复验通过。 |
| A（`5CB2-F83E`，FAT32） | 2026-12-16 在 Windows `F:` 按卷序列号确认后写入；从盘核对发行清单、全部 19 项和密钥目录，Windows x64 Host `-h` 通过。 | 写入前后均独立验证原始清单及全部 30 项，密钥目录为空。 |

交付时复验 A、B 两盘：二期 19 项清单一致，一期 30 项清单一致；原有目录保留。树莓派仍在原无线网络，Tailscale 管理可达。

写入前须按卷标识确认目标，并验证一期清单与[一期交付](phase1-media.md)一致。以同一卷上的临时目录接收二期包，严格验证清单与文件集合后再改名为 `SSH-Any-Phase2`。完成后从盘复核两期清单及密钥目录，保留独立的一期回退和已有候选目录。
