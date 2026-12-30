package main

import (
	"bufio"
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"syscall"
	"time"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/manager"
)

var version = "dev"
var commit = "unknown"
var errUsage = errors.New("用法错误，请查看 dsh-web-cli help")
var errUnhealthy = errors.New("实例未就绪")

const usage = `dsh-web-cli — Go 预览版（仅本机）
  install [--no-autostart] [--port PORT]   在空目录安装官方 DSH 并启动
  start | run | stop | restart            后台启动、前台监管、停止或重启
  status [--json] [--stable-for 15s]      即时查询或验证同一实例连续就绪
  url [--raw]                             显式获取敏感登录链接，勿分享
  logs [N]                                最近 N 条管理事件，不含原始日志
  profile | version | check | doctor      路径、版本、检查更新或环境预检
  node import --from FILE --sha256 HEX --dest NEW  私有 Node 导入（需 --dry-run 或 --apply）
  service status                          查看用户级系统托管
  service install|remove --dry-run|--apply 预检或登记、注销自启
  --version                               仅管理器版本
默认 ~/.local/share/dsh-web-cli-go，端口 7788。新装需 Node 与 npm。
新装仅接受全新私有目录；已有外部数据须显式 migrate --reuse-home。
新装仅支持内置 web，已有实例保留已固定版本；可在新装时设置 DSH_WEB_VERSION。
维护命令需选 --dry-run 或 --apply（verify 仅读取），指定绝对路径：
  migrate --from OLD --dest NEW           同版本旁路复制已停止的 Bash 实例
  migrate --from OLD --dest NEW --reuse-home --backup COPY --node NODE [--work-dir DIR]
                                          停机核实冷副本后同版本接管外部数据
  detach                                  撤回已停止实例的外部数据归属
  backup --dest SNAP                      停机备份数据与运行包
  verify --from SNAP                      复核备份摘要
  restore --from SNAP --dest NEW          恢复到全新目录，不覆盖现状
  upgrade --to VERSION --backup SNAP --dest NEW  备份后生成旁路候选
  recover                                 仅隔离确认失效的运行记录
不自动切换、迁移或删除旧数据。`

