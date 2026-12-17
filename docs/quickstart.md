# SSH-Any 使用指南

## 第一次：在主控电脑上准备

从 [Releases](https://github.com/Limoncello-Zoey/ssh-any/releases) 下载 **SSH-Any.zip**，将下面的示例路径换成 ZIP 或已解压目录的实际路径，发给本机 Agent：

> SSH-Any 在 `D:\Downloads\SSH-Any.zip`。请按发行包中的 INSTALL.md 配置主控、安装 ssh-any Skill 并自检。告诉我 Operator 指纹和要复制的 usb 文件夹路径。

Agent 会按运行环境选择主控程序，生成或复用本机密钥，将公钥放入 `usb`，并按自身约定安装 Skill。私钥保存在对应主控账户的 `.ssh-any` 中。若你在 WSL 使用 Windows 的网络和身份，可以在消息里说明。

**只用终端：** 解压后在 Windows 双击 `Setup.cmd`，在 Linux 运行 `sh setup.sh`。这两个入口只准备密钥和 `usb`，不安装 Skill。记下 `Operator:` 指纹。

准备完成后，只把整个 `usb` 文件夹复制到 U 盘。

## 每次接入：在被控机启动

两台设备加入允许互访的热点或用网线直连。在被控机打开 U 盘里的 `usb`，用普通账户双击 **`Start.cmd`**（Windows），或在此打开终端运行 **`sh start.sh`**（Linux，自动选架构）。

核对 `Account:` 和 `Operator:`，不符就退出。**输入 `yes` 后，主控能以这个账户执行任意命令。** 保持窗口打开，将 `Host key:` 后完整的 `SHA256:…` 通过可信方式告诉主控。它和 `Operator:` 是两个不同的指纹。

## 回到主控：让 Agent 连接

在安装 Skill 的环境新开会话，替换下面的指纹：

> 用 ssh-any 连接，Host key 是 SHA256:… 。只告诉我账户、系统和网络路径，先不要执行远程任务。

确认设备正确后再交代任务。若未找到 Skill，让 Agent 检查它的安装位置和加载状态。

## 或者自己使用终端

以下示例是 Windows 控制树莓派。在主控电脑的本地解压目录打开 PowerShell：

```powershell
$c = '.\controller\sshany-connect-Windows-x64.exe'
& $c status
```

如果 `Connected` 为 `true`，先核对 `Account`、`Platform` 和 `Route`。已经连到正确设备就跳过 `connect`。若 `Connected` 为 `false` 但 `RunID` 仍有值，先看下方的断线处理。**首次连接**（没有旧 `RunID`）执行：

```powershell
$pin = Read-Host '粘贴树莓派显示的 Host key，包含 SHA256: 前缀'
& $c connect -fingerprint $pin
```

确认 `Connected` 为 `true`、`Platform` 为 `linux`、`Account` 是刚才启动程序的账户，`Route` 指向预期网络。先试两条只读命令：

```powershell
& $c run -- 'whoami'
& $c run -- 'uname -m'
```

第一条应返回树莓派的用户名，第二条在 64 位树莓派系统上通常返回 `aarch64`。两条命令复用同一个连接。重新打开 PowerShell 时，先回到本地发行目录并重新定义 `$c`。

### 打开交互终端

**自己操作：** 主控电脑有 OpenSSH 客户端时，在 PowerShell 执行：

```powershell
$state = & $c status | ConvertFrom-Json
if ($state.Connected) { ssh -F $state.Config ssh-any }
```

看到远端提示符后就能交互操作。输入 `exit` 退出这一个终端。主控会话可以继续使用。

## 结束使用

在主控端关闭单独打开的 SSH 终端，再运行 `& $c disconnect` 清除主控会话。**要立即撤销所有访问，在被控端按 Ctrl+C 或关闭 Host 程序。** 确认程序退出后再弹出 U 盘。下次启动 Host 要重新确认授权并核对新的 `Host key`。

## 换方向或改用网线

程序按**运行它的那台设备**选。下表路径都相对于 `SSH-Any-Phase2`。只在主控机使用初始化器和主控程序，只在被控机启动 Host。

| 运行平台 | 初始化器 | 主控程序 | Host |
| --- | --- | --- | --- |
| Windows x64 | `init-keys/init-Windows-x64.exe` | `controller/sshany-connect-Windows-x64.exe` | `usb/Windows-x64/ssh-any.exe` |
| Linux x64 | `init-keys/init-Linux-x64` | `controller/sshany-connect-Linux-x64` | `usb/Linux-x64/ssh-any` |
| Linux ARM64 | `init-keys/init-Linux-arm64` | `controller/sshany-connect-Linux-arm64` | `usb/Linux-arm64/ssh-any` |

**树莓派控制 Windows：** 在树莓派执行 `sh setup.sh`，复制 `usb` 后在 Windows 双击盘上的 `Start.cmd` 并授权。回到树莓派的本地发行目录：

```bash
c=./controller/sshany-connect-Linux-arm64
"$c" status
# 仅在没有旧会话时连接
read -r -p 'Windows Host key: ' pin
"$c" connect -fingerprint "$pin"
"$c" run -- 'ver'
```

Windows 远程命令使用 `cmd.exe` 语法。结束时执行 `"$c" disconnect` 并关闭 Windows Host。

**仅走网线：** 启动 Host 和主控 `connect` 时都显式加上 `-link wired`，Host 请直接运行上表的程序。两端都省略 `-link` 时允许有线和无线，主控优先尝试可用的有线路径。网线插上后要等系统取得兼容地址；只有链路灯亮并不保证能连接。

## 升级与卸载

升级时把新版发行包路径告诉 Agent，让它保留原账户身份并更新 Skill 及配套主控。旧版 v2.0.1 的 Setup 曾自动安装 Skill，升级时请让 Agent 先检查已有安装。卸载时只移走对应 Skill 目录，密钥单独保留。若遇到 `refusing to replace existing public key`，请使用干净的解压目录。

## 常见问题

| 现象 | 下一步 |
| --- | --- |
| 找不到密钥或授权失败 | 确认运行主控的是初始化时的用户，被控端拿到的是写入相应 `operator.pub` 的那份 `usb`。复制时保留整个 `usb`，不要只拷贝可执行文件。 |
| Linux 提示 `Permission denied` | 将整个 `usb` 复制到当前用户可执行的本地目录，给对应程序加执行权限，例如 `chmod u+x ./usb/Linux-arm64/ssh-any`，再从该目录启动。 |
| 等待网络、发现列表为空 | 在 Windows 执行 `& $c discover -wait 5s`。确认 Host 已授权、两端模式一致、设备都有地址。热点可能禁止客户端互访，可换一个允许互访的热点。 |
| 找到了设备但连接超时 | 发现成功不代表 SSH 端口可达。检查网络隔离和系统对该程序的入站提示。不要关闭整机防火墙。 |
| 指纹不符 | 停止接入，重新向被控端核对本次启动的 `Host key`。 |
| 断线后还有 `RunID` | 保持原 Host 运行，网络恢复后执行 `& $c status`，必要时执行 `& $c rediscover`。结果未知的命令先检查是否已经生效，避免重复执行。 |
| Host 已关闭或重启 | `& $c disconnect` 清掉旧记录，再由被控端重新授权。使用新的指纹连接。 |

[平台兼容性与一期回退](phase2-compatibility.md) · [实机验收记录](portable-tests.md)
