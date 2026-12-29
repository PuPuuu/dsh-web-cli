# 设计与验证范围

2026-12-29 · Go 手动预览版 · [操作手册](go-preview.md) · [旧版边界](reusing-existing-home.md)

## 管理器负责什么

官方 `@deepseek-ai/dsh` 提供 Web UI、工作区、模型与插件。管理器负责在独立目录安装、校验入口、监管 Host、提供本地控制与诊断。没有第二个全局守护程序。每个活跃实例有一个 Go 监管者和一个 Node Host，浏览器、插件及子进程另计。未完成同口径资源测量，不承诺内存或启动时间收益。

| 代码 | 契约 |
|---|---|
| `cmd/dsh-web-cli` | 参数验证、退出码、面向人的输出与 JSON 输出分开 |
| `internal/instance` | 规范化绝对路径、拒绝配置漂移，私有目录内以同卷硬链接创建不可覆盖的 JSON 文件 |
| `internal/dsh` | Node 范围、允许版本、registry 标签、包入口与 workspace、schedule 默认 JSON 格式 |
| `internal/manager` | 新装预检、独占租约、监管子进程、控制 socket、事件和登录入口 |
| `packaging/goreleaser.local.yaml` | 无 CGO 的本地四目标快照，含许可和归属，不上传 |

## 状态与失败约定

- 新装校验空目录、端口、Node 和 npm。候选位于管理根所在文件系统，核对包名、版本、入口和实际版本输出后移入 `runtime`。写入数据归属及 `instance.json`。整个安装不是跨目录事务；中断时可能留下部分文件，禁止自动覆盖或接管。
- `start` 分离启动同一二进制的 `run`，工作目录固定为私有 `work`。`run` 独占数据根的 `.dsh-web-cli-active` 后检查已知存储格式，直接启动 Node。运行身份保存在 `run/go.json`。启动握手不带 token。
- 私有短路径 Unix socket 核对随机运行 ID、Host PID、监管 PID 和完整配置。监管者只对直接持有的进程发送 TERM。停止等待原记录释放；父进程异常时残留状态会阻止接管，不自动修复。没有操作系统级监听者归属或进程出生时间探针。
- `web_ready` 需要本轮输出匹配本机地址和端口，且未认证请求返回 401。已知存储异常、认证探测失败、布局或 runtime 变化可导致降级。`ready` 为 `null`，不依据首页、登录成功或无报错误判业务健康。
- `check` 对固定列表中的版本区分较新、较旧和相等，对未知版本不判断升级方向。允许新装不代表允许数据迁移。0.3 拒绝已知 v3 工作区或任务；此检查不覆盖 SQLite、所有事件、插件及自定义后端。

## 验证矩阵

| 目标 | 已有证据 | 仍未验证 |
|---|---|---|
| macOS arm64 | 真实 DSH `0.3.0-rc.5` 和 `0.4.0-rc.2` 在新目录安装、认证、HTML、重启换链接、停止；`0.4.0-rc.1` 曾用预置包运行 | 跨版本恢复、模型生成、完整业务健康 |
| macOS amd64 | 交叉构建，转译执行版本入口 | Intel 硬件与真实 DSH |
| Linux arm64 | 非特权、断网、只读容器运行模拟 Host 的 CLI 测试 | 实际 npm 安装和官方 Host |
| Linux amd64 | arm64 宿主上转译运行同组 CLI 测试 | 原生 amd64 机器与官方 Host |
| WSL2、原生 Windows | 未声明支持 | 进程、控制通道和服务适配 |

## 常见问题与参考

**能替换原 Bash 程序吗？** 暂不能。手动预览不提供旧数据接管、升级、自动恢复或系统自启。已有启动器仍需要原源码路径。不要把旧脚本的参数套在 Go 入口上。

[构建和验收步骤](../CONTRIBUTING.md) · [安全边界](security.md) · [Go 子进程](https://pkg.go.dev/os/exec) · [官方 DSH](https://github.com/deepseek-ai/deepseek-harness)
