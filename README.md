# SSH-Any · 用 U 盘临时接入另一台电脑

**[下载 SSH-Any.zip](https://github.com/Limoncello-Zoey/ssh-any/releases/latest/download/SSH-Any.zip)** · [全部版本和校验值](https://github.com/Limoncello-Zoey/ssh-any/releases)

一个包里有 Windows x64、Linux x64、Linux ARM64（含 64 位树莓派）的主控程序和 SSH Host。两台设备接入能互访的局域网，就能用本机 Agent 或 SSH 终端操作另一台电脑。无需编译或安装常驻 SSH 服务。

**把下载路径发给电脑上的 Agent，直接说：**

> SSH-Any 发行包在 `D:\Downloads\SSH-Any.zip`。请解压并按包里的 INSTALL.md 配置主控、安装 ssh-any Skill，完成后告诉我要复制哪个目录和核对哪个指纹。

也可以给已解压的文件夹路径。Agent 会准备好密钥和 `usb`，私钥留在主控电脑。自己用终端的用户可双击 `Setup.cmd` 或运行 `sh setup.sh`，只准备密钥和 `usb`。

1. 把 Agent 指出的整个 **`usb` 文件夹**复制到 U 盘，插到被控机。
2. 打开 `usb`，Windows 双击 `Start.cmd`，Linux 运行 `sh start.sh`。核对账户和 `Operator` 指纹，输入 `yes` 后主控可按该账户权限执行任意命令。
3. 保持窗口打开，告诉 Agent：「用 ssh-any 连接，Host key 是 SHA256:…」。填入被控机显示的完整 `Host key`。结束时关闭 Host 窗口或按 Ctrl+C 撤销访问。

下次用同一只盘直接从第 2 步开始。每次启动都会生成新的 `Host key`。

[终端用法、升级与排障](docs/quickstart.md) · [Skill](SKILL.md) · [兼容性](docs/phase2-compatibility.md) · [验收矩阵](docs/portable-tests.md) · [早期双盘交付记录](docs/phase2-release.md)

## 从源码构建

开发者在 Linux x64 或 WSL 中准备 Go 1.26、Bash、GNU coreutils、Python 3、unzip，在仓库根目录执行 `bash scripts/package-release.sh`。输出 `dist/SSH-Any.zip` 和 `dist/SSH-Any.zip.sha256`。只要目录时执行 `bash scripts/build-portable.sh --release dist/新目录`。推送 `v主版本.次版本.修订号` 标签会触发测试、打包和 GitHub Release 发布。
