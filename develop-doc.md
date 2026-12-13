# 离线 SSH Host 自动部署与局域网发现交接系统 — 开发文档

## 1. 开发范围与总体规范

### 1.1 系统组成

本系统包含三大交付物：

- U 盘离线介质（usb_media/）：统一入口脚本/程序、多平台 SSH Host 离线安装包与源码包、预置公钥文件、配置文件。
- 下位机引导与广播代理（agent_node/）：负责环境识别、SSH Host 复用/安装/配置/自检、低频长周期广播与连接确认监听。
- 上位机发现与 SSH 接入 Skill（host_skill/）：负责局域网发现/手动 IP 兜底、现场确认配对、SSH 连接与环境探测、命令执行（stdout、stderr、exit_code）、文件上传与 SHA-256 校验、连接确认回执。

### 1.2 通用开发约束

- 全离线运行：下位机运行全程不依赖外网访问；任何包安装、配置修改均基于 U 盘本地资源或系统现有能力。
- 低依赖优先：下位机核心程序优先使用零外部运行时依赖的原生单文件二进制（如 Go / Rust 跨平台编译）或系统原生脚本（POSIX sh / PowerShell），避免强依赖目标机预装 Python/Node。
- 权限与文件系统兼容：U 盘若采用 exFAT/FAT32，不保留 Unix 权限位，下位机在写入公钥、脚本赋权或执行二进制前必须显式设置权限。
- 幂等性：同一台设备多次运行下位机程序时，不应重复写入重复公钥、重复创建冲突服务或产生脏状态。

## 2. U 盘目录与配置规范

### 2.1 推荐目录结构

```Plaintext
usb_media/
├── bootstrap.sh                  # Linux / macOS / BSD 统一入口脚本
├── bootstrap.ps1                 # Windows PowerShell 统一入口脚本
├── bootstrap.exe                 # Windows 免依赖启动器（可选，包装 bootstrap.ps1 或直接调用节点程序）
├── config/
│   └── handover.conf             # 广播端口、间隔、默认 SSH 端口、目标账号等配置
├── keys/
│   └── handover_pub.key          # 预置公钥（与上位机本地私钥配对）
├── bin/                          # 下位机引导与广播代理各平台二进制（零运行时依赖）
│   ├── node-agent-linux-amd64
│   ├── node-agent-linux-arm64
│   ├── node-agent-linux-386
│   ├── node-agent-darwin-amd64
│   ├── node-agent-darwin-arm64
│   └── node-agent-windows-amd64.exe
└── packages/                     # 离线 SSH Host 安装包与源码兜底
    ├── windows/
    │   ├── OpenSSH-Win64.zip
    │   ├── OpenSSH-ARM64.zip
    │   └── OpenSSH-Win32.zip     # 可选
    ├── deb-amd64/                # Debian/Ubuntu x86_64 openssh-server 及依赖 .deb 集合
    ├── deb-arm64/                # Debian/Ubuntu ARM64 openssh-server 及依赖 .deb 集合
    ├── rpm-amd64/                # RHEL/Rocky/CentOS x86_64 openssh-server 及依赖 .rpm 集合
    ├── rpm-arm64/                # RHEL/Rocky/CentOS ARM64 openssh-server 及依赖 .rpm 集合
    └── src/
        └── openssh-portable.tar.gz # 其他类 Unix 兜底源码包
```

### 2.2 config/handover.conf 配置约定

建议采用简单的 KEY=VALUE 键值格式，便于 sh、PowerShell 与编译型语言同时解析：

```Ini, TOML
DISCOVERY_PORT=39821
BEACON_INTERVAL_SEC=10
BEACON_SLOW_INTERVAL_SEC=30
BEACON_SLOW_AFTER_SEC=300
SSH_PORT=22
TARGET_USER=auto
ACK_DIR=/tmp/ssh_handover_ack
WIN_ACK_DIR=C:\Temp\ssh_handover_ack
PUBKEY_REL_PATH=keys/handover_pub.key
```

TARGET_USER=auto 表示由下位机按当前执行上下文或目标平台约定自动选择目标用户（例如非 root 时取当前用户，root 时优先取指定交接用户或 root；Windows 取当前登录用户或管理员用户）。

## 3. 下位机引导与广播代理开发指导（agent_node/）

### 3.1 模块划分

