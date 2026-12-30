# 参与开发

2026-12-30 · Go 预览版与旧 Bash 版 · [协作约定](AGENTS.md) · [设计](docs/design.md)

先给出最小复现、平台、版本、预期结果和脱敏的实际结果。优先添加失败测试，再修根因。不要使用个人数据、真实账户、系统自启或默认端口。不要提交本机路径、登录链接、会话、环境文件或构建产物。贡献按 [MIT](LICENSE) 许可，上游归属见 [NOTICE](NOTICE)。

## Go 本地检查

在仓库根目录使用 Go 1.25+，竞态检查另需支持的平台和本机 C 工具链。格式检查预期无输出，模块列表应只有本项目。默认测试模拟 Host，真实安装测试会跳过。

```bash
gofmt -l cmd internal tests
go list -m all
go vet ./...
go test -count=3 -timeout 90s ./...
go test -race -count=1 -timeout 90s ./...
git diff --check
```

生命周期改动至少覆盖错误身份、并发启动、启动取消、监管者异常退出、陌生监听者、日志和端口释放。变更存储保护时需含非空工作区、任务、损坏格式与降级反例。不得使用用户数据库作夹具。

## GoReleaser 本地快照

实测 GoReleaser 2.16.0。使用干净的 Git 检出和空的输出位置。已有 `dist/` 时另选干净工作树，不自动清理旧文件。快照名引用当前提交，不能标识未提交改动。下列配置关闭 Release，不签名、不上传。

```bash
goreleaser check -f packaging/goreleaser.local.yaml
test ! -e dist && goreleaser release --snapshot --skip=publish -f packaging/goreleaser.local.yaml
(cd dist && shasum -a 256 -c checksums.txt)
```

Linux 没有 shasum 时可改用：

```bash
(cd dist && sha256sum -c checksums.txt)
```

预期生成 Darwin、Linux 各 arm64 和 amd64 共四个归档。逐个检查架构及文件清单，仅允许 `dsh-web-cli`、`LICENSE` 和 `NOTICE`。不要把编译结果等同于运行验证。

## 真实安装验收（显式开启）

解包可信的本机归档到新的空目录。以下命令在源码根目录运行，替换二进制绝对路径。需要 npm 和兼容 Node；未指定缓存时会访问 npm。测试使用独立临时 HOME 和端口，检查安装、身份、Cookie、HTML、重启、凭据轮换及端口释放，不请求模型。

```bash
DSH_TEST_BINARY=/absolute/path/to/dsh-web-cli \
  go test -run '^TestPreview$' -count=1 -v -timeout 15m ./tests
```

`DSH_TEST_VERSION` 可指定允许的精确版本；`DSH_TEST_NPM_CACHE` 指向专用缓存并强制 npm 离线。缺包时先核对缓存来源，不要转用私人 npm 配置。报告必须区分在线首装、缓存安装、预置包运行与迁移测试。

## 扩展验收与发布约束

- `DSH_TEST_PRIVATE_NODE` 指向可信私有 Node 绝对路径，验收进程不再通过系统 PATH 查找 Node。`DSH_TEST_UPGRADE=0.4.0-rc.2` 从默认 0.3 源对合成非空工作区验收备份、旁路升级和恢复。需准备两版 npm 缓存和额外复制空间。
- `DSH_TEST_METRICS=1` 需要 Unix 的 `ps`，交替运行直接 Node 和监管启动各三次。计时到首次未认证 401，采样各 PID 的 RSS，不计 npm、浏览器、模型调用或独占物理内存。样本量不足以推断普遍提速。
- `go.yml` 在 push 和 PR 运行 Go 检查、Windows 原型检查与四平台快照，Linux 真包验收只在主线手动选中或仓库变量 `DSH_INTEGRATION=true` 的主线推送时运行。可使用 actionlint 和 GoReleaser 验证配置。

```bash
actionlint .github/workflows/go.yml .github/workflows/release.yml
goreleaser check packaging/goreleaser.local.yaml packaging/goreleaser.release.yaml
```

- `release.yml` 只允许从 main 手动指定已存在的 `vX.Y.Z` 标签，复核主线祖先、标签对象和 CI，经过独立审批后仅创建草稿。启用前须由仓库管理员保护 main 和标签，配置 `release` 环境、限制 main、设置必需审核者并禁止自审和管理员绕过。环境、访问权限或审批记录不满足时应停止，不绕过。未在真实仓库触发过此流程。
- 不向日常测试提供发布密钥，不直接在本机运行发布配置。公开发布、签名和公证另行审核。旧脚本的服务和 Go 服务不共享注册。

## 旧版回归

需要 Bash、Python 3.9+、curl、lsof。旧版 `tests.yml` 不替代新增 `go.yml` 检查。逐文件检查语法，不要把多个文件作为同一次解析的参数。

```bash
for f in bin/dsh-web-cli lib/*.sh scripts/*.sh tests/*.sh; do
  bash -n "$f" || exit 1
done
env -i HOME="$HOME" PATH="$PATH" bash tests/test.sh
shellcheck -S warning bin/dsh-web-cli scripts/*.sh lib/*.sh
```

## 常见问题与参考

- 编辑器找不到内部包时，先确认打开的是含 `go.mod` 的工作树，运行 `go env GOMOD`，不要为了消除提示修改全局工作区。
- 提交兼容性结果时标明实际入口、操作系统、CPU、Node 和 DSH 版本、测试层次及未通过部分。敏感问题遵循[安全报告说明](.github/SECURITY.md)。
- [Go 测试](https://pkg.go.dev/testing) · [GoReleaser 快照](https://goreleaser.com/customization/snapshots/) · [官方 DSH](https://github.com/deepseek-ai/deepseek-harness)
