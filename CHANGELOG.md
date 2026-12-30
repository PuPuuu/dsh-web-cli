# 更新记录

## 未发布 · 2026-12-30 · 实例维护候选

- 增加[维护命令](docs/maintenance.md)：旧版只读识别、同版本旁路复制、完整目录快照与校验、恢复到新目录、旁路升级及失效状态隔离。默认版本不变。
- 增加实验性用户级 launchd、systemd，私有 Node 导入、跨平台握手及 Windows 原型。正式矩阵仍限 macOS 和 Linux。
- 新增只读 Go 检查、手动审批后生成 Release 草稿的配置；本地快照继续禁用上传。补充 Linux 真实包集成及可选性能测量。

- 支持固定外部主目录的历史启动器、已知 registry 简写和已退出的历史工具 PID。新增同版本 `migrate --reuse-home`、停机字节校验、`detach` 和 `status --stable-for`；旧安装与其他版本升级的保护不变。

## 2026-12-29 · Go 手动预览（历史）

- 新增仅依赖 Go 标准库的单文件管理器。官方 DSH 仍需要 Node，首次安装需要 npm。GoReleaser 提供 macOS、Linux 双架构本地快照，不是正式签名发行包。
- 新安装默认根为 `~/.local/share/dsh-web-cli-go`，与旧 Bash 根分开。支持全新 `web` 实例，默认版本 `0.3.0-rc.5`，另可显式选择 `0.4.0-rc.1` 或 `0.4.0-rc.2`。不会自动跟随 npm 标签。
- `install`、`start` 和 `logs` 不再默认输出登录链接；显式使用 `url` 或 `url --raw`。状态保留五个旧 JSON 字段，并区分监管者、Host、Web 入口和未知的业务健康。
- 监管者在执行命令前核对完整运行身份。新增数据目录归属检查，旧 Bash 入口拒绝已标记的 Go 实例。旧快照与新控制协议、归属记录不兼容，请用原入口停止并保留原目录。
- 尚无迁移、升级、回滚、系统托管或原生 Windows 支持。参考[新装手册](docs/go-preview.md)、[已有实例说明](docs/reusing-existing-home.md)及[平台验收矩阵](docs/design.md)。
