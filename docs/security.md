# 安全、隐私与已知限制

## 安装与数据边界

- 默认的管理器根为 `~/.local/share/dsh-web-cli`，其中 DSH 数据默认在 `$DSH_WEB_HOME/dsh-home`。不要将管理器根 `DSH_WEB_HOME` 指向 `~/.dsh`；如需显式复用旧 DSH 数据目录，可单独设置 `DSH_WEB_DSH_HOME`，并先停止会写该目录的其他实例。`DSH_HOME` 由包装器统一导出，单独在 shell 设置它不会切换本实例；请使用 `DSH_WEB_DSH_HOME`。显式数据目录缺失所选 profile 时，启动/安装会拒绝，避免误用错误 profile。会话、个人设置、profile 与模型凭据由 DSH 自身在该数据目录管理，接管后应像桌面数据一样保护；不要与桌面客户端或其他实例并发写入同一家目录。
- 安装脚本不把 `~/.dsh/settings.yaml`、`.credentials.yaml`、历史会话或个人插件带到其他人的电脑。
- 安装器只用本地 npm prefix 和官方 `@deepseek-ai/dsh` 包；不执行用户提供的任意脚本。npm 包仍包含上游代码，安装后运行它等于信任上游；请固定版本、复核发布来源再升级。
- 安装默认不注册系统服务。显式 `--no-autostart` 禁止写入 LaunchAgents/systemd units；同一名称但非本项目提供的服务文件不会被覆盖。

## Web 暴露与认证

- **仅本机 HTTP。** 默认服务绑定 `127.0.0.1`；不要把端口开到公网或发布带 token URL。需要远程访问时请另做安全设计，建议 SSH port forwarding 等阻止公网暴露的方式；本项目未验证远程访问。
- 上游 CLI 打印的 URL 带有访问 token。仅当用户是令牌持有者时才可调用 UI。不要把 URL、日志、截图、浏览器 cookie 或 `.credentials.yaml` 发给别人或提交进 issue。
- 每次重启令牌改变。浏览器 cookie 的生命周期与复用取决于上游认证；不要承诺跨清理/重启始终有效。
- 浏览器页面为官方 DSH Web UI。该前端可提供的交互、浏览器权限和插件功能以当前上游版本为准；本项目的 CLI wrapper 不增加浏览器安全沙箱。

## 进程操作

- `stop`/`restart` 仅接受与运行状态记录匹配的 PID、profile、入口、端口监听者和 DSH 鉴权响应。可能拒绝清理脏 PID 文件；这是有意保守，避免误杀别的 DSH 进程。
- 强制 kill 不自动使用。升级前需停止。若某个进程不响应 TERM，输出诊断并留给操作者，不用 `pkill -f`、模糊 pid 或名称匹配替代。
- 不把系统桌面 App 当作运行时。`/usr/local/bin/dsh` 仍是原桌面软链；本项目内命令不依赖该全局命令，也不修改它。请检查使用的 shell shim。

## 上游版本与插件

- 此仓库不实现模型代理、不提供 API Key。浏览器里使用你的 provider 凭据；数据发往 provider 沿上游 DSH 的请求路径。不要把 `DSH_WEB_HOME`、日志和会话公开上传。
- 不保证 DSH 每个新版本与所有社区插件兼容。升级可能先改变框架接口；本项目对自定义 profile 采用显式升级/兼容审计，而不是自动迁移。
- 默认仅 `@deepseek-ai/dsh-base` 与 `@deepseek-ai/dsh-web-app` 的官方 web profile；不带个人插件、MCP、命令历史、记忆或聊天记录。
- `DSH_WEB_AUTOUPDATE=1` 是 opt-in，且仍遵循 stable pin 与 compatible-major 的约束；不要将 `latest` 当作经过验证的稳定版。排查问题先 `check` 和 `upgrade --dry-run`。

## 已知缺口

- Windows 原生、没有 user systemd 的容器/default systemd 停用的 Linux、共享主机权限和异常磁盘权限未覆盖。
- 没有内存占用 SLA；插件加载可能提高 Host 占用。用户体验依赖浏览器 tab 和 provider 网络。
- 不能模拟 Electron 桌面独有 UI 与所有原生权限；这是浏览器模式的固有限制。
- 本发布默认没有公开托管；不要把任何非官方链接当官方安装包。出现真实安全问题请通过 [SECURITY](../.github/SECURITY.md) 私下报告，不要贴真实 token 或会话日志。
