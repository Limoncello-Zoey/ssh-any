# RC2 双介质验证记录

2026-12-14 CST。相同源码、Go 1.26.8 和本地模块缓存，以 `GOPROXY=off` 分别构建至两个新目录，`SHA256SUMS` 逐字节一致。清单 SHA-256：`61a46894aa06b0bbc66238e116a50148a88d7ad022e01d281d84e8f45ff36c57`。

在 Windows `E:\SSH-Any-RC2`（WSL `/mnt/e/SSH-Any-RC2`）和树莓派 `/media/zoey/5CB2-F83E/SSH-Any-RC2` 分别运行 `sha256sum -c --quiet SHA256SUMS`，均返回成功；每份清单 29 项，盘上除清单本身外共 29 个文件。两个 `resources/keys` 都为空。Windows x64、WSL2 Linux x64 和树莓派 ARM64 均通过各自介质上的 `-status` 普通用户启动检查。

候选包包含操作说明、兼容性表与 [分项实测记录](release-audit.md)。RC2 不变更网络配置，不代表真实物理插线验收或正式发行完成。
