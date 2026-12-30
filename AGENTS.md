# dsh-web-cli 仓库协作约定

适用于本仓库 · Go 版与旧 Bash 入口并存 · 2026-12-30

## 先分清任务

- **用户要安装或巡检**：从 [Agent 快速安装](docs/automation.md#agent-快速安装)或[只读查询](docs/automation.md#只读查询)开始，不需要先读源码或发布流程。确认目标后再操作。`status` 显示 `stopped` 不等于未安装；用 `doctor --json` 区分 `fresh`、`isolated` 和 `adopted`。仅由用户本人获取登录链接。
- **用户要跟进 DSH 版本**：先[查询版本](docs/go-preview.md#跟进官方版本)。查到版本不等于获准升级；外部数据接管实例不走普通升级流程。
- **开发和测试**：遵循下文的仓库约定，不在用户实例上验证修改。

## 范围与入口

- 先读 [README](README.md)、[用户操作手册](docs/go-preview.md) 和 [安全边界](docs/security.md)。只管理官方 npm 包的本机实例，不复制上游 UI、模型逻辑或用户配置。
- Go 入口在 `cmd/dsh-web-cli`。`internal/instance` 负责配置与目录，`internal/dsh` 负责官方包、入口、版本和存储格式，`internal/manager` 负责安装、监管、控制和事件。Go 1.25+，标准库优先，不把 Shell 命令拼接搬进 Go。
- `bin/`、`lib/`、`scripts/` 是旧实现。勿改变原用户目录、默认 profile、启动器和服务。旧版只做必要的数据保护与兼容修复。Go 版不应回退到旧脚本。

v0.2.0 新装对齐官方数据根（显式 `DSH_WEB_DSH_HOME` 覆盖 `DSH_HOME`，否则 `~/.dsh`）和 Web 端口 3080。已有实例仍以保存的配置为准。`existing_home` 不允许重试或换空目录；`adopt` 需要操作者核实版本、停写和冷备。测试同时隔离 HOME、DSH_HOME、DSH_WEB_HOME 和 DSH_WEB_DSH_HOME，不能只换管理根。

## 不可破坏的行为

1. 只在一次性 HOME、全新私有目录和空闲端口测试。不要读取真实账户、复用桌面数据、启用系统服务或向真实模型发请求。不要把登录链接、环境变量全集、原始日志或会话写进测试输出、提交或 Issue。
2. 不根据 PID 文件、进程名、端口或 HTTP 响应杀进程。监管者核对本轮请求后只通知自己持有的子进程。身份不明保留现场；不能自动清理租约。
3. 保持配置读取无副作用。预检与实际执行共用判断；持有租约后复检存储。禁止静默降级、覆盖已有实例或手工编造数据归属。新增 DSH 版本要验证实际包和隔离登录；改变默认 pin 需要独立兼容与恢复证据。
4. 保留脚本依赖的 JSON 字段、退出码和显式 `url --raw`。认证入口不是业务探针；未知值保留 `null`。行为变化同步帮助、中英文入口、手册和更新记录。

## CLI 契约

- 命令发现以 `cmd/dsh-web-cli/help.go` 和 `help --json` 为准。同步更新[自动化契约](docs/automation.md)，保持子命令帮助无副作用。
- 有 `--json` 时只写一个完整对象，保留 `status` 顶层字段与退出码，错误不得包含原始日志、环境和登录链接。`url` 与 `run` 不开放 JSON；不要把 `url --raw` 当作 Agent 输入。
- 自动化优先只读；`--dry-run` 不授予 `--apply` 权限。状态未知、版本不符或进程超时均不得盲目重试写入。

## 维护和平台

- `internal/legacy` 只解析已知 launcher，禁止执行。`internal/snapshot` 负责目录摘要与复制。维护必须保留源、独占新目标、最后发布描述；不隐式启动副本、不回灌、不根据进程记录强杀。`recover` 只隔离可证明失效的记录。
- 服务适配在 `internal/service`。默认测试只能使用临时 HOME 与 mock 命令。Windows 文件、锁和控制台调用独立在平台文件中，交叉编译不算原生验收。
- 私有 Node 只从经核验的官方归档导入。不要把运行包、签名密钥或用户快照放进 Git。工作流草稿和本地快照配置应保持构建矩阵一致，禁止自动公开发布。

## 验证与交付

```bash
gofmt -l cmd internal tests
go vet ./...
go test -count=1 ./...
go test -race -count=1 ./...
git diff --check
```

改动旧版时另跑逐文件语法检查和隔离 Shell 测试。详细命令、真实发行包验收和 GoReleaser 见 [CONTRIBUTING](CONTRIBUTING.md)。默认只生成本地快照，不覆盖现有 `dist/`，不提交制品。报告实测系统、架构、上游版本及未验证范围，区分模拟 Host、原生运行、转译和交叉编译。