- 统一入口层（bootstrap.sh / bootstrap.ps1）：负责提权检查、定位 U 盘挂载路径、匹配对应 node-agent 二进制并启动。
- 环境探测模块（detector）：识别 OS 类型、发行版/版本、CPU 架构、当前权限、可用包管理器/服务管理器、本机非回环 IP 列表。
- SSH 部署与配置模块（ssh_provisioner）：检查现有 sshd；若不可用则匹配离线包安装或源码编译兜底；注入公钥并修正权限；确保端口监听与服务自启。
- 状态自检与修复模块（health_checker）：循环检查服务状态、端口监听、防火墙入站规则与认证配置，输出结构化诊断状态。
- 低频广播与确认监听模块（beacon_manager）：周期性发送 UDP 广播，同时监听连接确认信号；收到有效确认后停止广播并退出或进入驻留状态。

### 3.2 各模块开发要点

#### A. 统一入口层

Linux/macOS（bootstrap.sh）：

- 通过脚本所在目录反推 U 盘根路径（`SCRIPT_DIR="$(cd "$(dirname "$0")" && pwd)"`）。
- 检测 uname -s 与 uname -m（映射 x86_64 -> amd64，aarch64/arm64 -> arm64，i386/i686 -> 386）。
- 检查 id -u 是否为 0；若非 root，提示可通过 sudo 重新运行，或以降级模式运行仅上报权限不足状态。
- 对目标 `bin/node-agent-*` 执行 chmod +x 后前台运行，实时打印日志到终端。

Windows（bootstrap.ps1）：

- 检测当前是否具备管理员权限（[Security.Principal.WindowsPrincipal]）；若无管理员权限，尝试以 RunAs 提权拉起新窗口，或提示以管理员身份运行。
- 检测 [System.Runtime.InteropServices.RuntimeInformation]::OSArchitecture 匹配对应程序并启动。

#### B. 环境探测模块

输出数据结构（内部状态）：

- os_family: "linux" | "windows" | "darwin" | "bsd" | "unknown"
- distro: 如 "ubuntu"、"debian"、"rocky"、"centos"、"windows"、"darwin"
- arch: "amd64" | "arm64" | "386"
- has_admin: bool
- ipv4_addrs: []string（过滤 127.0.0.1 与明显无效接口，保留活跃网卡 IPv4）

兼容性注意：老旧 Linux 可能没有 /etc/os-release，需按 /etc/redhat-release、/etc/debian_version、uname -a 顺序兜底识别。

#### C. SSH 部署与配置模块

复用优先：先检查系统是否已安装 sshd 且版本满足基本连接要求；若已存在且可用，优先复用并确保其处于启用/运行状态，避免破坏原有系统服务。

分平台安装逻辑：