func main() {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	err := execute(ctx, os.Args[1:])
	cancel()
	if err != nil {
		if !errors.Is(err, errUnhealthy) {
			fmt.Fprintln(os.Stderr, "dsh-web-cli：", err)
		}
		if errors.Is(err, errUsage) {
			os.Exit(2)
		}
		os.Exit(1)
	}
}
func execute(ctx context.Context, args []string) error {
	if len(args) == 0 {
		fmt.Println(usage)
		return nil
	}
	op, rest := args[0], args[1:]
	if runtime.GOOS == "windows" && os.Getenv("DSH_WEB_EXPERIMENTAL_WINDOWS") != "1" {
		switch op {
		case "--version", "--help", "-h", "help", "status", "version", "doctor", "profile", "check", "stop":
		default:
			return errors.New("Windows 仍为原型，须在隔离测试机显式设置 DSH_WEB_EXPERIMENTAL_WINDOWS=1")
		}
	}
	var port string
	var needsInstance, jsonStatus bool
	var stableFor time.Duration
	switch op {
	case "help", "-h", "--help":
		if len(rest) != 0 {
			return errUsage
		}
		fmt.Println(usage)
		return nil
	case "--version":
		if len(rest) > 0 {
			return errUsage
		}
		fmt.Println(version, commit)
		return nil
	case "install":
		f := flag.NewFlagSet(op, flag.ContinueOnError)
		f.SetOutput(io.Discard)
		f.Func("port", "端口", func(v string) error {
			if v == "" || port != "" {
				return errUsage
			}
			port = v
			return nil
		})
		manual := f.Bool("no-autostart", true, "不登记系统服务")
		if err := f.Parse(rest); errors.Is(err, flag.ErrHelp) {
			fmt.Println(usage)
			return nil
		} else if err != nil || f.NArg() != 0 || !*manual {
			return fmt.Errorf("%w；只支持手动 install [--no-autostart] [--port PORT]", errUsage)
		}
	case "status":
		for len(rest) > 0 {
			switch {
			case rest[0] == "--json" && !jsonStatus:
				jsonStatus = true
				rest = rest[1:]
			case rest[0] == "--stable-for" && len(rest) >= 2 && stableFor == 0:
				duration, e := time.ParseDuration(rest[1])
				if e != nil || duration < time.Second || duration > 5*time.Minute {
					return errUsage
				}
				stableFor = duration
				rest = rest[2:]
			default:
				return errUsage
			}
		}
	case "url":
		needsInstance = true
		if len(rest) > 1 || len(rest) == 1 && rest[0] != "--raw" {
			return errUsage
		}
	case "logs":
		needsInstance = true
		if len(rest) > 1 {
			return errUsage
		}
	case "service":
		needsInstance = true
		if !(len(rest) == 1 && rest[0] == "status" || len(rest) == 2 && (rest[0] == "install" || rest[0] == "remove") && (rest[1] == "--apply" || rest[1] == "--dry-run")) {
			return errUsage
		}
	case "run":
		needsInstance = true
		if len(rest) > 1 || len(rest) == 1 && rest[0] != "--managed" && rest[0] != "--handshake" {
			return errUsage
		}
	case "start", "stop", "restart":
		needsInstance = true
		fallthrough
	case "profile", "version", "check", "doctor":
		if len(rest) > 0 {
			return errUsage
		}
	case "node":
		return importNode(ctx, rest)
	case "migrate", "backup", "restore", "verify", "upgrade", "recover", "detach":
		return maintain(ctx, op, rest)
	case "auto-upgrade", "remove", "rollback":
		return errors.New("此预览版尚未开放该操作；回退请用 restore 创建独立副本，未作更改")
	default:
		return errUsage
	}
	c, installed, err := instance.Load(port)
	if err != nil {
		return err
	}
	if needsInstance && !installed {
		return errors.New("未找到 Go 实例描述，请在空目录安装；不会接管旧脚本的进程")
	}
	switch op {
	case "install":
		if installed {
			return errors.New("已安装，未重装或降级。使用 start 启动")
		}
		if err := manager.Install(ctx, c); err != nil {
			return err
		}
		c, installed, err = instance.Load(port)
		if err != nil || !installed {
			return errors.Join(errors.New("无法读取新安装"), err)
		}
		fmt.Println("已安装 DSH", c.Version, c.Root)
		return start(ctx, c)
	case "profile":
		fmt.Println(c.ProfilePath())
		return nil
	case "version":
		fmt.Printf("dsh-web-cli %s (%s)\n推荐 DSH：%s\n", version, commit, instance.Pin)
		st, err := manager.Inspect(ctx, c)
		if err != nil {
			return err
		}
		fmt.Printf("已安装：%s\n运行版本：%s\n", display(st.Installed), display(st.RunningVersion))
		return nil
	case "check":
		channel := cmp.Or(os.Getenv("DSH_WEB_CHANNEL"), "stable")
		target, err := dsh.Target(ctx, channel)
		if err != nil {
			return err
		}
		fmt.Printf("%s 目标：%s\n", channel, target)
		if installed {
			fmt.Printf("实例固定版本：%s\n", c.Version)
			fmt.Println(dsh.CompareTarget(c.Version, target))
		}
		if !dsh.Supported(target) {
			fmt.Println("目标尚未验证，不能安装。")
		}
		return nil
	case "status":
		st, err := manager.WaitStable(ctx, c, stableFor)
		if jsonStatus {
			if e := json.NewEncoder(os.Stdout).Encode(st); e != nil {
				return e
			}
		} else {
			fmt.Printf("状态：%s  地址：http://%s  运行版本：%s\n", st.State, c.Address(), display(st.RunningVersion))
			if st.PID != nil {
				fmt.Printf("Host PID：%d（业务就绪未验证）\n", *st.PID)
			}
			if st.Reason != "" {
				fmt.Println("原因：", st.Reason)
			}
		}
		if err != nil {
			return err
		}
		if st.State != "web_ready" {
			return errUnhealthy
		}
		return nil
	case "doctor":
		return doctor(ctx, c, installed)
	case "start":
		return start(ctx, c)
	case "run":
		if len(rest) > 0 && rest[0] == "--handshake" {
			watch, cancel := context.WithCancel(ctx)
			defer cancel()
			go func() {
				var b [1]byte
				if _, err := io.ReadFull(os.Stdin, b[:]); err != nil || b[0] != 1 {
					cancel()
				}
			}()
			return manager.Run(watch, c, false)
		}
		return manager.Run(ctx, c, len(rest) > 0)
	case "service":
		return manager.Service(ctx, c, rest[0], len(rest) == 2 && rest[1] == "--apply", os.Stdout)
	case "stop", "restart":
		if op == "restart" {
			if _, err := manager.CheckStart(ctx, c); err != nil {
				return fmt.Errorf("重启预检失败，未停止：%w", err)
			}
			if err := dsh.DataCheck(c); err != nil {
				return fmt.Errorf("存储预检失败，未停止：%w", err)
			}
		}
		if err := manager.Stop(ctx, c); err != nil {
			return err
		}
		fmt.Println("已停止。")
		if op == "restart" {
			return start(ctx, c)
		}
		return nil
	case "url":
		u, err := manager.URL(ctx, c)
		if err != nil {
			return err
		}
		if len(rest) == 0 {
			fmt.Println("以下链接等同登录凭据，请勿分享：")
		}
		fmt.Println(u)
		return nil
	case "logs":
		return logs(c, rest)
	}
	return errUsage
}
func display(s *string) string {
	if s == nil {
		return "—"
	}
	return *s
}
func start(ctx context.Context, c instance.Config) error {
	if err := manager.Start(ctx, c); err != nil {
		return err
	}
	fmt.Println("Web 已就绪。使用 dsh-web-cli url 获取登录链接，勿分享。")
	return nil
}
func doctor(ctx context.Context, c instance.Config, installed bool) error {
	fmt.Printf("管理器：%s\n数据目录：%s\nprofile：%s\n地址：%s\n", c.Root, c.Data, c.Profile, c.Address())
	var issues []error
	if installed {
		if c.Schema == 2 {
			fmt.Println("同版本接管：保留原 profile 和数据；不自动升级。")
		}
		if err := c.CheckLayout(); err != nil {
			return err
		}
	}
	path, nodeErr := dsh.Node(ctx, c.Node)
	if nodeErr != nil {
		issues = append(issues, nodeErr)
	} else {
		fmt.Println("Node：", path)
	}
	if !installed {
		fmt.Println("安装前检查，尚无 Go 实例。")
		if nodeErr == nil {
			if _, err := dsh.NPM(path); err != nil {
				issues = append(issues, err)
			}
		}
		issues = append(issues, manager.Preflight(c))
	} else {
		_, err := dsh.Entry(c.Runtime(), c.Version)
		issues = append(issues, err, dsh.DataCheck(c))
		st, err := manager.Inspect(ctx, c)
		issues = append(issues, err)
		fmt.Println("状态：", st.State, "工作区与会话功能未验证")
		if st.State == "degraded" {
			issues = append(issues, errors.New(st.Reason))
		}
		if _, err := os.Stat(filepath.Join(c.ProfilePath(), "package.json")); err != nil {
			issues = append(issues, err)
		}
	}
	return errors.Join(issues...)
}
func logs(c instance.Config, args []string) error {
	n := 40
	if len(args) > 0 {
		var err error
		n, err = strconv.Atoi(args[0])
		if err != nil || n < 1 || n > 10000 {
			return errUsage
		}
	}
	f, err := manager.OpenLog(c, false)
	if err != nil {
		return err
	}
	defer f.Close()
	ring := make([]string, n)
	i := 0
	scan := bufio.NewScanner(f)
	for scan.Scan() {
		ring[i%n] = scan.Text()
		i++
	}
	if err := scan.Err(); err != nil {
		return err
	}
	for j := max(0, i-n); j < i; j++ {
		fmt.Println(ring[j%n])
	}
	return nil
}
