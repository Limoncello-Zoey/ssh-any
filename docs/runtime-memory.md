# SSH-Any 运行记忆

2026-12-14 已验证 M1、M2、M3 和 M4a 发现传输。下一步 M4b：接入动态 SSH 监听、主机指纹配对和认证后确认停播。

- Windows 11 是上位机，WSL2 Ubuntu 用于开发，ARM64 树莓派通过 `ssh pi` 管理。管理前确认走无线，实验数据走各自的本地接口。
- 树莓派的 `wifi-link-watchdog.service` 已屏蔽且未运行。`sshany-hotspot` 优先自动连接，原无线配置可回退。
- 有线仅模拟刚插线，保留两端原生配置。从链路建立就开始观察，允许无地址、无法互通。禁止测试前补地址或预配互通。
- 本机 `/mnt/e` 为 exFAT。树莓派 `/media/zoey/5CB2-F83E` 为 VFAT，已实测普通用户执行脚本和 ARM64 程序。
- 无线收到 UDP 测试广播及系统 SSH 服务标识。裸线场景与完整产品交接待验收。
- `cmd/sshany-net` 已在 Windows x64、WSL2 Linux x64 和树莓派 Linux ARM64 运行。裸线重建通过树莓派有线管理状态模拟，两端观察到断开与恢复；无配置变更，只有 Windows 有线侧有 IPv4，树莓派有线侧只有 IPv6 链路本地。真实拔插、会话重连未验收。
- Go 工具链在本机用户目录下（`~/.local/lib/sshany-toolchain/usr/lib/go-1.26/bin`），未系统安装。临时构建与本机测试日志不得提交。
- 两只 U 盘有 `SSH-Any-M1` 诊断预览和 `SSH-Any-M3` 探针预览，非正式发行。三平台均从介质以普通用户启动临时 Host，验证审批、探针和退出清理。树莓派另观察到有线 `UP` 但无地址。
- Windows 原生进程可绑定热点地址访问树莓派；WSL 路由不走该热点，不能替代 Windows 工具。系统 SSH 共存已验证，兼容接入和 Windows LAN 入站尚未验证。见 [SSH Host 验收](host-tests.md)。
- `sshany-control discover_ssh_hosts` 已验证 Windows 真实接收接口：从树莓派热点收到 IPv4 测试广播；有线限定不收录同类无线报文。当前发现层不改变地址、不提供 IPv6 广播，未接入非测试 Host。
- 采用每次手动启动的便携模式，连接确认后停止广播，结束交接时清理。六个接口名称依开发文档。

索引：[工作约定](../AGENTS.md) · [网络矩阵](network-tests.md) · [介质验收](media-tests.md) · [历史](history.md) · [原设计](../design-doc.md) · [开发接口](../develop-doc.md)
