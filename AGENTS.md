# SSH-Any 工作约定

- 单 Agent 开发。每次开始工作及上下文压缩后，先重读 `docs/runtime-memory.md`。
- 每个可验证阶段完成后更新运行记忆，保持少于 100 行，细节用索引，过期结论移入 `docs/history.md`。不记录凭据。
- 通过无线上的 Tailscale 管理树莓派。有线仅供实验。保护 Windows 上网和树莓派无线接入，切换无线前安排树莓派本地自动恢复。
- 按 `docs/network-tests.md` 独立验收两种链路。在可复现节点检查变更并提交，遵守用户的通知要求。
