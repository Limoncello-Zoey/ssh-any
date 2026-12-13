# M1：三平台启动与双介质验收

2026-12-14 CST，以 Go 1.26.8 构建。下列测试只读取状态，不启动 SSH、不安装服务、不调整防火墙或网卡。

```sh
go test ./...
go vet ./...
GOOS=windows GOARCH=amd64 go vet ./...
sh scripts/build-release.sh dist/build-a/SSH-Any
sh scripts/build-release.sh dist/build-b/SSH-Any
cmp dist/build-a/SSH-Any/SHA256SUMS dist/build-b/SSH-Any/SHA256SUMS
```

构建只接受新输出目录。使用相同 Go 工具链构建两次，校验清单逐字节一致；将完整目录复制到两只 U 盘后，分别从介质根目录执行 `sha256sum -c SHA256SUMS`，两侧均为 10 文件通过。本轮校验清单 SHA-256 为 `c214955bd408ffe2dffa7a9764a9c42a983db5133188335ce4720aeb5c33abec`。

| 系统 | 运行位置 | 结果 |
| --- | --- | --- |
| Windows 11 x64（26200） | `E:\SSH-Any-M1\启动-Windows-x64.exe -status`，exFAT | 通过。JSON 确认 Windows/amd64、非提升令牌、可执行文件在 `E:`，接口非空。首次检测使用字节数组，Windows 返回无效内存访问；改用对齐的 `DWORD` 输出后在同一介质复测通过。 |
| WSL2 Linux x64（6.18.58.1） | `/mnt/e/SSH-Any-M1/启动-Linux-x64.sh -status`，同一 exFAT | 通过。JSON 确认 Linux/amd64、普通用户、可执行文件在 `/mnt/e`，接口非空。在该系统上误用 ARM64 脚本时明确拒绝。 |
| 树莓派 Linux ARM64（6.18.50+rpt-rpi-2712） | `/media/zoey/5CB2-F83E/SSH-Any-M1/启动-Linux-ARM64.sh -status`，VFAT | 通过。JSON 确认 Linux/arm64、普通用户、可执行文件在 VFAT，接口非空。通过无线 Tailscale 下发启动指令，产品进程未借管理通道进行交接。 |

两份 `SSH-Any-M1` 都是诊断预览。M7 的正式发行目录和完整交接不计入本轮；Windows 双击交互和独立非虚拟 Linux x64 未验收。
