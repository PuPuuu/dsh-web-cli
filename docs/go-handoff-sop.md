# dsh-web-cli：从 Bash 迁到 Go、恢复演练与首版发布 SOP

| 项目 | 说明 |
|---|---|
| 记录日期 | 2026-12-30，覆盖 2026-12-29 至 2026-12-30 的实施与复盘 |
| 版本与基线 | 管理器 `v0.1.0`，提交 `b0ee54b36d55c397745d67ee1160c521ad9e2591`。这是历史基线，不是动态的最新版本 |
| 适用对象 | 本机单用户实例的维护者、发布者、只读诊断 Agent。示例采用 Bash，冷备示例仅适用于 macOS 同一 APFS 卷 |
| 状态 | 首版已发布，同版本接管及 CLI 入口更新已验收。真实系统托管、Windows 完整生命周期等仍待验证 |

**先确认换的是哪个程序。** 旧 Bash 管理器换成 Go 需要停写交接；改变 DSH 版本可能改变存储格式；同协议的 Go CLI 换入口则可以不重启。三者分别授权、分别验收，不能把一条成功消息当作全部完成。

> **v0.2.0 补充**：下文路径 B 记录的是首版 Bash 交接。示例里的 `adopt` 是 Bash 数组名，不是 v0.2.0 新增的同名子命令。如果来源是官方桌面版而不是旧 Bash 安装，先看[历史会话排查和官方目录交接](reusing-existing-home.md)。验证时应比对已知会话，不只检查文件数量和登录状态。

## 1. 选路径，明确停止条件

![先区分变更对象，再决定是否停机](diagrams/01-go-handoff.svg)

**文字版**：每次只选一行操作。进程或数据归属不明、有其他写入者、备份校验失败时，保留现场，不强杀、不删锁、不继续切换。

| 目标 | 操作与验收 | 撤回 |
|---|---|---|
| A　仅更新手动实例的 CLI | 另存核验过的新程序，保留旧目标。协议兼容时只切链接，复查 `--version`、Host 与监管 PID、端口 | 确认链接仍指向本次目标后切回，不重启、不回灌 |
| B　外部数据交给 Go 管理 | 先停旧写入者并核验冷副本，保留 DSH 版本、数据根和 profile。同一启动代持续就绪 15 秒，再验登录、工作区和任务 ID、唯一写入者 | 先停新实例，再执行 `detach` 预检；确认解除归属且原版兼容后恢复旧入口 |
| C　升级隔离实例的 DSH | 停机备份，创建更高版本的独立副本。非空工作区 v2 写成 v3 后仍应保留 ID 和目录关联，源及恢复副本仍可按 v2 读取 | 停候选，保留两侧数据，使用未改动的原目录或恢复到新目录。不要用旧版打开 v3 |

**第一次使用**没有旧实例时，直接走[全新安装](go-preview.md)，不要执行接管。**本次实际顺序**是先验证 C 的合成数据，再对本机执行 B，首版发布后才做 A。没有对本机真实数据执行跨代升级。

## 2. 固定基线，先在隔离环境验证

### 2.1 从旧实现提取必须守住的行为

| 旧实现暴露的问题 | Go 实现及验收依据 |
|---|---|
| 启动器依赖源码路径，Shell 与 Python 的解释器可能混用 | 单一 Go 二进制，后台与前台共用 `run`。从解包目录运行，不依赖原 checkout；官方 Node Host 仍需独立运行 |
| 只看端口、PID 或首页会误判归属与健康 | 监管者先核对完整配置、随机运行代和双方 PID，再通知自己的子进程。身份冲突测试必须证明原 Host **仍可用**，而不只看客户端报错 |
| 原始日志可能带登录链接，脚本靠人类提示判断结果 | 只保存允许的管理事件。凭据只在用户显式请求时返回。自动化使用版本化 JSON，不采集登录输出 |
| 默认 bundles 数组曾被当成标量，升级预检与实际执行不同 | 对照上游实际 profile；共享预检，拒绝未知插件、patch 和存储格式。程序和数据分开恢复 |

本次开发从 `b6d55b8` 开始，`6a82762` 是手动预览基线，`28055ee` 加入迁移和维护，`e727fd4` 增加 CLI 契约，`b0ee54b` 修复离线恢复夹具。管理器版本、上游版本、npm 标签和存储代是四类独立信息。首版固定新装 `0.3.0-rc.5`，允许的 0.4 候选为 `0.4.0-rc.1` 和 `0.4.0-rc.2`；不因远端标签变化而替换存量版本。

