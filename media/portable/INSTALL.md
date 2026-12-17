# 交给本机 Agent：配置 SSH-Any

当用户要求安装或配置时，从本文件所在的发行目录完成以下操作。若收到的是 ZIP，先解压到新的可写目录。所有相对路径均相对于解压目录，处理好路径中的空格。无需拉取源码或编译。

1. 选择**主控电脑**使用的身份和网络，不按被控机架构选。`init-keys/` 里的初始化器和 `controller/` 里的主控必须来自同一行：

   | 主控环境 | 初始化器 | 主控 |
   | --- | --- | --- |
   | Windows x64，或从 WSL 使用 Windows 网络 | `init-Windows-x64.exe` | `sshany-connect-Windows-x64.exe` |
   | Linux x64 | `init-Linux-x64` | `sshany-connect-Linux-x64` |
   | Linux ARM64 | `init-Linux-arm64` | `sshany-connect-Linux-arm64` |

   WSL 使用 Windows 身份时，在 Windows 本地盘解压，通过互操作调用两个 `.exe`，Skill 安装在运行 Agent 的环境。Windows 和 Linux 用户密钥不同，不要复制私钥或擅自切换已有身份。若用户已经初始化过这份包，沿用原平台。
2. 用普通账户无参数运行选中的初始化器。Linux 文件缺执行权限时仅为所选程序加 `chmod u+x`。检查退出码、`Operator:` 和 `usb/resources/keys/operator.pub`。不同公钥冲突时保留原件，用干净的发行副本重试。不要读取或输出私钥。
3. 按**当前 Agent** 支持的用户级 Skill 安装方式，安装名为 `ssh-any` 的目录。将包根的 `SKILL.md` 原样放到该目录，另将选中的一个主控程序按原文件名放入该目录的 `controller/`，保留执行权限。只需这两个文件，不依赖解压目录、U 盘或固定配置路径。相同版本直接复用，遇到本地修改先保留备份。若当前环境不支持 Skill 或无法运行所选程序，明确说明未完成的部分。
4. 从安装目录运行该主控的 `status`，确认返回 JSON；未连接时 `Connected: false` 正常。核实 Skill 文件和主控就位，能检查 Skill 列表时核实是否加载，区分已复制和已加载。仅安装时不要连接、断开现有会话或执行远程命令。
5. 告知用户 Operator 指纹、应复制的 `usb` 绝对路径、Skill 安装位置和必要的重新加载步骤。提醒只复制整个 `usb` 文件夹，在被控端启动 `Start.cmd` 或 `sh start.sh`，核对指纹并授权。
