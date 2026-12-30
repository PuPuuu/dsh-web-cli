package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"

	"path/filepath"
	"runtime"
	"time"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/legacy"
	"github.com/shkey/dsh-web-cli/internal/snapshot"
)

// Transfer 只创建旁路副本，不原地替换程序、不回灌数据、不启动用户实例。
type Transfer struct {
	Operation, From, Dest, Version, Backup string
	Node, WorkDir                          string
	Apply                                  bool
}

type manifest struct {
	Schema   int    `json:"schema_version"`
	Platform string `json:"platform"`
	Version  string `json:"version"`
	Profile  string `json:"profile"`
	Port     int    `json:"port"`
	Data     string `json:"data_sha256"`
	Runtime  string `json:"runtime_sha256"`
}

func describe(c instance.Config) manifest {
	return manifest{Schema: 1, Platform: runtime.GOOS + "/" + runtime.GOARCH, Version: c.Version, Profile: c.Profile, Port: c.Port}
}

func backupSource(path string) (instance.Config, manifest, error) {
	var c instance.Config
	var m manifest
	if !filepath.IsAbs(path) {
		return c, m, errors.New("备份路径须为绝对路径")
	}
	root, err := filepath.EvalSymlinks(path)
	if err != nil {
		return c, m, err
	}
	if err := instance.PrivateDir(root); err != nil {
		return c, m, err
	}
	raw, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err != nil {
		return c, m, err
	}
	if json.Unmarshal(raw, &m) != nil || m.Schema != 1 || m.Platform != runtime.GOOS+"/"+runtime.GOARCH || !dsh.Supported(m.Version) || m.Port < 1024 || m.Port > 65535 || m.Profile != "web" {
		return c, m, errors.New("备份描述不完整或平台不匹配")
	}
	c = instance.Config{Schema: 1, Root: root, Data: filepath.Join(root, "dsh-home"), Version: m.Version, Profile: m.Profile, Port: m.Port}
	return c, m, nil
}

func fingerprints(ctx context.Context, c instance.Config) (manifest, error) {
	m := describe(c)
	var err error
	m.Data, err = snapshot.Digest(ctx, c.Data, false)
	if err != nil {
		return m, err
	}
	m.Runtime, err = snapshot.Digest(ctx, c.Runtime(), true)
	return m, err
}

func stopped(c instance.Config) error {
	if _, err := current(c); !errors.Is(err, ErrStopped) {
		return errors.Join(errors.New("必须先停止实例并核实租约"), err)
	}
	if _, err := os.Lstat(filepath.Join(c.Root, "service.json")); !errors.Is(err, os.ErrNotExist) {
		return errors.New("系统托管仍登记，先注销以防自动重拉")
	}
	return checkPort(c)
}