### 2.2 仓库与工具链

使用独立、干净的工作树。记录 **完整 SHA**，同时看未跟踪文件；不要把带未提交改动的快照名当成可复现提交。本次本机为 macOS arm64、Go `1.27.4`，模块目标 `1.25.0`，GoReleaser `2.16.0`。发行验收使用 Node `24.24.0`、npm `11.21.3`；现场接管保留原 Node `24.22.3`。首版 Node 要求为 `^24.22.3 || >=26.13.1`，不含 25.x。

在仓库根目录执行。检查中任何一步失败均先停下排查，不能跳过校验后发布。

```bash
set -euo pipefail
git status -sb -uall
git rev-parse HEAD
git worktree list
go version
go list -m all
test -z "$(gofmt -l cmd internal tests)"
go vet ./...
unset DSH_TEST_BINARY DSH_TEST_UPGRADE DSH_TEST_METRICS
go test -count=1 -timeout 120s ./...
go test -race -count=1 -timeout 120s ./...
for f in bin/dsh-web-cli lib/*.sh scripts/*.sh tests/*.sh; do
  bash -n "$f"
done
env -i HOME="$HOME" PATH="$PATH" bash tests/test.sh
goreleaser check packaging/goreleaser.local.yaml packaging/goreleaser.release.yaml
git diff --check
```

模块列表应只有本项目。竞态检测使用支持的本机编译工具链，不要把发布构建的 `CGO_ENABLED=0` 套到竞态测试上。`TestPreview` 未指定二进制时会跳过；离线测试通过不能代替真实 DSH 验收。

### 2.3 复现官方包验收和路径 C

先在**输出目录不存在**的独立检出构建。以下命令不发布；同名旧产物保留，换新检出而不是清空 `dist/`。

```bash
test ! -e dist && test ! -L dist || exit 1
goreleaser release --snapshot --skip=publish -f packaging/goreleaser.local.yaml || exit 1
(cd dist && shasum -a 256 -c checksums.txt)
```

核对每个归档只含普通文件 `dsh-web-cli`、`LICENSE`、`NOTICE`，架构与目标系统匹配。对可信本机归档在新空目录解包。`BIN` 为解包程序的绝对路径，`CACHE` 为隔离 npm 缓存，须有两个精确版本及所需平台依赖。缺包时另行准备，不借用个人凭据或放宽离线要求。

```bash
DSH_TEST_BINARY="${BIN:?set BIN}" \
DSH_TEST_NPM_CACHE="${CACHE:?set CACHE}" \
DSH_TEST_VERSION=0.3.0-rc.5 \
DSH_TEST_UPGRADE=0.4.0-rc.2 \
go test -run '^TestPreview$' -count=1 -v -timeout 15m ./tests
```

- 验证全新临时 HOME、独立端口、安装、认证换 Cookie、HTML、重启换链接、停止释放端口。不得将登录响应原文写入报告。
- 使用**非空**合成工作区。先校验快照，在空白环境试跑候选，然后由测试显式启动副本。核对 v3 的工作区 ID、标题、默认环境和目录资源；再分别用原版本启动恢复副本和源，确认仍是 v2。空工作区可能不触发迁移。
- 对独立实例手动操作时，按[维护手册](maintenance.md)依次预检和审批 `backup`、`verify`、`upgrade`、`restore`。备份与候选均用不存在的目标。恢复是新副本，不自动切换写入者。外部接管实例不适用此升级路径。
- 可选私有 Node 先用已独立核实 SHA-256 的官方归档执行 `node import`，再设置 `DSH_TEST_PRIVATE_NODE` 检验隐藏系统 PATH 的环境。性能采样单独设置 `DSH_TEST_METRICS=1`，不要把首次 401、RSS、模型响应和账单混为一谈。

## 3. 路径 B：真实旧实例停机交接

### 3.1 先盘点，暂不改变运行状态

在独立终端记录以下对照表。仅查看必要字段，不打印环境全集、launcher 原文、插件配置、原始上游日志或 Cookie。`command -v` 返回别名或函数时先查清来源，不执行未经核验的入口。

```bash
command -v dsh-web-cli
ls -ld "$HOME/.local/bin/dsh-web-cli"
```

