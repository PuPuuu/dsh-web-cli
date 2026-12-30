# 更新记录

## 尚未发布

- 新装默认使用官方 `DSH_HOME` 或 `~/.dsh`，Web 端口改为 3080。保留显式数据根覆盖；不会自动迁移已安装实例或合并会话。
- `doctor` 提醒当前数据目录与官方目录的差异，`install` 遇到已有数据时拒绝覆盖。新增[受保护的官方目录交接](docs/reusing-existing-home.md#复用已有官方目录开发版)，只绑定，不自动启动。

## v0.1.0 · 2026-12-30 · 首个 Go 发行版

- 顶层帮助按任务分组。`help <命令>` 和 `<命令> --help` 提供参数与安全说明。状态、版本和诊断分行展示。
- 新增[自动化契约](docs/automation.md)，包括 `help --json` 命令发现、稳定退出码、受控错误码和诊断结果。保留 `status` 顶层字段；`url` 与前台 `run` 不进入 JSON。
- 管理日志只接受已知事件格式。维护命令拒绝重复参数及含混的变更授权。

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
