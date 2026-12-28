# Contributing

欢迎提交可复现的 issue 或小范围 PR。这个仓库只维护轻量的 DSH CLI 包装与运维；不在此实现另一个上游 UI、模型服务或个人插件收藏。

## 改变规则

1. 先写可复现用例：期望行为、平台、DSH 版本、Node 版本、命令和输出。不要用真实 API key 或会话内容。
2. 改动限制在项目自身，明确 `DSH_WEB_HOME` 与 `DSH_WEB_DSH_HOME` 的边界；测试使用临时目录和单独端口，可以在一次性 `HOME` 下模拟已有的 `~/.dsh`（以及非默认 profile），但禁止默认访问真实 `HOME/.dsh`、真全局服务或任何在线账户。
3. 启动/停止改动必须证明「未验证的进程不会被 kill」。带 URL/token 的日志视为敏感信息。
4. 升级/回滚改动必须保留旧安装作为回退，拒绝未确认的第三方 profile；不能通过缺少兼容性检查的隐式升级。
5. 文档、help 与脚本行为同步。语言默认中文；英文入口保持可用。

## 验证

```bash
bash -n bin/dsh-web-cli scripts/*.sh lib/*.sh tests/test.sh
bash tests/test.sh
```

有 shellcheck 的机器可跑：

```bash
shellcheck -S warning bin/dsh-web-cli scripts/*.sh lib/*.sh
```

没有真实服务验证的改动必须明确「未验证」，不能用 dry-run 结果冒充真实 end-to-end。涉及 Linux systemd 或 Windows/WSL2 的改变，请给出环境版本和脱敏日志。

## 许可

贡献按仓库的 MIT License 许可；上游 DSH 和第三方插图/商标不因此改变版本或归属。请不要复制个人凭据或工作站专属路径（`/Users/<name>`）。