| 证据 | 核对内容 |
|---|---|
| 命令与安装 | 快捷链接、最终程序路径与摘要、旧 `install.json`、私有包名、版本、`bin.dsh`。旧脚本不能按 Go 参数调用 |
| 实际运行 | `run/process.json`、PID 出生信息、父子关系、实际监听者、绑定地址、Node 可执行路径、工作目录、是否存在用户级服务和重拉机制 |
| 数据 | 原数据根及其真实路径、profile、`DSH_PRIMARY_RUNTIME`、工作区和任务存储代、ID 集合、会话目录集合、必要配置摘要、特殊文件、外部链接及数据库伴随文件 |
| 备份与撤回 | 冷备位置与可用空间、原程序和原链接目标、原始启动方式、撤回的同卷硬链接条件、负责人及允许中断的时间 |

示例只适用于已确认的 macOS 本机端口。查询失败与没有监听要分开；按用户名列举的文件句柄也不能证明没有其他账号、定时任务或随后启动的写入者。

```bash
lsof -nP -iTCP:"${PORT:?set PORT}" -sTCP:LISTEN -Fpcn
LC_ALL=C ps -p "${HOST_PID:?set HOST_PID}" -o pid=,ppid=,uid=,lstart=,comm=
lsof -nP -a -p "$HOST_PID" -d cwd -Fn
```

本次实测 DSH 监听 `127.0.0.1:7788`，80 端口属于其他程序。原 profile 为 `dsh-cli`，已有自定义依赖、patch、SQLite、WAL 和外部链接。普通复制模式拒绝这套布局是预期保护。先在临时 HOME 复现同款 launcher、同版本程序和模拟配置，演练接管、登录、重启、停止、撤销，不能在真实数据上试错。

### 3.2 停写与冷备

**先取得本次明确授权**：停机和任务中断、涉及凭据的本地备份、管理归属文件、入口替换及失败撤回。系统托管、版本升级、重写数据、推送与公开发布都不包含在普通接管授权内。

1. 保存原快捷链接目标、经核验的启动器及安装描述，记录原进程身份。用原管理方式优雅停止；托管实例先处理重拉。旧脚本的启动输出可能带链接，不要重定向到公共日志。
2. 独立确认原 Host 退出、端口释放、相关进程不再写该数据根、未知记录已查清。运行记录冲突或仍有写入者时停下，不按端口杀进程，也不直接删除记录。
3. 在可信磁盘创建新的私有冷备目录。下面是本次采用的 macOS APFS 方式，`DATA` 为已核实的数据根，`BACKUP_PARENT` 为已存在的受保护父目录，二者互不嵌套。其他系统使用本平台已经验证的停机备份方式。

```bash
umask 077
BACKUP_DIR=$(mktemp -d "${BACKUP_PARENT:?set BACKUP_PARENT}/pre-go.XXXXXXXX") || exit 1
COLD="$BACKUP_DIR/dsh-home"
test ! -e "$COLD" && test ! -L "$COLD" || exit 1
/bin/cp -cR "${DATA:?set DATA}" "$COLD" || exit 1
ls -ld "$BACKUP_DIR" "$COLD"
```

父目录和冷副本应归当前用户且权限为 `0700`。保留隐藏文件、数据库和伴随文件、链接本身。**同卷克隆不是异地容灾**，也不包含外部链接目标。冷副本必须是停写后的数据根直接副本，不是 Go 快照包，不得用共享 inode 的硬链接代替。备份含明文凭据和会话，绝不进仓库。旧实例恢复运行过就要重新停写、重新冷备。

### 3.3 预检、接管、启动

用可信绝对路径 `BIN` 指向长期保留的候选二进制。`OLD` 是旧管理根，`NEW` 是不存在的新管理根，`NODE` 是原 Host 实际使用的 Node，`WORK` 是确认需要保留的原工作目录。若不保留工作目录，移除 `--work-dir` 参数对；保留时应先核对 `.env` 影响。不要复制个人环境全集。

```bash
adopt=(migrate --from "${OLD:?set OLD}" --dest "${NEW:?set NEW}" --reuse-home
       --backup "${COLD:?set COLD}" --node "${NODE:?set NODE}" --work-dir "${WORK:?set WORK}")
"${BIN:?set BIN}" "${adopt[@]}" --dry-run
```

逐项核对数据根、profile、版本、端口、Node、工作目录和备份结果。只解析已识别的 launcher，不 `source`、不猜默认值。冷备校验比较条目、类型、文件内容、链接目标及独立文件身份，不能据此证明在线数据库一致性。干跑通过不代表获准执行。