func (t Transfer) Execute(ctx context.Context, w io.Writer) (result error) {
	var c instance.Config
	var expected manifest
	var err error
	switch t.Operation {
	case "migrate":
		c, err = legacy.Scan(t.From)
	case "restore", "verify":
		c, expected, err = backupSource(t.From)
	case "backup", "upgrade":
		var installed bool
		c, installed, err = instance.Load("")
		if err == nil && !installed {
			return errors.New("未安装 Go 实例")
		}
		if err == nil {
			err = c.CheckLayout()
		}
	default:
		return errors.New("不支持的操作")
	}
	fmt.Fprintf(w, "%s：%q\n数据：%q\nprofile：%q，DSH：%q，端口：%d\n", t.Operation, c.Root, c.Data, c.Profile, c.Version, c.Port)
	if err != nil {
		return err
	}
	if c.Schema == 2 {
		return errors.New("外部数据接管实例仅支持同版本管理；请使用独立停机备份，不做自动升级或回灌")
	}
	if c.Profile != "web" {
		return errors.New("识别到非 web profile，不能隐式改名或迁移插件")
	}
	if t.Operation != "verify" && t.Operation != "restore" {
		if err := stopped(c); err != nil {
			return err
		}
		if t.Apply && t.Operation != "migrate" {
			owner, err := exclusive(c.Owner())
			if err != nil {
				return err
			}
			defer func() { result = errors.Join(result, owner.Close()) }()
			lock, err := lockInstance(c)
			if err != nil {
				return err
			}
			defer func() { result = errors.Join(result, lock.Close()) }()
			if err := stopped(c); err != nil {
				return err
			}
		}
	}
	if _, err := dsh.Entry(c.Runtime(), c.Version); err != nil {
		return err
	}
	if t.Operation != "verify" {
		t.Dest, err = instance.Destination(t.Dest, c.Root, c.Data)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "新目录：%q；保留原目录，不自动启动。\n", t.Dest)
	}
	var npm, registry string
	if t.Operation == "upgrade" {
		if !dsh.Forward(c.Version, t.Version) {
			return errors.New("只允许升级到已验证且更高的精确版本")
		}
		t.Backup, err = instance.Destination(t.Backup, c.Root, c.Data, t.Dest)
		if err != nil {
			return err
		}
		registry, err = dsh.Registry()
		if err != nil {
			return err
		}
		npm, err = dsh.NPM(c.Node)
		if err != nil {
			return err
		}
		fmt.Fprintf(w, "候选：%s，来源：%s，升级前快照：%q。新格式可能不支持降级。\n", t.Version, registry, t.Backup)
	}
	// 干跑与执行采用同一份源校验。恢复时始终在复制前后与快照清单比对。
	original, err := fingerprints(ctx, c)
	if err != nil {
		return err
	}
	if expected.Schema != 0 && original != expected {
		return errors.New("备份校验失败，未恢复")
	}
	if t.Operation == "verify" {
		fmt.Fprintln(w, "备份目录与清单一致；未验证来源或业务可用性。")
		return nil
	}
	if t.Operation != "backup" {
		if err := dsh.DataCheck(c); err != nil {
			return err
		}
		if err := dsh.DefaultProfile(c); err != nil {
			return err
		}
		fmt.Fprintf(w, "工作目录：%q；需要手动核实旧写入者、绝对路径、任务和插件。\n", filepath.Join(t.Dest, "work"))
	}
	if !t.Apply {
		fmt.Fprintln(w, "只读预检通过；未下载、未写入、未启动。执行前请确认所有写入者已停止。")
		return nil
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if t.Operation == "backup" {
		return writeBackup(ctx, c, t.Dest, original)
	}
	node, err := dsh.Node(ctx, c.Node)
	if err != nil {
		return err
	}
	dst := instance.Config{Schema: 1, Root: t.Dest, Data: filepath.Join(t.Dest, "dsh-home"), Version: c.Version, Port: c.Port, Profile: c.Profile, Node: node}
	if t.Operation == "upgrade" {
		if err := writeBackup(ctx, c, t.Backup, original); err != nil {
			return err
		}
		fmt.Fprintln(w, "升级前备份已校验。")
		dst.Version = t.Version
	}
	if err := newOutput(dst.Root); err != nil {
		return err
	}
	// instance.json 是发布点。此前中断的目录没有可启动描述，原实例不变。
	if err := instance.CreateJSON(filepath.Join(dst.Root, "operation.json"), struct{ Operation, SourceVersion, TargetVersion, Registry string }{t.Operation, c.Version, dst.Version, registry}); err != nil {
		return err
	}
	if t.Operation == "upgrade" {
		if err := os.Mkdir(dst.Runtime(), 0700); err != nil {
			return err
		}
		if err := installPackage(ctx, dst, dst.Runtime(), npm, registry); err != nil {
			return err
		}
		if err := candidateProbe(ctx, dst); err != nil {
			return err
		}
	} else {
		if err := copyChecked(ctx, c.Runtime(), dst.Runtime(), true, original.Runtime); err != nil {
			return err
		}
	}
	if err := copyChecked(ctx, c.Data, dst.Data, false, original.Data); err != nil {
		return err
	}
	if _, err := dsh.Entry(dst.Runtime(), dst.Version); err != nil {
		return err
	}
	if err := dsh.DataCheck(dst); err != nil {
		return err
	}
	if err := dsh.DefaultProfile(dst); err != nil {
		return err
	}
	if t.Operation == "migrate" {
		again, err := legacy.Scan(t.From)
		if err != nil || again != c {
			return errors.Join(errors.New("旧实例发生变化，未发布"), err)
		}
	}
	if t.Operation != "restore" {
		if err := stopped(c); err != nil {
			return err
		}
	}
	for _, dir := range []string{"run", "logs", "work"} {
		if err := instance.CreatePrivate(filepath.Join(dst.Root, dir)); err != nil {
			return err
		}
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := instance.CreateJSON(dst.Owner(), dst); err != nil {
		return err
	}
	if err := instance.CreateJSON(dst.File(), dst); err != nil {
		return err
	}
	fmt.Fprintln(w, "独立副本已生成，未启动。使用新 DSH_WEB_HOME 检查配置；不要同时启动相同任务。")
	return nil
}

func newOutput(path string) error {
	if err := instance.CreatePrivate(path); err != nil {
		return fmt.Errorf("父目录须存在，目标不能已存在：%w", err)
	}
	return instance.PrivateDir(path)
}

func copyChecked(ctx context.Context, src, dst string, program bool, want string) error {
	got, err := snapshot.Copy(ctx, src, dst, program)
	if err != nil {
		return err
	}
	if got != want {
		return errors.New("复制期间源内容变更，未发布")
	}
	return nil
}

func writeBackup(ctx context.Context, c instance.Config, path string, m manifest) error {
	if err := newOutput(path); err != nil {
		return err
	}
	b := instance.Config{Root: path, Data: filepath.Join(path, "dsh-home")}
	if err := copyChecked(ctx, c.Runtime(), b.Runtime(), true, m.Runtime); err != nil {
		return err
	}
	if err := copyChecked(ctx, c.Data, b.Data, false, m.Data); err != nil {
		return err
	}
	if err := stopped(c); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	return instance.CreateJSON(filepath.Join(path, "manifest.json"), m)
}

// 只用合成空目录启动候选，不让它读取备份中的凭据、插件或定时任务。
func candidateProbe(ctx context.Context, c instance.Config) (result error) {
	entry, err := dsh.Entry(c.Runtime(), c.Version)
	if err != nil {
		return err
	}
	home, err := os.MkdirTemp(c.Root, ".probe-")
	if err != nil {
		return err
	}
	safeToClean := true
	defer func() {
		if safeToClean {
			result = errors.Join(result, os.RemoveAll(home))
		}
	}()
	c.Root = home
	c.Data = filepath.Join(home, "data")
	for _, p := range []string{c.Data, filepath.Join(home, "work")} {
		if err := os.Mkdir(p, 0700); err != nil {
			return err
		}
	}
	if err := checkPort(c); err != nil {
		return err
	}
	probeCtx, cancel := context.WithTimeout(ctx, 45*time.Second)
	defer cancel()
	cmd := dsh.Command(c, entry)
	prepareHost(cmd)
	cmd.Env = []string{"HOME=" + home, "TMPDIR=" + home, "DSH_HOME=" + c.Data, "NO_COLOR=1", "DSH_TELEMETRY_DISABLED=1", "PATH=" + filepath.Dir(c.Node)}
	out := &output{c: c}
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = 2 * time.Second
	if err := cmd.Start(); err != nil {
		return err
	}
	safeToClean = false
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	tick := time.NewTicker(200 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case err := <-done:
			safeToClean = true
			return errors.Join(errors.New("候选在登录入口就绪前退出"), err)
		case <-probeCtx.Done():
			result = probeCtx.Err()
		case <-tick.C:
			u, reason := out.snapshot()
			if reason != "" {
				result = errors.New(reason)
			} else if u == "" || !probe(c) {
				continue
			}
		}
		if err := requestExit(cmd.Process); err != nil {
			return errors.Join(result, err)
		}
		select {
		case <-done:
			safeToClean = true
			return result
		case <-time.After(15 * time.Second):
			return errors.Join(result, errors.New("候选未确认退出，不发布副本"))
		}
	}
}
