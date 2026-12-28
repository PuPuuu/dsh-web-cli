# 复用已有 DSH 家目录（例如 `~/.dsh`）

默认安装是隔离的：管理器在 `~/.local/share/dsh-web-cli`，DSH 数据在 `~/.local/share/dsh-web-cli/dsh-home`，不会读写 `~/.dsh`。如果你已经有一套 DSH 家目录（旧 CLI/桌面数据、会话和插件），可以在**不把管理器根指向 `~/.dsh`** 的前提下，把本项目的 DSH 数据目录显式指向它。管理器自己的 runtime、日志、状态与回滚副本仍留在 `DSH_WEB_HOME`。

## 先理解三个目录

| 变量 / 目录 | 作用 | 本机沿用 `~/.dsh` 的示例 |
|---|---|---|
| `DSH_WEB_HOME` | `dsh-web-cli` 管理器根：私有官方 runtime、`logs/`、`run/`、生成的命令；必须与数据目录分开 | `~/.local/share/dsh-web-cli` |
| `DSH_WEB_DSH_HOME` | DSH 实际使用的数据家目录：会话、storages、插件 profile、模型记忆、凭据等 | `~/.dsh` |
| `DSH_WEB_PROFILE` | 在数据家目录的 `profiles/` 下选择哪个 profile；默认 `web`，**不会**自动识别已有的 `dsh-cli` / `desktop` | 已有 `dsh-cli` 等 |

`DSH_HOME` 是包装器内部导出给官方 DSH 的变量，通常不需要手动设置；只在 shell 里 `export DSH_HOME=...` **不会**切换本项目的数据目录，`DSH_WEB_HOME/dsh-home` 的默认值也不会因为 `DSH_HOME` 改变。

## 一、先停下来、查清楚、做备份

1. **只保留一个写入者**：停止旧 `dsh-cli`、桌面客户端或另一个 `dsh-web-cli` 实例；不要让两个实例同时写同一 `~/.dsh` 或同一会话/数据库。可以用 `dsh-web-cli stop` 停止本管理器实例（只能停止通过它身份核验的进程）。
2. **确认数据目录和 profile 名称**：先备份重要会话、`settings`/`storages`、凭据与你依赖的插件数据（停止写入后备份最稳妥）。再查看：
   - `~/.dsh/profiles/` 下已有的 profile 目录；`desktop` 不受支持，不要选。
   - profile 形式正常时至少有 `profiles/<名字>/package.json`；也可以只读运行 `dsh-web-cli doctor` 查看本管理器当前解析的目录和 profile 状态。
3. **不要直接删除 `~/.dsh`，也不要盲改其中第三方记忆/IM 配置来“解决路径问题”**：插件、索引、对话历史里可能保留历史数据文本。先让实例干净重启；若插件仍把旧数据写到别处，确认该插件的配置项指向当前 `DSH_HOME` 下实际存在的资源，再只改它的配置值并重启，不要做全局文本替换。

## 二、两种用法

### A. 直接显式接管（已在用的 `dsh-web-cli`，比如本机当前布局）

若旧的 `~/.dsh` 已经是现成数据根，或已将当前活跃数据移到 `~/.dsh`，启动（或重新生成包装器后的普通命令）使用：

```bash
export DSH_WEB_HOME="$HOME/.local/share/dsh-web-cli"
export DSH_WEB_DSH_HOME="$HOME/.dsh"
export DSH_WEB_PROFILE="dsh-cli"      # 改成你已有的 profile；desktop 不支持
# 可选：非默认端口 / 固定版本
export DSH_WEB_PORT=7788
export DSH_WEB_VERSION=0.4.0-rc.1
```

这些变量需**对启动命令及其后续通过生成包装器执行的命令生效**。不要只在某个终端 `export` 之后，又通过另一个未设置这些变量的进程/自启启动实例，否则它会退回隔离 `dsh-home` 和默认 profile。安装后的实例命令和自启单元的持久化如下。

### B. 全新安装时直接指定已有家目录

先把旧的 DSH 写入者停掉，再设置目标数据目录、**已有 profile 名称**和端口后执行安装：

```bash
export DSH_WEB_DSH_HOME="$HOME/.dsh"
export DSH_WEB_PROFILE="dsh-cli"      # 旧数据中的实际 profile 名
export DSH_WEB_PORT=7788
export DSH_WEB_VERSION=0.4.0-rc.1
./bin/dsh-web-cli install --no-autostart
```

`install` 安装私有 runtime，并默认启动该实例（不注册自启）。如果只想安装自启单元：

```bash
./bin/dsh-web-cli stop  # 若刚才的 install 已启动；避免重复实例
DSH_WEB_DSH_HOME="$HOME/.dsh" DSH_WEB_PROFILE="dsh-cli" DSH_WEB_PORT=7788 DSH_WEB_VERSION=0.4.0-rc.1 \
  ./bin/dsh-web-cli install --autostart
```

自启只在显式 `--autostart` 时注册；`--autostart --auto-update` 另加每日检查。日常命令仍可用安装后的 `~/.local/share/dsh-web-cli/bin/dsh-web-cli`（或把该目录加入 `PATH`）。**不要再通过只 export 半个环境的临时命令去启动**：生成的命令会记住安装时的数据目录、profile、端口和显式版本；同名环境变量可在单条命令临时覆盖。

## 三、持久化、覆盖与自启

