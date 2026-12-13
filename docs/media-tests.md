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

## M7a：双实体介质候选包与默认入口

2026-12-14 CST。用 Go 1.26.8 和 `GOPROXY=off` 从本机缓存构建两次，`SHA256SUMS` 逐字节一致，清单 SHA-256 为 `51b1dc276238b63a18b8c3d572e16a7dcfd6e31dcb3835412001b4eda464677f`。在 Windows `E:\SSH-Any-RC1`（exFAT）和树莓派 `/media/zoey/5CB2-F83E/SSH-Any-RC1`（VFAT）各独立验证 20 个发行文件。候选包包含三平台预编译入口、Skill、中文使用说明和兼容性清单。

实际调用三平台无参数入口，以标准输入复现同一套交互：选择接口、留空可选的接收目录与命令清单、批准公钥指纹、等待监听、按 Enter 退出。Windows 选择热点接口，WSL2 选择当时可用的有线镜像接口，仅用于本机启动验证，树莓派选择 `wlan0`。三平台均以普通用户完成，并再次查验端口已关闭。测试公钥不留在介质，原有 SSH 和 Windows 上网保持正常。

个别 Windows 控制台启动方式以及反向 LAN 流程未计入本节点；`SSH-Any-RC1` 不代表正式矩阵验收完成。
