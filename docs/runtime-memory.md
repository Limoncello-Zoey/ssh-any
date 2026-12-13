# SSH-Any 运行记忆

2026-12-14 完成实验网络基线。下一步为三平台便携入口和两只实体 U 盘验收，再验证独立 SSH 会话与 Skill。

- Windows 11 是上位机，WSL2 Ubuntu 用于开发，ARM64 树莓派通过 `ssh pi` 管理。管理前确认走无线，实验数据走各自的本地接口。
- 树莓派的 `wifi-link-watchdog.service` 已屏蔽且未运行。`sshany-hotspot` 优先自动连接，原无线配置可回退。
- 有线仅模拟刚插线，保留两端原生配置。从链路建立就开始观察，允许无地址、无法互通。禁止测试前补地址或预配互通。
- 本机 `/mnt/e` 为 exFAT。树莓派 `/media/zoey/5CB2-F83E` 为 VFAT，已实测普通用户执行脚本和 ARM64 程序。
- 无线收到 UDP 测试广播及系统 SSH 服务标识。裸线场景与完整产品交接待验收。
- 采用每次手动启动的便携模式，连接确认后停止广播，结束交接时清理。六个接口名称依开发文档。

索引：[工作约定](../AGENTS.md) · [网络矩阵](network-tests.md) · [历史](history.md) · [原设计](../design-doc.md) · [开发接口](../develop-doc.md)
