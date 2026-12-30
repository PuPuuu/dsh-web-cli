# 设计与验证范围

2026-12-30 · Go 版 · [操作手册](go-preview.md) · [旧版边界](reusing-existing-home.md) · [验收证据](validation.md)

## 管理器负责什么

官方 `@deepseek-ai/dsh` 提供 Web UI、工作区、模型与插件。管理器负责在独立目录安装、校验入口、监管 Host、提供本地控制与诊断。没有第二个全局守护程序。每个活跃实例有一个 Go 监管者和一个 Node Host，浏览器、插件及子进程另计。可用显式测量模式交替采样首次 401 延迟和进程 RSS；不承诺内存或启动时间收益。

| 代码 | 契约 |
|---|---|
| `cmd/dsh-web-cli` | 参数验证、退出码、面向人的输出与 JSON 输出分开 |
| `internal/instance` | 规范化绝对路径、拒绝配置漂移，私有目录内以同卷硬链接创建不可覆盖的 JSON 文件 |
| `internal/dsh` | Node 范围、允许版本、registry 标签、包入口与 workspace、schedule 默认 JSON 格式 |
| `internal/manager` | 新装预检、独占租约、监管子进程、控制 socket、事件和登录入口 |
| `internal/legacy`、`internal/snapshot` | 只读识别旧版、复制和复核停机目录；清单或实例描述最后写入 |
| `internal/service` | 生成及验证用户单元，核对管理器路径、摘要及注册内容 |
| `packaging/goreleaser.local.yaml` | 无 CGO 的本地四目标快照，含许可和归属，不上传 |

## 官方数据根与兼容性（v0.2.0）

- 管理根保存程序和监管状态，数据根由 `DSH_HOME` 传给 Host。默认数据及端口对照官方 `@deepseek-ai/dsh-home-paths`、`dsh-base`、`dsh-web-app` 的已验包：`~/.dsh`、`sessions`、`storages`、`127.0.0.1:3080`。`work` 是进程工作目录，不是数据根，也不是用户项目工作区。
- 新装仍保留固定 DSH 版本、私有运行目录、`--no-open` 和手动获取登录链接。已安装实例的描述优先于 `DSH_HOME`；显式管理器参数冲突时不静默切换。
- schema 1 为新装或旁路副本，schema 2 保留 Bash 接管语义，schema 3 为已有官方数据交接。后两者均不得普通升级。官方目录交接在安装前后校验冷副本，最后独占发布归属，不推断原版本、自动启动或合并历史。详见[已有目录说明](reusing-existing-home.md)。

## 状态与失败约定

- 新装校验空目录、端口、Node 和 npm。候选位于管理根所在文件系统，核对包名、版本、入口和实际版本输出后移入 `runtime`。写入数据归属及 `instance.json`。整个安装不是跨目录事务；中断时可能留下部分文件，禁止自动覆盖或接管。
- `start` 分离启动同一二进制的 `run`，工作目录固定为私有 `work`。`run` 独占数据根的 `.dsh-web-cli-active` 后检查已知存储格式，直接启动 Node。运行身份保存在 `run/go.json`。启动握手不带 token。
- 私有短路径 Unix socket 核对随机运行 ID、Host PID、监管 PID 和完整配置。Unix 监管者只对直接持有的进程发送 TERM。Windows 原型使用独立控制台进程组。停止等待原记录释放；父进程异常时残留状态会阻止接管，不自动修复。没有操作系统级监听者归属或进程出生时间探针。
- `web_ready` 需要本轮输出匹配本机地址和端口，且未认证请求返回 401。已知存储异常、认证探测失败、布局或 runtime 变化可导致降级。`ready` 为 `null`，不依据首页、登录成功或无报错误判业务健康。
- `check` 对固定列表中的版本区分较新、较旧和相等，对未知版本不判断升级方向。允许新装不代表允许数据迁移。0.3 拒绝已知 v3 工作区或任务；此检查不覆盖 SQLite、所有事件、插件及自定义后端。

## 验证矩阵

| 目标 | 已有证据 | 仍未验证 |
|---|---|---|
| macOS arm64 | 真实 DSH `0.3.0-rc.5` 和 `0.4.0-rc.2` 在新目录安装、认证、HTML、重启换链接、停止；`0.4.0-rc.1` 曾用预置包运行 | 真实系统注册、模型生成、完整业务健康 |
| macOS amd64 | 归档转译执行版本入口，Intel CI 离线与竞态检查通过 | Intel 硬件上的真实 DSH 登录与启停 |
| Linux arm64 | 非特权断网容器，官方 Node 24.24.0、npm 缓存安装 0.3.0-rc.5，认证、重启与停止 | 真实 systemd 登录 |
| Linux amd64 | arm64 宿主上转译运行同组真实 DSH 验收 | 原生 amd64 硬件与真实 systemd 登录 |
| Windows | amd64 和 arm64 PE 构建及静态检查；首版 Windows 原型 CI 任务通过，覆盖目录 ACL 测试与版本入口 | 真实 npm 安装、控制台退出、登录及两架构全链路；WSL2 单独待验 |

## 维护一致性

默认 web 的旧版路径只做静态识别。旧脚本和外部 DSH 不遵守 Go 锁，故必须先停写并确认不会重拉。Go 实例在维护时独占归属与运行锁。备份和恢复均复核复制流及源、目标摘要，目标不能已有内容。`manifest.json` 或 `instance.json` 最后创建，未完成的目录不能直接使用。升级在新根安装更高版本，先以无用户数据的候选验证登录入口，再复制停机数据。任何中断均不自动切换原实例。`operation.json` 不是断点续传日志。

## 常见问题与参考

**能替换原 Bash 程序吗？** 不能直接覆盖。用[维护手册](maintenance.md)中的只读扫描和同版本复制流程；系统自启需要单独登记。已有启动器仍需要原源码路径。不要把旧脚本的参数套在 Go 入口上。

[构建和验收步骤](../CONTRIBUTING.md) · [安全边界](security.md) · [Go 子进程](https://pkg.go.dev/os/exec) · [官方 DSH](https://github.com/deepseek-ai/deepseek-harness)