**确认停写和本次执行授权后**，在同一终端使用相同参数。若预检后配置变动，重新开始。

```bash
"$BIN" "${adopt[@]}" --apply || exit 1
export DSH_WEB_HOME="$NEW"
"$BIN" doctor && "$BIN" start
```

确认已清除旧端口、版本、profile 和数据根覆盖。程序复制同版本 runtime，不执行 npm 升级；先写新根的 `instance.json`，再独占创建原数据根中的 `.dsh-web-cli-owner.json`。**只有实例描述不代表已接管成功**。`--apply` 本身不启动 Host。任何一步失败都先查目录、归属和进程，不在残缺目标上覆盖安装。

### 3.4 验收与切换

```bash
"$BIN" status --json --stable-for 15s
"$BIN" doctor --json
"$BIN" logs 20
```

放行前至少核实以下四项：

1. 同一运行代和双方 PID 持续可核验，新端口归目标 Host，旧 runtime 不再被引用。检查 Node 路径、工作目录和必要环境是否在**真实子进程**生效。
2. 未认证根请求返回 401；用户本人私下获取本轮链接，确认登录换 Cookie 后，干净根地址返回 HTML。不要把链接传给 Agent、命令行参数、截图或日志。
3. 与独立基线比较工作区、环境、任务的 **ID 集合**、profile 文件摘要及会话根目录差集。没有缺项不等于逐条会话、插件和模型功能已通过。
4. 确认只有期望的写入者，且旧入口未被其他操作者更改。最后才按第 6 节切换快捷入口。另开进程复查，不能只看启动脚本的返回值。

本次第二次交接后，比对了 5 个工作区、5 个环境和 2 项任务的身份集合，三份 profile 文件摘要一致，会话根目录未发现缺项。原 DSH `0.4.0-rc.1`、Node `24.22.3` 和数据路径未变。没有对真实会话发起模型请求。

### 3.5 失败撤回

- **尚未取得归属**：保留部分目标。先排除新 Host、旧重拉和其他写入者，再决定是否按原方式启动旧实例。
- **已经取得归属**：用新管理根及原接管二进制确认状态并优雅停止。核实进程、端口和写入者后，先运行下列预检。

```bash
"$BIN" stop && "$BIN" detach --dry-run
```

- 确认撤回授权和原版本兼容，再执行 `"$BIN" detach --apply`。检查归属已移出数据根、管理根留有 `detached-owner.json`，必要时恢复旧链接。该命令不还原数据，不启动旧版。若状态不明，停止自动处理。
- 用独立会话恢复旧 Host，待启动器退出后，再由新进程确认它仍有监听并可登录。若只剩残留状态，先核实双方 PID、出生信息与写入者。Go 的 `recover --dry-run` 只适用于可核验的 Go 运行记录，不能替代 `detach` 或用来清除 Bash 记录。

## 4. 人与 Agent 的调用验收

人看 `help` 的任务分组和 `help migrate` 的细节；Agent 先查命令能力，再按显式白名单调用。以[自动化契约](automation.md)为准。

```bash
"$BIN" help --json
"$BIN" help status --json
"$BIN" status --json
"$BIN" doctor --json
```

stdout 应为单个 JSON 对象。检查 `schema_version`、`command`、`ok`、`exit_code` 与进程退出码。`status` 保留顶层字段，其余结果通常在 `data`。`0` 表示该命令成功，`1` 表示未就绪或执行失败，`2` 表示用法错误。非零也要先解析 `error.code`。无有效对象、未知契约、超时或输出与退出码矛盾都按未知处理，不重试写操作。`url` 和 `run` 不提供 JSON。`ready: null` 表示未验证业务健康，不能推断为成功或故障。

## 5. 构建、审核与首次发行

**仅本地交付时，到本地提交为止。** 以下是已有首版的历史操作和以后发布的核对清单，不是重发 `v0.1.0` 的指令。不得复用历史授权、移动旧标签、覆盖同名附件或绕过审批。

1. **收录代码**：检查工作树和暂存清单，排除个人路径、日志、凭据、缓存、快照与发行包。逐项提交本次文件。若另获合入和推送授权，再确认目标分支、远端基线和祖先关系，快进合入；不强推。
2. **冻结提交**：核对主线、签出提交、候选标签解析后的提交及 CI 的 `headSha`。若修复产生新 SHA，即使只改测试，也要从新提交重建并重新验收。附注标签的对象 ID 与提交 ID 不能直接比较。
3. **本机构建**：在干净、无 `dist/` 的独立检出上使用匹配的本地标签构建，禁用上传。快照不是正式包。验收本机及跨平台归档，复跑第 2 节真实测试。

