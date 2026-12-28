# dsh-web-cli

**用官方 DeepSeek Harness CLI 的浏览器界面，把内存留给你的工作和模型。** 这不是另一个聊天客户端或 DSH 分支。它把上游 `@deepseek-ai/dsh` 装到独立目录，在后台运行仅监听本机的 Web 服务，并提供日常管理命令。

[English](docs/README.en.md) · [设计与范围](docs/design.md) · [安全边界](docs/security.md) · [参与开发](CONTRIBUTING.md)

## 快速开始（macOS / Linux / WSL2）

前置条件：Bash、Python **3.9+**、Node（上游 0.3.0-rc.5 要求 `^24.22.3 || >=26.13.1`）、npm、curl、lsof。项目仅本地安装，不依赖桌面 App，也不会替换已有的全局 `dsh`。

```bash
git clone https://github.com/shkey/dsh-web-cli.git
cd dsh-web-cli
# 只装本项目私有目录，默认不注册任何自启
./bin/dsh-web-cli install --no-autostart
./bin/dsh-web-cli url
```

打开 `url` 输出的带 token 链接，在 DSH 的 **Models** 里登录官方账号或配置自己的 API Key。密钥和会话在 DSH 的实例目录内，不经过本项目、不会提交到 Git。默认可在浏览器访问 `http://127.0.0.1:7788/`；换端口用 `DSH_WEB_PORT`。

默认数据位于 `~/.local/share/dsh-web-cli/dsh-home`，**默认不读取或修改 `~/.dsh`、桌面 profile 或全局 npm/mise 安装**。要直接使用短命令，可把 `~/.local/share/dsh-web-cli/bin` 加入到自己的 `PATH`，或使用原仓库路径 `./bin/dsh-web-cli`。`install` 默认会安装并启动刚创建的本实例（但不会注册自启）；安装前可用仓库内的 `./bin/dsh-web-cli doctor` 查看环境，未安装时 `start` 不会启动。

**复用已有 DSH 家目录（可选）**：管理器目录与 DSH 数据目录可以分开。默认仍在管理器目录下使用 `dsh-home`；需要沿用旧 `~/.dsh` 时，停止会写该目录的旧 DSH 实例后，显式设置 `DSH_WEB_DSH_HOME="$HOME/.dsh"`，并用 `DSH_WEB_PROFILE` 指定其中已有的 profile（默认 `web` 不会自动识别旧 profile；`desktop` 不受支持）。管理器的 runtime、日志和回滚副本仍留在 `DSH_WEB_HOME`。接管前备份并确认没有其他 DSH 实例写入同一目录；完整命令、持久化、迁移与回滚步骤见[复用已有 DSH 家目录](docs/reusing-existing-home.md)。

> 支持先限定在 macOS / Linux（含 WSL2）的 user 进程；暂无原生 Windows、Docker 镜像、托管登录、共享 API Key 或模型服务。Linux 自启动依赖 systemd --user。

## 为什么省资源，又为什么仍需后台进程

桌面客户端包含 Electron 主进程、renderer、GPU/network helper 和桌面宿主。`dsh-web-cli` 直接启动官方 npm CLI 的 Host，由你已有的浏览器显示官方 Web UI；不在本机再起一套 Electron 窗口。

**这不是“纯 CLI、零界面、零内存”。** Host 仍然加载官方插件并运行 Node，内存随 profile、上下文和已加载会话变化。项目不承诺固定内存数字；在本机先前的对照中，桌面客户端与 CLI 分别出现过约 2–3 GiB 及数百 MiB 的不同采样值，不能外推到所有配置。

## 常用命令

```bash
dsh-web-cli start | stop | restart
dsh-web-cli status [--json]
dsh-web-cli url                  # 登录链接和首次使用提示；token 每次启动变化
dsh-web-cli url --raw            # 仅输出链接，适合脚本读取
dsh-web-cli logs [N]             # 最近 N 行日志（默认 40）；日志可能含 token
dsh-web-cli version              # 已安装与目标版本
dsh-web-cli check                # 只读查询，不升级
dsh-web-cli profile              # 当前所选 profile 的路径
dsh-web-cli doctor               # 环境与路径检查
```

**面向人和面向脚本分开**：`status`、`version`、`check`、`url`、`start`、`stop`、`doctor` 用中文说明下一步。脚本可继续使用 `status --json`（字段仍是 `running`、`pid`、`port`、`installed_version`、`running_version`）；`URL="$(dsh-web-cli url --raw)"` 只打印本次登录链接。单一命令细节可用 `dsh-web-cli help url`、`help start`、`help logs` 等查看。提示不是承诺：例如 `check` 不会升级，自动升级默认关闭，自定义 profile 的手工升级可能被保护性拒绝。

