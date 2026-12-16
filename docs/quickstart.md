# SSH-Any 二期安装与使用指南

下面用 **Windows 电脑控制树莓派** 举例。发出命令的电脑叫**主控端**，接收命令的设备叫**被控端**（Host）。你需要一份完整的 `SSH-Any-Phase2`、一只可写 U 盘，以及两台能在局域网内互访的设备。

首次使用做一次密钥初始化。以后用同一台主控、同一系统账户和已配好的 U 盘，直接从第 2 步开始。

## 1. 在 Windows 上准备 U 盘（首次使用）

将 U 盘插到 Windows。把完整的 `SSH-Any-Phase2` 文件夹复制到电脑本地，例如桌面。**在本地副本的目录里打开 PowerShell**：在资源管理器中打开这个文件夹，在地址栏输入 `powershell` 并回车。保留这个窗口，之后要从这里连接。

以下假设 U 盘是 `F:`。按资源管理器显示的实际盘符修改第一行，确认最终路径指向 **U 盘上的 `usb` 子目录**。

```powershell
$usb = 'F:\SSH-Any-Phase2\usb'
if (!(Test-Path "$usb\resources\keys")) { throw '请先检查 U 盘路径' }
.\init-keys\init-Windows-x64.exe -usb $usb
if ($LASTEXITCODE -ne 0) { throw '初始化失败，请先检查上面的错误' }
```

成功时会显示 `Operator:`、私钥位置和公钥位置。记下 `Operator:` 后的指纹，供被控端核对。初始化器在当前 Windows 用户目录的 `.ssh-any` 下创建或复用私钥，把公钥 `operator.pub` 写到指定的 U 盘。**私钥 `operator` 留在主控电脑，别发给别人或复制到 U 盘。** 如果提示 `refusing to replace existing public key`，盘上已有不同公钥。请用干净的发行副本为自己初始化。

如果 U 盘已经插在树莓派上，也可以在 Windows 本地副本运行 `.\init-keys\init-Windows-x64.exe`（省略 `-usb`），再把生成的 `usb\resources\keys\operator.pub` 复制到树莓派那份发行包的同一相对位置。

按上面的 U 盘方式操作时，安全弹出这只 U 盘，再把它插到树莓派。主控端继续用电脑上的本地副本。两只盘都要用时，分别对每一只运行上面的初始化命令；只初始化 A 盘不会改变 B 盘。

## 2. 在树莓派上启动并授权

让两台设备连接同一允许设备互访的热点。可以由 Windows 开移动热点让树莓派加入，也可以让两台设备同连手机热点。首次测试无需手填 IP、端口，也无需 Tailscale。

在树莓派文件管理器中打开 U 盘上的 `SSH-Any-Phase2`，在此目录打开终端。用日常账户执行：

```bash
./usb/Linux-arm64/ssh-any -link wireless
```

确认 `Operator:` 指纹和第 1 步一致，再检查程序显示的账户和授权范围。指纹不符就退出。**输入 `yes` 并回车后，持有对应私钥的人就能以这个账户执行任意命令**，包括修改该账户有权写入的文件。其他回答会拒绝本次授权。不要为了图方便用 `sudo` 启动。

保持窗口打开，把屏幕上 **`Host key:` 后面完整的 `SHA256:…`** 交给主控端。不要抄成操作者公钥指纹，也不要直接信任网络扫描结果里的指纹。

## 3. 回到 Windows，验证连接

在第 1 步的本地 PowerShell 窗口执行：

```powershell
$c = '.\controller\sshany-connect-Windows-x64.exe'
& $c status
```

如果 `Connected` 为 `true`，先核对 `Account`、`Platform` 和 `Route`。已经连到正确设备就跳过 `connect`。若 `Connected` 为 `false` 但 `RunID` 仍有值，先看下方的断线处理。**首次连接**（没有旧 `RunID`）执行：

```powershell
$pin = Read-Host '粘贴树莓派显示的 Host key，包含 SHA256: 前缀'
& $c connect -link wireless -fingerprint $pin
```

确认 `Connected` 为 `true`、`Platform` 为 `linux`、`Account` 是刚才启动程序的账户，`Route` 指向预期网络。先试两条只读命令：

```powershell
& $c run -- 'whoami'
& $c run -- 'uname -m'
```

第一条应返回树莓派的用户名，第二条在 64 位树莓派系统上通常返回 `aarch64`。两条命令复用同一个连接。重新打开 PowerShell 时，先回到本地发行目录并重新定义 `$c`。

## 4. 用终端，或交给 Agent

**自己操作：** 主控电脑有 OpenSSH 客户端时，在 PowerShell 执行：