```bash
set -euo pipefail
TAG=v0.1.0
changes=$(git status --porcelain -uall)
test -z "$changes"
head_sha=$(git rev-parse --verify HEAD)
tag_sha=$(git rev-parse --verify "$TAG^{commit}")
test "$head_sha" = "$tag_sha"
test ! -e dist && test ! -L dist || exit 1
goreleaser release --skip=publish -f packaging/goreleaser.local.yaml
(cd dist && shasum -a 256 -c checksums.txt)
```

4. **远端检查**：仅在获准的发布任务中核对推送和标签。对照 `main` 与标签各自的 `Offline tests` 和 `Go checks`，看每项结论，跳过的可选真包测试不记作通过。Windows 原型任务成功不扩大正式发行范围。
5. **草稿与公开**：常规 `release.yml` 需要指定已存在的主线版本标签和独立环境审批，只生成草稿。本次首版因尚未配置该环境，另获一次性人工发布授权，用 `gh` 创建草稿、验证后公开。该路径不是后续默认操作。未经批准或任一条件不成立时停下。
6. **两次附件核验**：草稿和公开后分别下载到不同的新空目录。预期是 Darwin、Linux 各 `arm64`、`amd64` 共四个包，加 `checksums.txt`，不计平台自动生成的源码链接。先比预期清单和字节，再用本机已验证的摘要检查。公开后复核 `draft=false`、`prerelease=false`、Latest 指向目标标签。摘要不能代替来源验证、签名或公证。

以下仅比较已有本地副本。`BUILT`、`DRAFT_DIR`、`PUBLIC_DIR` 分别为构建输出、草稿下载和公开下载目录。

```bash
set -euo pipefail
: "${BUILT:?}" "${DRAFT_DIR:?}" "${PUBLIC_DIR:?}"
for dir in "$DRAFT_DIR" "$PUBLIC_DIR"; do
  cmp "$BUILT/checksums.txt" "$dir/checksums.txt"
  for os in darwin linux; do
    for cpu in arm64 amd64; do
      file="dsh-web-cli_0.1.0_${os}_${cpu}.tar.gz"
      cmp "$BUILT/$file" "$dir/$file"
    done
  done
  (cd "$dir" && shasum -a 256 -c checksums.txt)
done
```

