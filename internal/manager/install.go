package manager

import (
	"context"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
)

func checkPort(c instance.Config) error {
	ln, err := net.Listen("tcp4", c.Address())
	if err != nil {
		return fmt.Errorf("端口不可用，未停止任何进程：%w", err)
	}
	return ln.Close()
}

// Preflight 是 doctor 和实际安装共用的只读预检，不安装或重写任何目录。
func Preflight(c instance.Config) error { return preflight(c, false) }

var ErrExistingHome = errors.New("发现已有 DSH 数据，未覆盖或改用空目录。请先确认原版本、停写并冷备，再查看 help adopt；独立试用请显式指定新的 DSH_WEB_DSH_HOME")

func preflight(c instance.Config, reuse bool) error {
	if c.Profile != "web" || !dsh.Supported(c.Version) {
		return errors.New("仅支持内置 web 和已验证入口的 DSH 版本")
	}
	switch os.Getenv("DSH_WEB_CHANNEL") {
	case "", "stable":
	case "latest", "next", "alpha":
		if os.Getenv("DSH_WEB_VERSION") == "" {
			return errors.New("安装预发布通道须指定精确版本")
		}
	default:
		return errors.New("无效的 DSH_WEB_CHANNEL")
	}
	if auto := os.Getenv("DSH_WEB_AUTOUPDATE"); auto != "" && auto != "0" {
		return errors.New("预览版不支持自动更新")
	}
	if err := instance.EmptyOrMissing(c.Root); err != nil {
		return err
	}
	if !reuse {
		if err := instance.EmptyOrMissing(c.Data); err != nil {
			if errors.Is(err, instance.ErrNonEmpty) {
				return errors.Join(ErrExistingHome, err)
			}
			return err
		}
	}
	if _, err := dsh.Registry(); err != nil {
		return err
	}
	return checkPort(c)
}

// Install 只接受全新目录。旧布局的原地重装、升级和接管是不同操作。
func Install(ctx context.Context, c instance.Config) (result error) {
	if err := Preflight(c); err != nil {
		return err
	}
	var err error
	c.Node, err = dsh.Node(ctx, "")
	if err != nil {
		return err
	}
	npm, err := dsh.NPM(c.Node)
	if err != nil {
		return errors.New("安装 DSH 需要 npm")
	}
	return installRuntime(ctx, c, npm, func() error {
		if err := instance.EmptyOrMissing(c.Data); err != nil {
			return err
		}
		if err := instance.EnsurePrivate(c.Data); err != nil {
			return err
		}
		return instance.EmptyOrMissing(c.Data)
	})
}

// npm 耗时较长，发布前必须重新确认数据仍为空，或与停机冷备完全一致。
func installRuntime(ctx context.Context, c instance.Config, npm string, checkData func() error) (result error) {
	registry, err := dsh.Registry()
	if err != nil {
		return err
	}
	if err := instance.EnsurePrivate(c.Root); err != nil {
		return err
	}
	// 独占创建，绝不清理未知安装或向已有 runtime 写入。
	lock := filepath.Join(c.Root, ".installing")
	if err := os.Mkdir(lock, 0700); err != nil {
		return fmt.Errorf("无法独占安装目录：%w", err)
	}
	defer func() { result = errors.Join(result, os.Remove(lock)) }()
	entries, err := os.ReadDir(c.Root)
	if err != nil {
		return err
	}
	if len(entries) != 1 {
		return errors.New("安装目录在预检后发生变化")
	}
	stage, err := os.MkdirTemp(c.Root, ".candidate-")
	if err != nil {
		return err
	}
	defer func() {
		if stage != "" {
			result = errors.Join(result, os.RemoveAll(stage))
		}
	}()
	if err := installPackage(ctx, c, stage, npm, registry); err != nil {
		return err
	}
	if err := checkData(); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := instance.PrivateDir(c.Root); err != nil {
		return err
	}
	for _, dir := range []string{filepath.Join(c.Root, "work"), filepath.Join(c.Root, "run"), filepath.Join(c.Root, "logs")} {
		if err := instance.CreatePrivate(dir); err != nil {
			return err
		}
	}
	if err := os.Rename(stage, c.Runtime()); err != nil {
		return err
	}
	stage = ""
	if c.Schema == instance.OfficialAdoption {
		// 外部数据归属必须最后发布，写管理描述失败不能留下无法撤回的归属。
		if err := instance.CreateJSON(c.File(), c); err != nil {
			return err
		}
		return instance.CreateJSON(c.Owner(), c)
	}
	if err := instance.CreateJSON(c.Owner(), c); err != nil {
		return fmt.Errorf("runtime 已保留，数据目录绑定失败：%w", err)
	}
	if err := instance.CreateJSON(c.File(), c); err != nil {
		return fmt.Errorf("runtime 已保留，写实例描述失败：%w", err)
	}
	return nil
}

// 安装和旁路升级使用同一个精确版本安装器。只允许在新目录运行。
func installPackage(ctx context.Context, c instance.Config, stage, npm, registry string) error {
	ctx, cancel := context.WithTimeout(ctx, 10*time.Minute)
	defer cancel()
	args := []string{"install", "--prefix", stage, "--global=false", "--registry=" + registry, "--save-exact", "--no-audit", "--no-fund", "--ignore-scripts", dsh.Package + "@" + c.Version}
	if filepath.Base(npm) == "npm-cli.js" {
		args = append([]string{npm}, args...)
		npm = c.Node
	}
	cmd := exec.CommandContext(ctx, npm, args...)
	cmd.Dir = stage
	cmd.Env = append(cmd.Environ(), "PATH="+filepath.Dir(c.Node)+string(os.PathListSeparator)+os.Getenv("PATH"), "npm_config_registry="+registry)
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("npm 安装失败，请检查网络、registry 和 npm 本地日志（不要公开原始日志）：%w", err)
	}
	entry, err := dsh.Entry(stage, c.Version)
	if err != nil {
		return err
	}
	probe := exec.CommandContext(ctx, c.Node, entry, "--version")
	probe.Dir = stage
	probe.Env = append(probe.Environ(), "DSH_HOME="+filepath.Join(stage, ".probe"))
	out, err := probe.Output()
	if err != nil {
		return fmt.Errorf("候选 DSH 无法执行：%w", err)
	}
	if strings.TrimSpace(string(out)) != c.Version {
		return errors.New("DSH 实际版本与目标不同")
	}
	return nil
}
