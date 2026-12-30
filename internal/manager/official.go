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
	"github.com/shkey/dsh-web-cli/internal/snapshot"
)

// AdoptOfficial 不从 profile 猜测上一次写入的版本。操作者须核实原版本、停写和冷备。
// 仅绑定现有目录，不启动 Host；第一次启动的 web profile 由官方 DSH 创建。
func (t Transfer) AdoptOfficial(ctx context.Context, w io.Writer) error {
	if !filepath.IsAbs(t.From) || !filepath.IsAbs(t.Backup) || !dsh.Supported(t.Version) {
		return errors.New("请提供原数据和冷备绝对路径，以及已核实且受支持的原 DSH 精确版本")
	}
	c, installed, err := instance.Load("")
	if err != nil {
		return err
	}
	if installed {
		return errors.New("此管理根已有实例，请先保留原目录和会话，另选全新 DSH_WEB_HOME")
	}
	if os.Getenv("DSH_WEB_VERSION") != "" && c.Version != t.Version {
		return errors.New("DSH_WEB_VERSION 与原版本不符，禁止交接时升级或降级")
	}
	from, err := filepath.EvalSymlinks(t.From)
	if err != nil {
		return err
	}
	if from != c.Data {
		return errors.New("--from 必须与预检显示的数据目录一致，请核对 DSH_HOME 与 DSH_WEB_DSH_HOME")
	}
	backup, err := filepath.EvalSymlinks(t.Backup)
	if err != nil {
		return err
	}
	for _, base := range []string{c.Root, c.Data} {
		if instance.Overlap(base, backup) {
			return errors.New("冷备必须独立于原数据和新管理根")
		}
	}
	c.Schema, c.Version = instance.OfficialAdoption, t.Version
	if err := preflight(c, true); err != nil {
		return err
	}
	verify := func() error {
		if err := instance.PrivateDir(c.Data); err != nil {
			return err
		}
		if err := instance.PrivateDir(backup); err != nil {
			return err
		}
		for _, path := range []string{c.Owner(), marker(c), filepath.Join(c.Data, ".installing"), filepath.Join(c.Data, "instance.json")} {
			if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
				return errors.New("原目录存在归属、租约、安装记录或无法核实，禁止接管")
			}
		}
		if err := stopped(c); err != nil {
			return err
		}
		if err := snapshot.VerifyOfficialOffline(ctx, c.Data, backup); err != nil {
			return err
		}
		if err := dsh.OfficialProfiles(c); err != nil {
			return err
		}
		if err := dsh.DataCheck(c); err != nil {
			return err
		}
		if err := stopped(c); err != nil {
			return err
		}
		return ctx.Err()
	}
	if err := verify(); err != nil {
		return err
	}
	c.Node, err = dsh.Node(ctx, "")
	if err != nil {
		return err
	}
	npm, err := dsh.NPM(c.Node)
	if err != nil {
		return err
	}
	fmt.Fprintf(w, "管理目录：%q，原数据：%q，声明的 DSH 版本：%s，端口：%d。使用 web，不启动。\n", c.Root, c.Data, c.Version, c.Port)
	if !t.Apply {
		return nil
	}
	return installRuntime(ctx, c, npm, verify)
}