- `install` 生成的实例命令固定 `DSH_WEB_HOME`；对 `DSH_WEB_DSH_HOME`、`DSH_WEB_PROFILE`、`DSH_WEB_PORT` 和显式 `DSH_WEB_VERSION` 保存安装时默认值。临时覆盖时直接给同名环境变量，例如 `DSH_WEB_PORT=7790 dsh-web-cli status`。
- `install --autostart` 会把这些默认值写进 launchd（macOS）/ systemd user（Linux/WSL2）单元；重启登录后不会丢掉显式 home/profile/port。需要改安装配置：先 `stop`，再带着新的变量重新运行 `install`（或 `install --autostart` 刷新单元）。
- 只设置 `DSH_HOME` 不是本项目的开关；请用 `DSH_WEB_DSH_HOME`。`DSH_WEB_HOME` 也不能指向 `~/.dsh` 或与其重叠；管理器根与数据根必须分明。
- 数据目录已有 `profiles/` 但没有所选 profile 时，`install` / `start` 会拒绝启动并列出已有 profile；`doctor` 也会标出未找到的 profile。默认 `web` 不会替你挑 `dsh-cli`。
- `remove` 只注销本项目生成的启动单元并保留数据；`stop` 只停止通过进程身份校验的本实例。没有自动注册系统级服务。

## 四、把旧项目从隔离副本迁回 `~/.dsh`（或反向迁移）

若你曾按隔离默认安装，已有活跃数据在 `DSH_WEB_HOME/dsh-home`，现在想改用 `~/.dsh`：

1. **停止当前实例**（以及任何其他写 `~/.dsh` 的 DSH 程序）。不要把旧 `~/.dsh` 与活跃副本都留在原处当成两个正在使用的根。
2. **分别保留回滚副本**：先备份旧的 `~/.dsh`（即使它看起来很小，也可能有自动记忆/插件生成的文件；不要直接覆盖它），同时备份活跃 `DSH_WEB_HOME/dsh-home` 和生成包装器 / 自启配置。
3. 选定唯一活跃数据根。最省事且不丢近期数据的方式是：把当前活跃的 `$DSH_WEB_HOME/dsh-home` **整体移动**到 `~/.dsh`（同一磁盘上可用 `mv`），将原 `~/.dsh` 备份单独保存；不要用旧备份覆盖较新的会话。若只从全新安装接管一个本来就最新的 `~/.dsh`，则无需复制数据。
4. **检查活跃配置里的绝对路径**：一些插件/集成会保存绝对路径（自动记忆的用户记忆目录、语义模型目录、记忆工作区、IM 工作区、你配置过的工具目录等）。移动数据后只改这些**活跃配置字段**指向新位置并确认目标存在；不要批量替换会话、历史、索引或日志内容。不同插件字段名不同，不要猜；没有对应配置就让它按新 `DSH_HOME` 重新生成，重启后再确认。
5. 用上面的环境变量（或重新安装并指定 `DSH_WEB_PROFILE`、`DSH_WEB_PORT`）生成/更新包装器和（可选）自启单元；确认 `dsh-web-cli doctor` 显示管理器根、`DSH_HOME`、profile 都对。
6. 启动后验证 `dsh-web-cli status --json` 为 running、未认证的 `curl -s -o /dev/null -w '%{http_code}' http://127.0.0.1:7788/` 为 `401`（服务只在 loopback），并用新 token 登录；确认新会话、自动记忆等确实写到新数据根，而不是旧的隔离目录。
7. 把回滚副本保留到确认稳定。回滚时先停新服务、恢复旧包装器/自启配置、将数据位置还原；不要一边恢复一边让两个实例同时运行。

**迁移边界**：以上是目录整理，不是自动迁移所有第三方插件语义的魔法。插件兼容性（`engines.dsh`）和插件对版本的限制由插件自身和上游版本决定；升级/切换宿主可能跳过不兼容插件（例如某些 DSH 预发布版本），这与目录迁移无关。

## 五、常见症状与处理

| 症状 | 常见原因 | 处理 |
|---|---|---|
| 启动报 `<profile>/package.json` 未找到，并列出已有 profile | 只设置了 `DSH_WEB_DSH_HOME`，但 `DSH_WEB_PROFILE` 仍是默认 `web`，或旧 profile 叫 `dsh-cli` | 设置正确的 `DSH_WEB_PROFILE`；不要选 `desktop`；重新运行 `doctor` |
| 显式指定 `DSH_HOME` 完全没效果 | 包装器强制使用 `DSH_WEB_DSH_HOME`（缺省为管理器根下 `dsh-home`） | 用 `DSH_WEB_DSH_HOME`，不要只改 `DSH_HOME` |
| `start`/`install` 拒绝管理器根 `~/.dsh` 或互相嵌套 | 隔离校验要求管理器 runtime/日志与数据根分离 | 管理器根保留独立目录，只把 `DSH_WEB_DSH_HOME` 指向 `~/.dsh` |
| 旧目录仍在被插件写/重建 | 旧 DSH 客户端或其他实例还在运行，或插件自身缓存/硬编码了旧目录 | 停掉其他写入者；当前实例改用正确数据根后**完整重启**；只修正活跃插件配置并回读目标存在，不删数据目录 |
| 重启后网页打不开/需要重新登录 | 重启令牌会变化；cookie 行为由上游决定 | 运行 `dsh-web-cli url` 取新链接；不要把 token 贴到 issue |
| `--autostart` 注册后还是启动成别的端口/profile | 用了旧版生成单元，或运行 install 时没有带上目标环境/没有先 stop 再重装 | 升级到包含持久化修复的版本；设置目标变量，先 `stop`，再 `install --autostart`；检查 `doctor` |

更多命令与限制见 [README](../README.md)、[安全边界](security.md) 和 [设计说明](design.md)。英文说明见 [Reusing an existing DSH home](reusing-existing-home.en.md)。