**首版结果**：本机 62 项 Go 离线顶层测试、54 项 Bash 测试；修复后的 `main` 和 `v0.1.0` 共四次工作流成功。macOS arm64 真实验收包含合成非空工作区升级与恢复。Linux arm64 原生容器及 amd64 转译容器在非特权、断网、只读根下使用独立缓存完成官方 DSH 安装、认证、重启、凭据轮换与端口释放。五个附件在草稿和公开后均与本地一致。历史记录见[首版发行页](https://github.com/shkey/dsh-web-cli/releases/tag/v0.1.0)。

## 6. 路径 A：只更新本机快捷入口

当前发行版请先看[更新已有 Go 实例](go-preview.md#更新已有-go-实例)。macOS 的进程命令名可能显示快捷链接，不能只比对路径字符串。核实实际加载文件的设备号、inode 与候选文件摘要，并检查原启动环境中 Node 选项和代理设置是否变化。不要记录整个进程环境。

仅适用于同协议的手动实例。若已登记系统服务，注册信息绑定程序路径和摘要，须另行安排维护窗口；不要套用无中断流程。

1. 记录当前链接目标、管理根、Host 与监管 PID、监听端口、DSH 运行版本和状态。不是预期软链或存在托管冲突时停止。
2. 把已验收的本机包解压到新的私有版本目录。不要覆盖在运行的程序。先用**新程序绝对路径**查询 `--version`、`help --json`、`doctor --json` 和连续状态。必须能识别同一个实例。
3. 获得入口变更授权后，在快捷链接的同一父目录创建唯一临时软链，替换前重新核对旧目标，使用同目录原子更名。保留旧目标。任何第三方改动都应中止，而不是覆盖。
4. 从新的 CLI 进程验收。若失败且入口仍指向本次目标，仅切回上次记录的链接；不动运行数据和系统注册。

```bash
command -v dsh-web-cli
dsh-web-cli --version
dsh-web-cli status --json --stable-for 15s
dsh-web-cli doctor --json
```

首版升级后 CLI 返回 `0.1.0 b0ee54b`，监听及两个 PID 不变。这只证明新客户端可以控制原实例。**监管进程没有被热替换**，需在下一次获准的正常重启后，另验新监管者的程序路径、运行代和可用性。

## 7. 经验教训

| 观察到的反例 | 纠正与下次检查 |
|---|---|
| 旧版打开已升级工作区，能登录、首页 200，却出现存储错误 | 分别验进程、认证、工作区关联与会话；引入非空夹具。旧程序能启动不表示数据能回退 |
| 首次真实切换登录成功，约 5 秒后复检失败，只留退出码 | 当时未记录精确失败原因，不能追认根因。保留状态、原因码、同代身份和探测耗时，不保存认证材料 |
| 第一次撤回时旧 Host 曾恢复监听，稍后不再监听 | “启动成功”不是回退完成。独立会话恢复后重新核实监听者和唯一写入者，再次尝试前重做冷备 |
| 第二次同一 Host 在采样第 8.4 秒和第 14.6 秒出现 `auth_unavailable`，第 16.7 秒恢复 | 这些是离散样本，不是精确故障起止点，也未定位具体插件。`--stable-for` 在短暂认证不可用时重新计时；运行代变化、布局冲突或存储异常不得靠重试掩盖 |
| 本机测试通过，首轮 macOS Intel CI 的恢复用例却要求兼容 Node | 用空 PATH 复现，指定测试二进制作为夹具 Node。不要安装更多全局依赖、跳过失败测试或放宽产品版本要求 |
| 历史启动器、镜像来源和遗留工具 PID 与标准模板不同 | 只扩展有证据的严格格式；核实工具 PID 已退出，未知记录继续拒绝。不要执行不可信 launcher |
| 构建成功却不能按清单直接校验，或 SHA 仍是旧基线 | 固定输出目录，使用归档而非仅裸二进制，按最终提交重建；比对附件名单和内容，不凭上传成功判定交付 |
| 更新 CLI 后，存量监管者与 Host 仍是原 PID | 区分磁盘版本、当前命令、运行进程和业务结果。CLI 无中断更新不是 Host 已升级 |

## 8. 常见问题（FAQ）

**一次 401 或一次超时可以决定是否回退吗？** 不能。前者只说明未认证请求遇到登录保护，后者可能是短时不可用。首版连续窗口可设 `1s` 至 `5m`，最多额外等待 45 秒；调用方还需给进程调度留余量。连续就绪也不代替业务验证。

**数据含 SQLite 或自定义插件怎么办？** 不要放宽普通快照保护。可识别、已停写的外部旧实例才考虑同版本交接。冷副本比对不是在线一致性备份；无法证明一致性时只做盘点，交由实际存储维护者评估。

**首版还有哪些未完成事项？** 真实 launchd、systemd 登录自启及注销，受保护发布环境的审批拒绝与草稿工作流，签名及公证，Windows 完整安装与控制台退出、WSL2、原生 amd64 Linux 真包验收，以及真实业务 API、每个插件、会话、任务和模型账单均不能由本次测试推定。旧版本和冷备清理需另行批准。

## 9. 参考资料

- 现场操作：[维护手册](maintenance.md)、[旧实例识别](reusing-existing-home.md)、[安全边界](security.md)、[历史开发快照验证](validation.md)。
- 实现与测试：[旧启动器解析](../internal/legacy/launcher.go)、[接管和撤回](../internal/manager/adopt.go)、[冷副本校验](../internal/snapshot/offline.go)、[连续检查](../internal/manager/stability.go)、[真实包测试](../tests/preview_test.go)。
- 发布与复核：[贡献指南](../CONTRIBUTING.md)、[Go 工作流](../.github/workflows/go.yml)、[草稿工作流](../.github/workflows/release.yml)、[主线通过记录](https://github.com/shkey/dsh-web-cli/actions/runs/52683406494)、[标签通过记录](https://github.com/shkey/dsh-web-cli/actions/runs/52684625859)。
- 上游与工具：[DSH 工作区身份变更](https://github.com/deepseek-ai/deepseek-harness/blob/dsh-v0.4.0-rc.1/docs/upgrade-guide/v0.4.0-alpha.1/workspace-identity-by-id/guide.zh.md)、[Node 官方发行目录](https://nodejs.org/dist/)、[Go 子进程管理](https://pkg.go.dev/os/exec)、[GoReleaser 快照](https://goreleaser.com/customization/snapshots/)。
