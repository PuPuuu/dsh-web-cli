# 用户操作手册：Go 单二进制版 v0.1.0

2026-12-30 · 本机单用户，默认手动启停 · [English](#english) · [源码与打包](../CONTRIBUTING.md) · [已有数据请先读这里](reusing-existing-home.md)

## 1. 准备

只用全新的私有目录。不要复用 `~/.dsh`、旧脚本目录或早期快照。若之前设置过 `DSH_WEB_*`，请在干净终端操作。不要用 sudo。管理器是独立的二进制文件，官方 DSH 另装；请保留足够的磁盘空间用于 npm 缓存及运行副本。

安装要求 Node.js `^24.22.3 || >=26.13.1`（不含 25.x）和 npm。检查当前终端解析出的版本：

```bash
node --version
npm --version
```

下载可信发行包或快照后，先核对对应归档的 SHA-256，再在新的空目录解压。若只有一个包，下面第一条命令算出摘要后与清单中**同名**条目逐字对照；不要对缺少其他三个包的目录执行整份清单校验。将示例中的文件名改为本机实际归档，确认无误再解包。

```bash
shasum -a 256 /path/to/archive.tar.gz
tar -tzf /path/to/archive.tar.gz
tar -xzf /path/to/archive.tar.gz
./dsh-web-cli --version
```

归档应仅含 `LICENSE`、`NOTICE` 和 `dsh-web-cli`。摘要只能检查完整性，不代替签名或来源验证。若系统阻止未签名程序，不要关闭安全检查，可改用 [README 的源码构建方式](../README.md)。

## 2. 首次安装与登录

`doctor` 与 `install` 必须检查同一个端口。示例用 18788，避免默认的 7788 已被占用。使用绝对路径，优先让管理器创建目录；已有空目录须归当前用户且权限为 0700。

```bash
export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli-go"
export DSH_WEB_PORT=18788
./dsh-web-cli doctor && ./dsh-web-cli install --no-autostart
```

预检会短暂尝试绑定端口，不会启动 Host。安装使用独立 npm 前缀，禁用安装脚本，不改全局包。`--no-autostart` 指不注册登录自启，不是只装不启动。npm 阶段最长约 10 分钟。成功后：

```bash
./dsh-web-cli status --json
./dsh-web-cli url
```

在个人浏览器打开返回的完整登录链接。直接访问根地址看到 401 并不表示安装失败。登录后在官方 Models 页面配置账户或模型提供方。链接等同于凭据，不能发给别人、录屏或粘贴到 Issue。页面可访问不代表模型路由、费用、会话或插件已经验证。

## 3. 日常管理

顶层帮助按任务分组。查看参数时可用 `help <命令>` 或 `<命令> --help`，无需已安装实例。例如：

```bash
./dsh-web-cli help backup
./dsh-web-cli migrate --help
./dsh-web-cli service install --help
```

新终端中使用同一程序和管理根。默认根无需再导出；非默认根需每次指定。安装后端口、数据目录、profile 和版本已固定。程序不生成全局启动器。

```bash
./dsh-web-cli help
./dsh-web-cli version
./dsh-web-cli profile
./dsh-web-cli logs 20
./dsh-web-cli restart
./dsh-web-cli stop
./dsh-web-cli start
```

- `start` 后台启动，Web 正常时重复调用不再创建 Host。`run` 是前台监管，先停止后台实例再使用，退出用 Ctrl-C。
- `stop` 只请求本次 Host 优雅退出，等待约 30 秒，不自动强杀。已安装但停止的实例再次停止也成功。`restart` 会中断当前页面，重新执行 `url` 获取本轮链接。
- `url --raw` 只打印链接，勿用于公开流水线。`logs` 默认 40 条，数量允许 1 至 10000，仅展示管理事件，不提供上游原始输出。
- `--version` 仅显示管理器版本和提交；源码直编默认 `dev unknown`。`version` 另列推荐、磁盘安装与运行版本。`profile` 输出预期目录，不保证目录已经生成。
- 旁路 `migrate`、`upgrade`、`backup`、`restore`、`recover`、私有 Node 及实验性用户服务见[维护手册](maintenance.md)。不提供原地回灌或自动更新。手动实例停用只需停止，系统托管实例先注销。退回旧入口仅适用于旧数据一直独立且未迁移的情况。

## 4. 配置、版本与多实例

| 变量 | 新装规则 |
|---|---|
| `DSH_WEB_NODE` | 可选私有 Node 绝对路径；已安装实例使用原路径 |
| `DSH_WEB_HOME` | 默认 `~/.local/share/dsh-web-cli-go`，保存 `instance.json`、`runtime`、`work`、`run`、`logs` |
| `DSH_WEB_DSH_HOME` | 默认管理根下的 `dsh-home`；自定义目录必须独立、空白。外部 `DSH_HOME` 不能切换实例 |
| `DSH_WEB_PORT` | 1024 至 65535，默认 7788；首次安装的 `--port` 优先，之后清除冲突覆盖 |
| `DSH_WEB_PROFILE` | 仅 `web`，不自动选择已有 profile |
| `DSH_WEB_VERSION` | 默认 `0.3.0-rc.5`；新目录另可选 `0.4.0-rc.1` 或 `0.4.0-rc.2` |
| `DSH_WEB_CHANNEL` | `stable` 为离线固定值；`latest`、`next`、`alpha` 可查询，非默认通道安装仍须指定允许的精确版本 |
| `DSH_WEB_REGISTRY` | 默认 `https://registry.npmjs.org`，另允许 `https://registry.npmmirror.com`，使用镜像前自行核实信任关系 |
| `DSH_WEB_AUTOUPDATE` | 安装时仅允许未设置、空值或 `0`。旧版 Python、服务标签配置不用于 Go 版 |

只读查询，不升级。已知版本按验证列表比较；未知版本既不推断新旧也不放行安装。

```bash
./dsh-web-cli check
DSH_WEB_CHANNEL=next ./dsh-web-cli check
```

要另试 0.4，在子 Shell 中使用**另一套空目录和端口**，退出后不会切换原终端的管理根。以下示例试完即停。

```bash
(
  export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli-go-04"
  export DSH_WEB_PORT=18789 DSH_WEB_VERSION=0.4.0-rc.2
  ./dsh-web-cli doctor && ./dsh-web-cli install --no-autostart || exit 1
  ./dsh-web-cli status --json
  ./dsh-web-cli stop
)
```

## 5. 状态与退出码

`status --json` 返回 `schema_version`、`state`、`running`、`pid`（Node Host）、`supervisor`（Go PID）、`port`、`installed_version`、`running_version`、`web_ready`、`ready`、`reason_codes`，有原因时另带首个 `reason`。未核实的 PID 和版本为 `null`。判断成功必须看 `state` 和退出码，不要只看单个布尔值。

| `state` | 含义与处理 |
|---|---|
| `web_ready` | 本轮链接已识别，未认证根请求返回 401，未发现已知降级原因。业务探针未实现，`ready` 为 `null` |
| `starting` / `stopping` | 正在变化，稍后再查，不要并行切换 |
| `degraded` | 监管者可达但发现异常。查看 `reason_codes`，例如 `workspace_unavailable`、`auth_unavailable`、`runtime_changed` 或 `layout_changed` |
| `unknown` | 归属不明或记录冲突。`running: false` 不证明已停止，不要强杀或删除锁 |
| `stopped` | 未发现本实例的运行记录和租约；不表示端口一定空闲 |

`status --json --stable-for 15s` 要求同一启动代连续采样就绪。可指定 1 秒到 5 分钟的窗口，最多额外等待 45 秒。短时 `auth_unavailable` 会重新计时；身份、配置或存储异常不会被当成正常。未完成连续验证可能返回 `stabilizing`。普通 `status` 仍是即时检查。

`status` 仅在 `web_ready` 退出 0，其他状态退出 1。一般命令成功为 0，操作失败为 1，用法错误通常为 2。显式指定 `--json` 时，配置冲突和用法错误也返回结构化错误。参阅[脚本与 AI Agent 指南](automation.md)。

## 常见问题（FAQ）

- **预检端口被占用**：新装时换空闲端口，再跑预检。已安装实例不要临时改端口。不会按端口停止其他程序。
- **目录非空、缺少归属记录或配置冲突**：确认选择的是正确根、正确版本的程序。保留原目录，换新目录试用，不要拷贝、伪造或手改归属文件。
- **安装中断**：若已有有效 `instance.json`，先检查 `status`、`doctor` 和 `logs`；确认停止且安装完整后使用 `start`，不要重复安装。残留 `.installing` 或候选目录时保留现场。
- **换了 Node 或找不到 npm**：启动使用首次安装时的绝对 Node 路径。恢复兼容的原路径后重新预检；`status` 和 `stop` 不要求当前 PATH 能找到 Node。不要直接改 JSON。
- **启动超时或控制连接失败**：先查状态和管理事件。Host 可能仍在写数据；保留 `run/go.json`、`.dsh-web-cli-active` 及数据目录，确认实际归属后再处理。可用 `recover --dry-run` 检查能否隔离失效记录；不能强制接管。
- **工作区或会话不可用**：停止继续写入，保留完整数据和原版本。仅换回旧程序不等于恢复数据。详见[已有实例说明](reusing-existing-home.md)。

## 参考资料

[设计和平台验证](design.md) · [隐私与故障报告](security.md) · [本地 GoReleaser 打包](../CONTRIBUTING.md) · [官方发行记录](https://github.com/deepseek-ai/deepseek-harness/releases)

## English

See the [English quick start](README.en.md) and [maintenance notes](maintenance.md#english). Select one new private manager root per instance. On a fresh install, use the same `DSH_WEB_PORT` for preflight and installation. Use `run` for foreground operation or `start` for background supervision. Only `status` with `state=web_ready` exits zero; `ready` remains unknown. On identity conflicts preserve the files and check for other writers. Never publish the output of `url --raw`. See [existing users](reusing-existing-home.en.md) before changing versions.
