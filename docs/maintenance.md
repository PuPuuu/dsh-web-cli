# Go 维护手册：迁移、备份、恢复与托管

2026-12-31 · v0.3.0 · 本机单用户。默认 `web` 与外部数据交接分开操作 · [新装](go-preview.md) · [English](#english)

## 按数据来源选命令

| 现在的情况 | 下一步 |
| --- | --- |
| Web 首次打开，看不到桌面历史 | 先[核对两边的数据目录](reusing-existing-home.md)，保留两边的新增内容。更换 CLI 不会自动合并对话 |
| 只有官方桌面或 Web 数据，没有旧 Bash 安装 | [v0.2.0 起提供的 `adopt`](reusing-existing-home.md#复用已有官方目录) 需要先停写、核实版本并建立独立冷备。`v0.1.0` 不提供此命令 |
| 有本项目的旧 Bash 启动器和安装记录 | 按第 1 节选择 `migrate` 或 `migrate --reuse-home`，不要把官方数据根当成旧管理根 |
| 已有 Go 实例 | 只换管理器请看[更新已有 Go 实例](go-preview.md#更新已有-go-实例)。接管实例不能走普通备份或升级；撤回用 `detach`，不回灌数据 |

## 操作前先确认

- 旧 Bash 命令和 Go 二进制不是同一程序。使用已核对来源的 Go 二进制。先读[旧实例识别](reusing-existing-home.md)，记下旧入口、实际数据根、profile、Node 和 DSH 版本。
- 除 `verify` 和 `service status` 外，本页维护命令必须明确选择 `--dry-run` 或 `--apply`。干跑不写文件、不安装包、不启动 Host；部分命令会检查 Node 版本、短暂测试端口或遍历数据。执行时重新检查，不复用过期结论。
- 所有输出目录使用新的绝对路径，父目录须已存在且可信。预留原运行包、数据、备份、候选及 npm 缓存的空间。**快照含会话、设置、凭据及可执行代码，未加密**，仅保存在自己的受保护磁盘，不能上传或提交。校验和不证明来源。
- 手动实例先停机，托管实例先注销。确认没有其他写入者和自动重拉机制，包括桌面版、任务调度和旧客户端。锁不约束外部工具。不要为绕过检查直接删除文件、锁或 PID。
- 副本转换不修改源，保留原端口；绝对工作区路径仍可能指向同一批外部文件。**不要同时启动原实例与副本**。特别检查计划任务、MCP、IM、模型与网络配置。副本不是沙箱。

## 1. 从旧 Bash 实例生成同版本副本

下面假定旧实例使用默认管理根。旧运行包必须完整，保留 `install.json` 和由旧安装器生成的启动器。先用原入口停止，确认旧服务不会重拉。不要手工拼接或执行未知 launcher。

```bash
OLD="$HOME/.local/share/dsh-web-cli"
NEW="$HOME/.local/share/dsh-web-cli-imported"
./dsh-web-cli migrate --from "$OLD" --dest "$NEW" --dry-run
```

核对显示的数据根、端口、版本及目标工作目录。目录含符号链接、未知启动器、旧状态、可能关联的用户单元、非默认插件或不受支持的存储都会保守阻断。只有确认停写后再执行：

```bash
./dsh-web-cli migrate --from "$OLD" --dest "$NEW" --apply
```

这一步复制原版 runtime 和数据，重建管理归属，不安装新版本、不切换旧入口、不登记服务、不启动副本。旧二进制和服务文件保留。早期 Go 快照不属于 Bash 输入。

### 例外：只换管理器，保留原外部数据路径

`migrate --reuse-home` 是单独的同版本交接模式。仅用于本机可信、已停机的 Bash 安装，允许原非 `desktop` profile、原插件和外部数据目录保持原样。仍须识别完整 launcher、旧包版本及原数据路径，不能用环境覆盖来猜测。不会重装、升级或启动 Host。与普通 `migrate` 不同，这个操作会在原数据目录新增管理归属文件，之后启动会使用该目录的运行租约。

先核实全部写入者均已退出，保留原启动器、运行包和注册信息，再按系统支持的方式制作**停写后的独立冷副本**。必须完整保留隐藏文件、数据库及伴随文件、软链本身和文件权限。冷副本是实际数据根的直接副本，不是 `backup` 命令的输出。保存在另一个私有目录，不能使用硬链接共享文件。程序只比对文件清单、类型、普通文件字节及链接目标，不跟随外部链接；不保证外部资源已备份，也不能证明在线数据库一致性。不能确认一致性时不要继续。

将 `OLD`、`NEW` 分别设为原管理根和不存在的新管理根，`COLD` 为冷副本数据目录，`NODE` 为原 Node 可执行文件，均需绝对路径。可选 `--work-dir` 指定已核实的原工作目录，先检查其中的 `.env` 和相对路径影响；不提供时使用私有工作目录。

```bash
./dsh-web-cli migrate --from "$OLD" --dest "$NEW" --reuse-home \
  --backup "$COLD" --node "$NODE" --dry-run
```

确认预检输出和停写状态后，才将最后一个参数改为 `--apply`。交接只复制程序目录，不复制真实数据。保留原 profile、端口、版本和已识别的主运行目录。外部接管实例不使用内置 `backup` 或 `upgrade` 自动处理自定义数据。先用新二进制显式选定新管理根，核实路径、登录和持续就绪，再切换自己的快捷入口。不得同时启动旧实例或桌面端。

```bash
export DSH_WEB_HOME="$NEW"
./dsh-web-cli doctor
./dsh-web-cli start
./dsh-web-cli status --json --stable-for 15s
```

若需撤销，使用当前 Go 二进制先停止并核实无遗留写入者，再运行 `detach --dry-run`，确认后执行 `detach --apply`。该操作把归属记录归档到管理根，不恢复数据库、不改快捷入口、不启动旧程序；要求两个目录支持同卷硬链接。确认数据仍兼容原版本后，才可恢复原快捷入口和管理方式。不要用冷副本覆盖交接后的新增数据。

## 2. 创建、校验与恢复备份

在干净终端明确选定已经停止的 Go 实例。使用不同路径保存每一份备份。

```bash
export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli-go"
SNAP="$HOME/dsh-snapshot-01"
RESTORED="$HOME/.local/share/dsh-web-cli-restored"
./dsh-web-cli backup --dest "$SNAP" --dry-run
```

确认后单独执行：

```bash
./dsh-web-cli backup --dest "$SNAP" --apply &&
  ./dsh-web-cli verify --from "$SNAP"
```

`manifest.json` 记录平台、版本、profile、端口和两份目录摘要。备份不含外部项目文件、Node 本体、系统注册、管理日志及运行租约。恢复只接受可信、同平台同架构的备份，需有兼容 Node。备份内容可通过校验，不代表业务可用；自定义配置可能仅能留档、不能自动启用。

```bash
./dsh-web-cli restore --from "$SNAP" --dest "$RESTORED" --dry-run
```

确认后：

```bash
./dsh-web-cli restore --from "$SNAP" --dest "$RESTORED" --apply
```

## 3. 旁路升级与撤回

仅可选择允许列表中更高的精确版本，禁止降级或跟随移动标签。以下示例从 0.3 新建 0.4 候选，**不会改变默认 pin**。须准备 npm。升级前快照和候选都要求不存在。

```bash
UP="$HOME/.local/share/dsh-web-cli-candidate"
BEFORE="$HOME/dsh-before-upgrade-01"
./dsh-web-cli upgrade --to 0.4.0-rc.2 --backup "$BEFORE" --dest "$UP" --dry-run
```

执行将先写入并验证备份，再安装候选，并用隔离的空白数据检查登录入口。不会自动用你的数据试跑。确认后：

```bash
./dsh-web-cli upgrade --to 0.4.0-rc.2 --backup "$BEFORE" --dest "$UP" --apply
```

在新终端将 `DSH_WEB_HOME` 设为选定副本。清除旧端口、数据根、profile 及版本覆盖。先做检查，确认新实例的任务及外部路径符合预期再启动。首次启动可能由上游迁移**副本**的数据格式。

```bash
export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli-candidate"
./dsh-web-cli doctor
./dsh-web-cli start
./dsh-web-cli status --json
./dsh-web-cli url
```

在浏览器检查非空工作区、文件关联、会话、任务与插件，重启后复核。`web_ready` 不是业务验收。若需撤回，先停止副本并留存新增数据，再回到原目录和原版本，或把升级前快照恢复到另一个新目录。**不会合并两侧新增的会话，不会把新格式交给旧程序。** 不支持原地 `rollback` 或自动升级。

## 4. 监管进程异常

仅当状态记录完整、运行锁可独占、两个旧 PID 都已不存在、端口空闲、无服务记录和未知租约内容时，才允许隔离旧记录。`recover` 不终止进程、不恢复数据、不自动启动。

```bash
./dsh-web-cli status --json
./dsh-web-cli recover --dry-run
```

核对没有其他写入者后才执行：

```bash
./dsh-web-cli recover --apply
./dsh-web-cli doctor
```

不能证明已停止时保持阻断。被复用的 PID、孤儿 Node、只有锁没有运行记录、损坏状态都可能需要人工处理。原运行记录保存在 `run/stale-*.json`，旧空租约改名留存，遗留控制目录不按模糊路径删除。

## 5. 用户级登录自启（实验）

仅 macOS launchd 和 Linux systemd 用户会话。程序和 Node 必须在长期稳定的绝对路径。托管不会将整个交互环境写入启动项。**先停手动实例。** 实机登录、重启、注销仍需分别验收。

```bash
./dsh-web-cli service install --dry-run
```

确认更改当前用户启动项后，登记并请求启动：

```bash
./dsh-web-cli service install --apply
./dsh-web-cli service status
./dsh-web-cli status --json
```

登记后不要使用手动 `start`、`stop`、`restart`。先用原文件路径和原二进制注销，再更换管理器。仅同一实例、相同程序摘要和完全一致的启动项允许注销。

```bash
./dsh-web-cli service remove --dry-run
```

确认后停止并撤销登录自启，保留数据：

```bash
./dsh-web-cli service remove --apply
```

## 6. 私有 Node

可选。自己取得可信官方归档及独立核实的完整 SHA-256。Unix 使用 `.tar.gz`，Windows 原型使用 `.zip`，版本和 CPU 必须匹配。只提取 Node 和配套 npm，不安装全局命令。先设置实际归档路径和摘要变量 `ARCHIVE`、`SHA256`。

```bash
NODE_DIR="$HOME/dsh-node-01"
./dsh-web-cli node import --from "$ARCHIVE" --sha256 "$SHA256" --dest "$NODE_DIR" --dry-run
```

执行会运行校验后的 Node 版本命令。确认来源后：

```bash
./dsh-web-cli node import --from "$ARCHIVE" --sha256 "$SHA256" --dest "$NODE_DIR" --apply
export DSH_WEB_NODE="$NODE_DIR/bin/node"
```

新装、迁移或恢复时指定此路径。现有 Go 实例继续使用安装时保存的绝对路径；不得移动或原地替换其 Node。管理器直接用 Node 调用配套 `npm-cli.js`，不要求全局 npm 命令。上游工具或插件仍可能依赖自己的 PATH。

## 常见问题（FAQ）

- **中途失败怎么办？** 看报错并保留现场。`operation.json` 仅描述操作；没有 `instance.json` 的目标不是已完成实例。没有 `manifest.json` 的目录不是完整备份。换新路径重试，不自动清空上次目录。
- **哪些数据不自动处理？** 普通复制模式不处理非 `web` profile、非默认 bundles、插件或自定义 patch。显式外部接管不迁移其内容，也不评判插件兼容性。数据软链、特殊文件及已识别 SQLite、WAL 等后端拒绝目录快照。不能证明任意未知存储后端一致性。
- **Windows 可以正式用吗？** 首版 Windows 原型 CI 任务已通过，但这不等同于真实 DSH 验收。写操作默认阻断，隔离测试机可显式设置 `DSH_WEB_EXPERIMENTAL_WINDOWS=1`。需要支持本地 ACL 及 AF_UNIX 的系统，使用短路径。未验证真实控制台退出、安装与认证，不进入正式归档。

## 参考资料

[安全边界](security.md) · [验证范围](design.md) · [Node 官方发行目录](https://nodejs.org/dist/) · [上游发行记录](https://github.com/deepseek-ai/deepseek-harness/releases)

## English

For a desktop or Web home without a legacy Bash launcher, see [existing data](reusing-existing-home.en.md). The `adopt` command introduced in v0.2.0 is distinct from `migrate --reuse-home` and is not included in v0.1.0.

Stop all writers and unregister services before maintenance. `migrate` copies a recognized legacy Bash installation without upgrading it. The explicit `--reuse-home` mode keeps the original external profile and data in place, requires an independent offline copy and writes an ownership record. Stop first and use `detach` to release that ownership without restoring old files. `backup` stores the runtime and sensitive data; `verify` checks integrity, not trust. `restore` and `upgrade` create separate instances and never replace the source. Use absolute paths, a fresh destination and `--dry-run` first. Only `--apply` authorizes a write. Keep both sides if new sessions exist. Do not run duplicate schedules. `recover` quarantines provably stale state only. User services and Windows are experimental. See [existing installations](reusing-existing-home.en.md) and [quick start](README.en.md).