```powershell
$state = & $c status | ConvertFrom-Json
if ($state.Connected) { ssh -F $state.Config ssh-any }
```

看到远端提示符后就能交互操作。输入 `exit` 退出这一个终端。主控会话可以继续使用。

**让 Agent 操作：** 让它在主控机上以初始化密钥时的同一用户运行，并告诉它本地发行目录。包里的 [SKILL.md](../SKILL.md) 是操作说明。可以分两轮说：

> 请按这个目录下的 SKILL.md 检查并复用 SSH-Any 连接。只告诉我连到了哪个账户、系统和网络，先别运行远程任务。

> 在刚才那台树莓派上查看磁盘剩余空间，只读，不修改文件。

如果从 WSL 控制 Windows 所属的网络，请让 Agent 调用 Windows 版主控程序。Linux 和 Windows 的用户目录、私钥与会话各自独立。

## 5. 结束使用

在主控端关闭单独打开的 SSH 终端，再运行 `& $c disconnect` 清除主控会话。**要立即撤销所有访问，在被控端按 Ctrl+C 或关闭 Host 程序。** 确认程序退出后再弹出 U 盘。下次启动 Host 要重新确认授权并核对新的 `Host key`。

## 换方向或改用网线

程序按**运行它的那台设备**选。下表路径都相对于 `SSH-Any-Phase2`。只在主控机使用初始化器和主控程序，只在被控机启动 Host。

| 运行平台 | 初始化器 | 主控程序 | Host |
| --- | --- | --- | --- |
| Windows x64 | `init-keys/init-Windows-x64.exe` | `controller/sshany-connect-Windows-x64.exe` | `usb/Windows-x64/ssh-any.exe` |
| Linux x64 | `init-keys/init-Linux-x64` | `controller/sshany-connect-Linux-x64` | `usb/Linux-x64/ssh-any` |
| Linux ARM64 | `init-keys/init-Linux-arm64` | `controller/sshany-connect-Linux-arm64` | `usb/Linux-arm64/ssh-any` |

**树莓派控制 Windows：** 给树莓派准备一份本地副本和独立的干净 U 盘副本。在树莓派本地发行目录执行 `./init-keys/init-Linux-arm64 -usb '/实际挂载路径/SSH-Any-Phase2/usb'`。将配好的盘移到 Windows，在盘上的发行目录打开 PowerShell，运行 `.\usb\Windows-x64\ssh-any.exe -link wireless`，按第 2 步授权。回到树莓派的本地发行目录：

```bash
c=./controller/sshany-connect-Linux-arm64
"$c" status
# 仅在没有旧会话时连接
read -r -p 'Windows Host key: ' pin
"$c" connect -link wireless -fingerprint "$pin"
"$c" run -- 'ver'
```

Windows 远程命令使用 `cmd.exe` 语法。结束时执行 `"$c" disconnect` 并关闭 Windows Host。

**仅走网线：** 启动 Host 和主控 `connect` 时都把 `-link wireless` 换成 `-link wired`。两端都省略 `-link` 时允许有线和无线，主控优先尝试可用的有线路径。网线插上后要等系统取得兼容地址；只有链路灯亮并不保证能连接。

## 常见问题

| 现象 | 下一步 |
| --- | --- |
| 找不到密钥或授权失败 | 确认运行主控的是初始化时的用户，被控端拿到的是写入相应 `operator.pub` 的那份 `usb`。复制时保留整个 `usb`，不要只拷贝可执行文件。 |
| Linux 提示 `Permission denied` | 将整个 `usb` 复制到当前用户可执行的本地目录，给对应程序加执行权限，例如 `chmod u+x ./usb/Linux-arm64/ssh-any`，再从该目录启动。 |
| 等待网络、发现列表为空 | 在 Windows 执行 `& $c discover -link wireless -wait 5s`。确认 Host 已授权、两端模式一致、设备都有地址。热点可能禁止客户端互访，可换一个允许互访的热点。 |
| 找到了设备但连接超时 | 发现成功不代表 SSH 端口可达。检查网络隔离和系统对该程序的入站提示。不要关闭整机防火墙。 |
| 指纹不符 | 停止接入，重新向被控端核对本次启动的 `Host key`。 |
| 断线后还有 `RunID` | 保持原 Host 运行，网络恢复后执行 `& $c status`，必要时执行 `& $c rediscover`。结果未知的命令先检查是否已经生效，避免重复执行。 |
| Host 已关闭或重启 | `& $c disconnect` 清掉旧记录，再由被控端重新授权。使用新的指纹连接。 |

[平台兼容性与一期回退](phase2-compatibility.md) · [实机验收记录](portable-tests.md)
