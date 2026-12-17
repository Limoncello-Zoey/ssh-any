# SSH-Any · 用 U 盘临时接入另一台电脑

**[下载 SSH-Any.zip](https://github.com/Limoncello-Zoey/ssh-any/releases/latest/download/SSH-Any.zip)** · [全部版本和校验值](https://github.com/Limoncello-Zoey/ssh-any/releases)

一个包里有 Windows x64、Linux x64、Linux ARM64（含 64 位树莓派）的主控程序和 SSH Host。两台设备接入能互访的局域网，就能用 Codex 或 SSH 终端操作另一台电脑。无需编译或安装常驻 SSH 服务。

1. **在主控电脑上解压**，按下表运行一次准备程序。它会生成或复用你的密钥，安装带主控程序的 `ssh-any` Skill，并将公钥放进 `usb`。记下 `Operator` 指纹。
2. **只复制整个 `usb` 文件夹**到 U 盘。把盘插到被控机，打开 `usb`，按下表启动 Host。
3. **在被控机确认授权**。核对账户和 `Operator` 指纹后输入 `yes`，主控即可按这个账户的权限执行任意命令。保持窗口打开。
4. **回到主控电脑**，向 Codex 说：「用 $ssh-any 连接，Host key 是 SHA256:…，先告诉我连到了哪台设备。」换成被控机显示的完整 `Host key`。结束时在被控机按 Ctrl+C 或关闭 Host 窗口撤销访问。

| 在哪台设备上操作 | 主控端：在解压目录准备一次 | 被控端：每次从 U 盘的 `usb` 中启动 |
| --- | --- | --- |
| Windows x64 | 双击 `Setup.cmd` | 双击 `Start.cmd` |
| Linux x64 / ARM64 | `sh setup.sh` | `sh start.sh` |
| Codex 在 WSL，网络和密钥在 Windows | 在 Windows 盘的解压目录运行 `sh setup.sh --windows` | Windows 上双击 `Start.cmd` |

同一个主控账户和配好的 U 盘，下次直接启动 Host，核对本次的新指纹即可。私钥始终留在主控电脑上。

[不用 Codex、升级与排障](docs/quickstart.md) · [Skill](SKILL.md) · [兼容性](docs/phase2-compatibility.md) · [验收矩阵](docs/portable-tests.md) · [早期双盘交付记录](docs/phase2-release.md)

## 从源码构建

开发者在 Linux x64 或 WSL 中准备 Go 1.26、Bash、GNU coreutils、Python 3、unzip，在仓库根目录执行 `bash scripts/package-release.sh`。输出 `dist/SSH-Any.zip` 和 `dist/SSH-Any.zip.sha256`。只要目录时执行 `bash scripts/build-portable.sh --release dist/新目录`。推送 `v主版本.次版本.修订号` 标签会触发测试、打包和 GitHub Release 发布。