- Windows：解压 packages/windows/OpenSSH-Win64.zip（或对应架构包）至 `C:\Program Files\OpenSSH\`，执行 install-sshd.ps1 注册服务，设置 sshd 为自动启动并启动服务。
- Debian / Ubuntu 离线包：在 `packages/deb-<arch>/` 目录下使用 `dpkg -i *.deb` 安装；若存在依赖顺序问题，按本地 .deb 列表多次尝试或修复配置，不联网执行 apt update。
- RHEL / CentOS / Rocky 离线包：在 `packages/rpm-<arch>/` 目录下使用 `rpm -Uvh --replacepkgs *.rpm`（或本地离线 `dnf/yum localinstall --disablerepo=*`）安装。
- 其他类 Unix 兜底：若预编译包均不适用且存在 gcc/make 与 packages/src/openssh-portable.tar.gz，解压后执行 `./configure && make && make install`（注意配置好 sshd 运行用户与目录）。
- macOS：检查远程登录状态（systemsetup -getremotelogin），未开启时尝试开启。

公钥注入与权限修正：读取 U 盘 keys/handover_pub.key，去重追加写入目标用户的 authorized_keys。

- Linux / macOS：写入 ~/.ssh/authorized_keys；设置 ~/.ssh 为 0700，authorized_keys 为 0600，并使用 `chown -R <user>:<group> ~/.ssh` 修正属主。
- Windows：普通用户写入 `C:\Users\<User>\.ssh\authorized_keys`；若为 Administrators 组成员且 sshd_config 启用了 administrators_authorized_keys 机制，同步写入 `C:\ProgramData\ssh\administrators_authorized_keys` 并清理多余继承权限，仅保留 SYSTEM 与 Administrators 完全控制。

#### D. 状态自检与修复模块

每轮自检（建议间隔 2～3 秒，最多尝试若干轮或持续自愈）检查四项：

- sshd 进程/服务是否 running；未运行则尝试启动并记录错误原因。
- 目标端口（默认 22）是否处于监听状态。
- 主机防火墙是否放行对应端口：
  - Windows：检查/添加允许 TCP SSH_PORT 入站的防火墙规则（New-NetFirewallRule 或 netsh advfirewall）。
  - Linux：按存在的工具尝试放行（`ufw allow <port>/tcp`、`firewall-cmd --add-port=<port>/tcp --permanent && firewall-cmd --reload` 或 iptables 规则）。
  - 若无权限或策略锁定，记录 firewall_warning 字段而非直接崩溃。
- sshd_config 关键项：确认 PubkeyAuthentication yes 已开启；若目标机版本较老导致现代密钥算法不被支持，按实测兼容策略调整配置后重载 sshd。

#### E. 低频广播与确认监听模块

广播报文格式（JSON over UDP）：

```JSON
{
  "protocol": "ssh-handover-beacon/v1",
  "device_id": "host-a1b2c3d4",
  "hostname": "term-room3-01",
  "os": "linux",
  "distro": "ubuntu",
  "arch": "amd64",
  "ips": ["192.168.1.108"],
  "ssh_port": 22,
  "ssh_ready": true,
  "auth_mode": "pubkey",
  "nonce": "nonce-7f8e9d0c",
  "timestamp": 1765524400
}
```

发送策略：向局域网广播地址（如 255.255.255.255 及各非回环网卡子网定向广播地址）发送 UDP 数据包至 DISCOVERY_PORT。启动后前 BEACON_SLOW_AFTER_SEC 秒内按 BEACON_INTERVAL_SEC（默认 10s）发送；超时未连上则降频至 BEACON_SLOW_INTERVAL_SEC（默认 30s）持续等待。

“等待直到连接成功”的确认机制：

- 下位机在 ACK_DIR（Linux/macOS）或 WIN_ACK_DIR（Windows）监听确认文件（例如 `<nonce>.ack`），或监听本地回环/指定确认端口的确认消息。
- 上位机 Skill 建立 SSH 连接后，在远端执行确认命令写入 `<nonce>.ack`（内容包含 nonce 与连接时间戳）。
- 下位机检测到匹配当前 nonce 的确认文件后，校验通过即停止广播、输出 CONNECTED_ACK_RECEIVED 日志，并按配置退出或转入静默待命。

终端兜底输出：广播启动时，在控制台打印本机 IP、端口、nonce 及手动连接提示，防止机房网络屏蔽广播导致无法自动发现。

## 4. 上位机 Agent 与 Skill 开发指导（host_skill/）

### 4.1 Skill 职责边界

Skill 封装底层网络发现、SSH 连接、命令执行、文件上传与哈希校验细节，向 Agent 暴露清晰、结构化、可预测的工具接口，避免 Agent 自己拼接复杂 Shell 命令或猜测输出格式。

### 4.2 建议暴露的 6 个工具/动作

#### 1. discover_ssh_hosts

功能：监听 DISCOVERY_PORT 收集广播包，支持传入 timeout_sec（如 15s）与可选 manual_ips（手动 IP 兜底列表）。

返回结构：

```JSON
{
  "hosts": [
    {
      "device_id": "host-a1b2c3d4",
      "hostname": "term-room3-01",
      "os": "linux",
      "arch": "amd64",
      "ips": ["192.168.1.108"],
      "ssh_port": 22,
      "ssh_ready": true,
      "nonce": "nonce-7f8e9d0c",
      "source": "beacon"
    }
  ]
}
```

#### 2. confirm_device_pairing

功能：将发现到的候选设备关键信息（hostname、ips、os/arch、device_id、nonce）呈现给现场操作人员确认；若非交互自动模式，按约定策略校验。

返回结构：`{"confirmed": true, "selected_ip": "192.168.1.108", "ssh_port": 22, "nonce": "nonce-7f8e9d0c"}`。

#### 3. connect_and_probe

功能：使用上位机本地私钥连接目标 ip:ssh_port（用户按配置确定），建立会话并采集目标机环境信息。

探测内容建议：

- Linux/macOS：uname -a、发行版信息、当前用户、可用磁盘空间、可用传输/哈希工具（sha256sum / shasum / openssl / python3）。
- Windows：cmd /c ver 或 PowerShell 系统版本、当前用户、磁盘空间、可用哈希命令（CertUtil -hashfile 或 Get-FileHash）。

返回结构：`{"connected": true, "session_id": "...", "env": { ... }}`。

#### 4. run_remote_command

功能：在已建立的 SSH 会话上执行非交互式命令，严格分离返回 stdout、stderr 与整型 exit_code。

关键实现细节：

- 每次调用显式指定 command、timeout_sec（默认如 30s，老旧机器可调大）与 max_output_bytes（如 65536 字节）。
- 超时时终止远端进程/会话并返回 timed_out: true、exit_code: -1（或约定超时码），不无限挂起。
- 对超长输出截断并标记 truncated: true，防止上下文溢出。

返回结构：

```JSON
{
  "stdout": "...",
  "stderr": "...",
  "exit_code": 0,
  "timed_out": false,
  "truncated": false
}
```

#### 5. upload_file_and_verify

功能：将上位机本地文件上传至目标机指定路径，并校验文件完整性。

关键实现细节：

- 计算本地文件 local_sha256 与 local_size。
- 优先使用 SFTP / scp 上传；若目标机环境老旧导致 SFTP/scp 不可用，可退化为通过 SSH 管道分段写入目标文件（注意处理二进制与换行符）。
- 在目标机上计算远端文件 remote_sha256（优先 sha256sum，无则回退 shasum -a 256、openssl dgst -sha256 或 Windows `CertUtil -hashfile <path> SHA256`）。
- 比对 local_sha256 == remote_sha256（忽略大小写），返回 hash_matched。

返回结构：

```JSON
{
  "uploaded": true,
  "remote_path": "/tmp/handover_payload.tar.gz",
  "bytes_transferred": 1048576,
  "local_sha256": "...",
  "remote_sha256": "...",
  "hash_matched": true
}
```

#### 6. send_connection_ack

功能：在 SSH 连接建立且基础探针完成后，向目标机写入包含 nonce 的确认文件（如 `/tmp/ssh_handover_ack/<nonce>.ack`），通知下位机广播程序结束等待。

返回结构：`{"ack_sent": true, "nonce": "nonce-7f8e9d0c"}`。

## 5. 交接验证业务编排逻辑

上位机 Agent 串联上述工具完成单台机器的交接验证，建议按以下顺序执行并在任一步骤失败时立即停止并输出明确错误原因：

- 发现与确认：调用 discover_ssh_hosts；若列表为空且用户提供 IP，则走手动 IP 路径；调用 confirm_device_pairing 确认目标。
- 建连与探测：调用 connect_and_probe 建立 SSH 连接并获取运行环境信息。
- 通知下位机停止广播：调用 send_connection_ack 传入广播中的 nonce。
- 执行验证命令：调用 run_remote_command 执行交接检查命令，记录完整的 stdout、stderr 与 exit_code。
- 上传交接文件与校验：调用 upload_file_and_verify 上传完整文件，确认 uploaded: true 且 hash_matched: true。
- 汇总交接结果：输出整机交接报告（设备信息、环境摘要、命令 exit_code 与输出摘要、文件上传与哈希校验结果）。

## 6. 开发与联调里程碑建议

| 阶段 | 任务目标 | 验收标准 |
| --- | --- | --- |
| M1：基础骨架与密钥 | 生成共用公私钥；搭建 usb_media 目录；完成 bootstrap.sh / bootstrap.ps1 与 detector 模块 | 在目标系统插 U 盘运行入口，能正确打印 OS、架构、权限与本机 IP |
| M2：SSH 部署与自检 | 完成 ssh_provisioner 与 health_checker，实现复用/离线安装 sshd、注入公钥、修权限与放行端口 | 断外网状态下，目标机装完/启好 sshd，上位机可用本地私钥免密登录 |
| M3：广播与确认闭环 | 完成 beacon_manager 低频广播与确认监听 | 下位机持续低频广播；收到确认文件后停止广播并输出确认日志 |
| M4：上位机 Skill 与全流程 | 实现 Skill 6 个动作，跑通“发现 → 确认 → 建连 → 确认 → 跑命令取三元组 → 传文件验哈希” | 在典型老旧机器上端到端跑通完整交接流程，无外网依赖 |
