package manager

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/legacy"
	"github.com/shkey/dsh-web-cli/internal/snapshot"
)

// Adopt 是显式、同版本、保留外部数据路径的管理权交接。普通 migrate 仍复制到新目录。
// 操作者负责先退出所有写入者并创建独立冷备份。本路径不复制、迁移或回灌数据库。
func (t Transfer) Adopt(ctx context.Context, w io.Writer) error {
	src, err := legacy.Scan(t.From)
	fmt.Fprintf(w, "原根：%q，外部数据：%q，profile：%q，DSH：%q，端口：%d\n", src.Root, src.Data, src.Profile, src.Version, src.Port)
	if err != nil {
		return err
	}
	if err := stopped(src); err != nil {
		return err
	}
	if err := instance.PrivateDir(src.Root); err != nil {
		return err
	}
	if err := instance.PrivateDir(src.Data); err != nil {
		return err
	}
	if t.Backup == "" || !filepath.IsAbs(t.Backup) || !filepath.IsAbs(t.Node) {
		return errors.New("复用数据必须指定独立冷备份 --backup 和原 Node 绝对路径 --node")
	}
	backup, err := filepath.EvalSymlinks(t.Backup)
	if err != nil {
		return err
	}
	if err := instance.PrivateDir(backup); err != nil {
		return err
	}
	for _, base := range []string{src.Root, src.Data} {
		if rel, err := filepath.Rel(base, backup); err == nil && filepath.IsLocal(rel) {
			return errors.New("冷备份须位于原实例之外")
		}
	}
	root, err := instance.Destination(t.Dest, src.Root, src.Data, backup)
	if err != nil {
		return err
	}
	dst := src
	dst.Schema = instance.LegacyAdoption
	dst.Root = root
	dst.LegacyRoot = src.Root
	dst.Node, err = filepath.EvalSymlinks(t.Node)
	if err != nil {
		return err
	}
	if t.WorkDir != "" {
		if !filepath.IsAbs(t.WorkDir) {
			return errors.New("需要工作目录绝对路径")
		}
		dst.WorkDir, err = filepath.EvalSymlinks(t.WorkDir)
		if err != nil {
			return err
		}
	}
	if err := dst.ValidateAdoption(); err != nil {
		return err
	}
	if err := dsh.DataCheck(dst); err != nil {
		return err
	}
	if _, err := dsh.Node(ctx, dst.Node); err != nil {
		return err
	}
	fmt.Fprintf(w, "目标：%q，Node：%q，工作目录：%q。保留原自定义配置与主运行路径，不升级、不自动启动。\n", root, dst.Node, dst.WorkDir)
	if !t.Apply {
		if err := snapshot.VerifyOffline(ctx, src.Data, backup); err != nil {
			return err
		}
		fmt.Fprintln(w, "冷备份比对通过。请核实没有外部写入者、原插件和任务可信。")
		return nil
	}
	if err := newOutput(root); err != nil {
		return err
	}
	for _, dir := range []string{"run", "logs", "work"} {
		if err := instance.CreatePrivate(filepath.Join(root, dir)); err != nil {
			return err
		}
	}
	if _, err := snapshot.Copy(ctx, src.Runtime(), dst.Runtime(), true); err != nil {
		return err
	}
	if _, err := dsh.Entry(dst.Runtime(), dst.Version); err != nil {
		return err
	}
	if err := snapshot.VerifyOffline(ctx, src.Data, backup); err != nil {
		return err
	}
	again, err := legacy.Scan(t.From)
	if err != nil || again != src {
		return errors.Join(errors.New("原配置或运行状态已变化"), err)
	}
	if err := stopped(src); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	// 先保留独立管理描述，最后原子占用数据根。失败时无匹配归属，无法运行。
	if err := instance.CreateJSON(dst.File(), dst); err != nil {
		return err
	}
	if err := instance.CreateJSON(dst.Owner(), dst); err != nil {
		return fmt.Errorf("未取得外部数据归属，禁止启动：%w", err)
	}
	fmt.Fprintln(w, "管理权已接管；原数据路径、profile 和 DSH 版本不变。检查 doctor 后手动启动。")
	return nil
}

// Detach 归档本轮归属文件。仅撤回外部数据管理权，不启动旧实例或还原用户数据。
func Detach(ctx context.Context, c instance.Config, apply bool) (result error) {
	if !c.Adopted() {
		return errors.New("仅可撤回显式接管的实例")
	}
	if err := c.CheckLayout(); err != nil {
		return err
	}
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
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := c.CheckLayout(); err != nil {
		return err
	}
	if c.Schema == instance.LegacyAdoption {
		if _, err := os.Lstat(filepath.Join(c.LegacyRoot, "run", "process.json")); !errors.Is(err, os.ErrNotExist) {
			return errors.New("原实例存在运行记录或无法核实")
		}
	}
	archive := filepath.Join(c.Root, "detached-owner.json")
	if _, err := os.Lstat(archive); !errors.Is(err, os.ErrNotExist) {
		return errors.New("归属归档位置不可用")
	}
	if !apply {
		return nil
	}
	if err := os.Link(c.Owner(), archive); err != nil {
		return fmt.Errorf("归属归档需要同卷硬链接，未解除：%w", err)
	}
	if err := os.Remove(c.Owner()); err != nil {
		return fmt.Errorf("归属已另存，但尚未解除：%w", err)
	}
	return nil
}
