# 脚本和 AI Agent 调用指南

v0.1.0 · JSON 契约 1 · [操作手册](go-preview.md) · [维护手册](maintenance.md)

## 从只读命令开始

用可信二进制的绝对路径和参数数组启动进程，不经 Shell 拼接来自模型的参数。只选择用户已经确认的 `DSH_WEB_HOME`。不要扫描其他用户目录，也不要给 Agent 传入完整的登录环境、浏览器 Cookie 或模型密钥。

```bash
dsh-web-cli help --json
dsh-web-cli help status --json
dsh-web-cli status --json
dsh-web-cli doctor --json
```

`help --json` 不读取实例。`data.groups[].commands[]` 包含 `name`、`summary`、`usage`、`effect`、`json` 和可选 `hint`。这些信息描述二进制的命令集，不表示当前实例、版本或平台一定允许执行。不要将帮助文本作为授权。

| `effect` | 建议的调用策略 |
|---|---|
| `read` | 只查询。`doctor` 会执行 Node 版本探测，新装预检会短暂测试绑定端口。非 stable 的 `check` 访问 registry |
| `write` | 会安装或改变进程状态。必须事先取得用户对目标及影响的明确授权 |
| `plan_apply` | 优先 `--dry-run`。实际操作必须另行确认后传 `--apply`，两者不能混用或重复 |
| `mixed` | `service status` 只读，`service install` 和 `service remove` 涉及用户级服务变更 |
| `credential` | `url` 只供用户本人操作，`--raw` 也包含凭据，不能交给 Agent |
| `foreground` | `run` 持续监管 Host，不是一次性查询 |

只允许显式白名单中的命令。不要自动运行 `install`、`start`、`stop`、`restart`、`recover` 或任何 `--apply`。不要把启动超时当作未启动再试一次。先查询状态，不能确认则交给用户。

## 输出和退出码

在命令末尾加 `--json`，也可放在命令名前。`url` 和 `run` 不支持该格式。正常情况下 stdout 只有一行 JSON，不含颜色码、进度、原始错误或上游输出。不要解析人类提示。操作系统中断、进程异常或输出管道失效时可能没有完整 JSON；这种情况是未知状态。

- 公共字段：`schema_version`、`command`、`ok`、`exit_code`。失败时读取 `error.code`，`error.message` 仅用于展示。
- `status` 保留原顶层字段，包括 `running`、`pid`、`port`、`installed_version`、`running_version`、`state`、`reason_codes`、`supervisor`、`web_ready` 和 `ready`。参数错误、配置无效时可能没有状态字段，不能默认当成已停机。
- 其他命令的结果在 `data`。`doctor` 提供 `mode`、`installed`、`state` 和 `issues`；`check` 提供目标和已知版本间的比较，`target_newer` 不是升级许可。`profile` 会返回本机路径，分享前必须脱敏。
- `ok` 表示该命令是否成功，不代表所有业务功能正常。`doctor` 可以在已停止实例上通过。`status` 只有 `web_ready` 时退出 0。`ready: null` 表示工作区和会话未独立验收。
- `0` 成功，`1` 未就绪或运行失败，`2` 用法错误。即使退出非零也先尝试解析 JSON。未知字段可忽略，未知契约版本、未知错误码或输出与进程退出码不一致时停止自动化。

未启动示例（字段节选）：

```json
{"schema_version":1,"command":"status","ok":false,"exit_code":1,"state":"stopped","running":false,"ready":null,"error":{"code":"not_ready","message":"实例尚未就绪，请检查 state 和 reason_codes。"}}
```

| 错误码 | 调用方如何处理 |
|---|---|
| `invalid_usage`、`unsupported_output`、`unsupported` | 查命令能力和参数，不自动降级为敏感文本输出 |
| `invalid_config`、`not_installed`、`already_installed` | 核对目标和环境，不覆盖安装 |
| `not_ready`、`status_failed` | 核对 `state`、`reason_codes`；身份冲突不操作进程 |
| `diagnostics_failed`、`check_failed` | 检查 `data.issues` 或通道配置，不按健康或已是最新处理 |
| `cancelled`、`timeout`、`operation_failed` | 保留现场，先核实实际状态；禁止盲目重试写操作 |

## 最小只读示例

以下 Python 仅是调用方示例，不是管理器运行依赖。示例不会获取登录链接、安装或重启服务。`--stable-for 15s` 适合带插件实例，给进程超时预留额外 45 秒及调度余量。

```python
import json
import subprocess

p = subprocess.run(
    ["dsh-web-cli", "status", "--json", "--stable-for", "15s"],
    capture_output=True, text=True, timeout=75, check=False,
)
try:
    result = json.loads(p.stdout)
except ValueError:
    raise SystemExit("invalid response; do not retry writes")
if (not isinstance(result, dict) or result.get("schema_version") != 1
        or result.get("command") != "status" or result.get("exit_code") != p.returncode):
    raise SystemExit("unverified response")
if p.returncode == 0 and result.get("ok") is True and result.get("state") == "web_ready":
    print("web_ready")
else:
    print(result.get("error", {}).get("code", "unknown"))
    raise SystemExit(1)
```

## 常见问题与参考

**连续检查失败就要重启吗？** 不要。已观察到同一 Host 在初始化期间短暂超时后自行恢复。连续检查只重试启动中或单独的认证暂不可用；运行代变化、数据错误等仍阻断。参阅[安全边界](security.md)和[验收记录](validation.md)。