进程状态和停止由本项目记录的运行身份核验：检查 PID 的启动信息、运行入口和监听端口，避免把别处的 `dsh` 误当成自己的进程。**带 token 的 URL 每次启动都会变；旧浏览器 cookie 是否仍有效要看上游认证。** URL 等同于访问权，别贴进群聊或 issue，日志也要脱敏。

## 开机与升级

默认安装**不写 launchd/systemd**。选择登记登录自启：

```bash
./bin/dsh-web-cli install --autostart
./bin/dsh-web-cli install --autostart --auto-update   # 另注册每日 04:17 检查
./bin/dsh-web-cli remove                             # 只注销本项目服务，保留数据
```

默认稳定通道 `stable` 指向经过验证的 **0.3.0-rc.5**。npm 的 `latest` 当前是更早的 `0.3.0-rc.4`；所以不盲跟 tag，也不自动降级。新版本要先核对上游发布和 Node 要求，再用显式版本升级：

```bash
DSH_WEB_VERSION=0.4.0-alpha.1 dsh-web-cli upgrade --dry-run
DSH_WEB_VERSION=0.4.0-alpha.1 dsh-web-cli upgrade
```

升级只改本项目的私有 runtime：先验证候选，再替换并启动；失败则回滚旧 runtime。**不会自动改自定义 profile 或升级第三方插件。** `auto-update` 是显式开关，只对 stable pin 生效，不代表跟随移动标签或自动验证新插件。维护者可更新发布 pin；普通用户可用 `check` 先看变化，再决定是否升级。

### 插件

默认只用官方内置 web profile（`dsh-base` + `dsh-web-app`）。需要插件时，使用同一私有安装的官方命令；不要覆盖桌面 profile。升级前确认插件的 `engines.dsh` 与上游版本兼容。第三方插件自有凭据、数据和动态代码，本项目不预装也不背书。

## 设计、隐私与已知限制

架构、二进制安装流程、进程身份和回滚契约见 [docs/design.md](docs/design.md)；威胁模型、密钥边界、浏览器登录与无服务器模式见 [docs/security.md](docs/security.md)。

- **非零开销**：Node Host 启动和插件加载仍有成本，更不适合把无关插件堆到同一个实例。
- **不是桌面版替代品的超集**：桌面专属功能（托盘、原生窗口、应用菜单、桌面 webview、自动更新 UI、系统拖拽）不会由浏览器复制。
- **模型另配**：安装不包含 API Key、模型额度或账户授权；无密钥的任务不能完成。计费/服务由所选模型提供方决定。
- **隔离默认值**：默认只绑定 loopback，模型配置保存在实例数据目录。`DSH_WEB_HOME` 用于指定另一个管理器实例，管理器根不要指向 `~/.dsh`；若要复用旧 DSH 数据，显式设置独立的 `DSH_WEB_DSH_HOME`，并选择已有 `DSH_WEB_PROFILE`。不要把 token、带 token 的日志、`.env` 或会话数据库提交到 Git。
- **需要真实浏览器**：token 登录后由浏览器维护会话；更换浏览器、清 cookie、打开无痕窗口后可能需要重新取 URL。
- **平台限制**：Linux user systemd、桌面/SSH 权限、Node 原生依赖和网络代理可能导致安装失败，诊断输出不保证自动修复。Windows 请用 WSL2。
- **升级边界**：regression 或上游/插件不兼容时，先看 `check`、dry-run、停服务并备份；不要直接改全局 node_modules。`remove` 默认保留数据，删数据请自己先确认并备份。

## 开发与验证

```bash
bash tests/test.sh
shellcheck -S warning bin/dsh-web-cli scripts/*.sh lib/*.sh
```

测试只使用临时 HOME / DSH 数据目录和测试端口；不启动桌面客户端，不写真实用户 profile。CI 额外进行语法和离线契约验证，不服用个人密钥。

欢迎报告真实的平台兼容问题、反例或改进，请附脱敏后的版本、平台、命令与错误。[Bug 模板](.github/ISSUE_TEMPLATE/bug_report.yml) / [安全报告](.github/SECURITY.md) / [贡献指南](CONTRIBUTING.md)。

## 归属与许可

这是针对 **[DeepSeek Harness](https://github.com/deepseek-ai/deepseek-harness)** 的封装与运维项目，核心能力归上游作者；本项目并非 DeepSeek 官方发布。包装代码用 [MIT License](LICENSE)，上游与第三方插件保留各自许可，归属见 [NOTICE](NOTICE)。不打包桌面客户端、个人设置、社区插件或 API Key。
