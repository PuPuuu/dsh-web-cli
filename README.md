# dsh-web-cli

在浏览器中使用官方 DeepSeek Harness（DSH），无需启动桌面客户端。这个非官方管理器负责安装独立的 npm 副本、监管本机 Host、获取登录链接和诊断运行状态，不提供模型服务、密钥或额度。

[English](docs/README.en.md) · [用户操作手册](docs/go-preview.md) · [已有实例](docs/reusing-existing-home.md) · [维护手册](docs/maintenance.md) · [更新记录](CHANGELOG.md) · [安全](docs/security.md) · [设计](docs/design.md) · [贡献](CONTRIBUTING.md)

## 先选入口

- **新建独立实例**：使用 Go 单二进制版。管理器是一个二进制文件，不依赖本仓库脚本、Python、curl、lsof 或 Git。首次安装官方 DSH 仍需 npm 和 Node.js（`^24.22.3 || >=26.13.1`），以后启动仍需该 Node。
- **已有会话、插件或安装**：继续使用原入口和原版本。`./bin/dsh-web-cli` 是旧 Bash 脚本，不是下文的 Go 文件。两者不能同时读写相同数据。旧外部 profile 可在停机冷备后按维护手册显式交接管理权。不要用新装、切换版本或重新生成启动项代替迁移。

## 快速开始（v0.1.0）

从 [GitHub Releases](https://github.com/shkey/dsh-web-cli/releases) 选择本机归档和 `checksums.txt`。macOS 用 `darwin`，Apple Silicon 用 `arm64`，Intel 或 x86-64 用 `amd64`。按[校验步骤](docs/go-preview.md)核实来源和摘要，在空目录解包。制品未签名、未公证；不要关闭系统安全检查。

如果选择从源码构建，在仓库根目录用 Go 1.25+ 执行以下命令。已下载归档的用户可跳过构建。不要覆盖正在使用的二进制。

```bash
go build -trimpath -o ./dsh-web-cli ./cmd/dsh-web-cli
./dsh-web-cli --version
```

在干净终端中选择**不存在的目录**和空闲端口。下面用 18788，避免与旧实例默认的 7788 冲突。预检失败先看提示，不要继续安装。

```bash
export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli-go"
export DSH_WEB_PORT=18788
./dsh-web-cli doctor && ./dsh-web-cli install --no-autostart
```

安装成功会立即启动，但不注册系统服务。确认状态后，在自己的浏览器中打开最后一条命令返回的链接，在上游 Models 页面配置账户或提供方。**链接等同登录凭据，不要分享或写进日志。**

```bash
./dsh-web-cli status --json
./dsh-web-cli url
```

新终端使用同一管理目录。端口、数据目录、版本和 Node 路径已保存。这里只监听 `127.0.0.1`，不代表 DSH 离线运行。

```bash
./dsh-web-cli logs 20
./dsh-web-cli restart
./dsh-web-cli stop
./dsh-web-cli start
```

## 查帮助与自动化

```bash
./dsh-web-cli help
./dsh-web-cli help migrate
./dsh-web-cli status --help
```

脚本与 AI Agent 使用 [JSON 调用指南](docs/automation.md)。先发现命令，再检查同一实例的持续就绪状态。不要将登录 URL 交给 Agent。

```bash
./dsh-web-cli help --json
./dsh-web-cli status --json --stable-for 15s
./dsh-web-cli doctor --json
```

## 已有数据和维护

先看[迁移、备份、恢复与托管](docs/maintenance.md)。维护命令默认不执行写入，须明确选择 `--dry-run` 或 `--apply`。以下只预检已停机的 Go 实例，不是安装或迁移命令。

```bash
./dsh-web-cli backup --dest "$HOME/dsh-snapshot-01" --dry-run
```

备份含凭据，不要上传。系统托管先注销，旧实例先核实写入者。恢复和升级都创建新目录，不覆盖原安装，也不自动合并新增会话。

## 范围与常见问题

- 默认 DSH 是项目固定的 `0.3.0-rc.5`，并非 npm 的移动标签。全新实例或符合升级条件的新副本可选 `0.4.0-rc.1` 或 `0.4.0-rc.2`。不要用旧程序打开新版写过的数据。
- `web_ready` 仅代表本轮 Web 登录入口有响应；`ready: null` 表示工作区和会话未独立验证。详见[状态、退出码及故障排查](docs/go-preview.md)。
- Go 版新增同版本旁路迁移、离线目录快照、恢复到新目录、旁路升级、残留状态隔离及可选私有 Node。用户级登录自启为实验功能；无原地回灌、无人值守更新或 Windows 正式发行包。GoReleaser 本地快照目标为 macOS 和 Linux 的 arm64、amd64。构建目标不等于实机支持，见[验证范围](docs/design.md)、[开发快照记录](docs/validation.md)及[迁移、回退与首版发布 SOP](docs/go-handoff-sop.md)。
- 一个活跃实例包含 Go 监管进程与 Node Host，浏览器和插件另计。没有固定内存节省承诺。

## 参考与许可

[上游 DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness) · [官方 npm 包](https://www.npmjs.com/package/@deepseek-ai/dsh) · [问题报告](.github/ISSUE_TEMPLATE/bug_report.yml) · [安全报告](.github/SECURITY.md)

本项目使用 [MIT License](LICENSE)。上游代码、商标和第三方插件各自保留原有归属，见 [NOTICE](NOTICE)。本项目不分发桌面客户端、DSH、Node 或个人配置。
