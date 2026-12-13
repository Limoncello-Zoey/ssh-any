# 历史

## 2026-12-14 实验环境

- 先前有线测试曾使用临时地址及专用 `sshany-link-local` 配置。两次成功只说明预配置后可达。临时地址已过期，专用配置已删除，恢复原有 DHCP 行为。裸线测试从插线开始记录，允许不通。
- 经 Tailscale 从原 WLAN 切至 Windows 热点，重新登录后撤销限时回退。热点优先级 110，原 NKU_WLAN 启用自动连接，优先级 -10。Tailscale 从中继转为直连。
- Windows 收到来自 wlan0 和 eth0 的独立 UDP 39821 测试报文。有线读到 OpenSSH 标识，无线首次 2.5 秒读取超时，随后两次成功（1718 ms、16 ms）。Windows 默认出口仍为原 WLAN。
- 树莓派 U 盘按 UUID 挂载，移除 showexec，原配置备份在树莓派 `/etc/fstab.pre-usb.TeoJ1u`。
