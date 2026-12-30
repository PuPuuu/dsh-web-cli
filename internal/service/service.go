// Package service 管理单个 Go 实例的用户级登录启动项，不负责 Host 就绪探测。
package service

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

type registration struct {
	Schema   int             `json:"schema_version"`
	Platform string          `json:"platform"`
	Config   instance.Config `json:"config"`
	Binary   string          `json:"binary"`
	SHA256   string          `json:"binary_sha256"`
	Unit     string          `json:"unit"`
}

func (r registration) record() string { return filepath.Join(r.Config.Root, "service.json") }

func prepare(c instance.Config, platform string) (registration, error) {
	var r registration
	unit, err := unitPath(c, platform)
	if err != nil {
		return r, err
	}
	if !validPath(c.Root) || !validPath(unit) {
		return r, errors.New("管理根和启动项目录必须是有效绝对路径")
	}
	if err := instance.PrivateDir(c.Root); err != nil {
		return r, err
	}
	exe, err := os.Executable()
	if err != nil {
		return r, err
	}
	exe, err = filepath.EvalSymlinks(exe)
	if err != nil {
		return r, err
	}
	f, err := os.Open(exe)
	if err != nil {
		return r, err
	}
	h := sha256.New()
	_, err = io.Copy(h, f)
	if err = errors.Join(err, f.Close()); err != nil {
		return r, err
	}
	return registration{Schema: 1, Platform: platform, Config: c, Binary: exe, SHA256: fmt.Sprintf("%x", h.Sum(nil)), Unit: unit}, nil
}

// CheckManaged 仅校验本地归属，不把落盘文件当作原生服务已运行的证据。
func CheckManaged(c instance.Config) error {
	r, err := prepare(c, runtime.GOOS)
	if err != nil {
		return err
	}
	return r.check()
}

// 从调用方配置和当前程序重建预期内容，绝不使用记录里提供的路径执行或删除。
func (r registration) check() error {
	data, err := json.Marshal(r)
	if err != nil {
		return err
	}
	if err := match(r.record(), append(data, '\n')); err != nil {
		return fmt.Errorf("托管记录、实例配置或管理器程序不匹配：%w", err)
	}
	unit, err := r.render()
	if err != nil {
		return err
	}
	return match(r.Unit, []byte(unit))
}

func match(path string, want []byte) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.Mode().IsRegular() || info.Mode().Perm() != 0600 || info.Size() != int64(len(want)) {
		return fmt.Errorf("文件类型、权限或长度异常：%s", path)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	if !bytes.Equal(got, want) {
		return fmt.Errorf("文件内容已变化：%s", path)
	}
	return nil
}

// Registered 只在归属校验与系统查询均通过时返回 true；冲突和查询失败不等同于未登记。
func Registered(ctx context.Context, c instance.Config) (bool, error) {
	r, err := prepare(c, runtime.GOOS)
	if err != nil {
		return false, err
	}
	return r.registered(ctx)
}

func (r registration) registered(ctx context.Context) (bool, error) {
	if absent(r.record()) && absent(r.Unit) {
		return false, nil
	}
	if err := r.check(); err != nil {
		return false, err
	}
	if err := r.native(ctx, "status"); err != nil {
		return false, err
	}
	return true, nil
}

// Manage 的 install/remove 只有 apply 时才写文件、修改原生服务；status 始终只读。
func Manage(ctx context.Context, c instance.Config, op string, apply bool, w io.Writer) error {
	r, err := prepare(c, runtime.GOOS)
	if err != nil {
		return err
	}
	return r.manage(ctx, op, apply, w)
}

func (r registration) manage(ctx context.Context, op string, apply bool, w io.Writer) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	switch op {
	case "install":
		unit, err := r.render()
		if err != nil {
			return err
		}
		for _, path := range []string{r.record(), r.Unit} {
			if _, err := os.Lstat(path); err == nil {
				return fmt.Errorf("已有托管记录或启动项，拒绝覆盖：%s", path)
			} else if !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
		if !apply {
			_, err := fmt.Fprintf(w, "预检：将登记用户登录自启并启动 %q，程序 %q run --managed。\n", r.Unit, r.Binary)
			return err
		}
		if err := r.publish(unit); err != nil {
			return err
		}
		if err := r.check(); err != nil {
			return err
		}
		if err := r.native(ctx, op); err != nil {
			return fmt.Errorf("启动项可能已部分登记，保留 %s 和 %s；核实后用 service remove --apply 撤销：%w", r.record(), r.Unit, err)
		}
		_, err = fmt.Fprintf(w, "已登记登录自启并请求启动：%s（未验证 Web 就绪）。\n", r.Unit)
		return err
	case "status":
		active, err := r.registered(ctx)
		if err != nil {
			return err
		}
		if !active {
			_, err = fmt.Fprintln(w, "本实例未登记用户服务。")
		} else {
			_, err = fmt.Fprintf(w, "归属校验和原生服务查询通过：%s（不代表 Web 就绪）。\n", r.Unit)
		}
		return err
	case "remove":
		if err := r.check(); err != nil {
			return err
		}
		if !apply {
			_, err := fmt.Fprintf(w, "预检：将停止并注销用户服务 %q，保留实例及数据。\n", r.Unit)
			return err
		}
		if err := r.native(ctx, op); err != nil {
			return fmt.Errorf("用户服务 %s 操作失败，保留记录：%w", r.Unit, err)
		}
		// 原生命令可能耗时，删除前重新核对两份文件。
		if err := r.check(); err != nil {
			return err
		}
		if err := os.Remove(r.Unit); err != nil {
			return err
		}
		if err := os.Remove(r.record()); err != nil {
			return err
		}
		_, err := fmt.Fprintf(w, "已注销用户服务：%s，保留实例及数据。\n", r.Unit)
		return err
	default:
		return fmt.Errorf("未知用户服务操作：%q", op)
	}
}

func absent(path string) bool {
	_, err := os.Lstat(path)
	return errors.Is(err, os.ErrNotExist)
}

// 在同卷完成临时文件后以硬链接发布，避免半写入、覆盖或接管安装期间抢先出现的文件。
func (r registration) publish(unit string) error {
	dir := filepath.Dir(r.Unit)
	if err := os.MkdirAll(dir, 0700); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.WriteString(unit)
	if err := errors.Join(err, f.Sync(), f.Close()); err != nil {
		return err
	}
	if err := instance.CreateJSON(r.record(), r); err != nil {
		return err
	}
	if err := os.Link(f.Name(), r.Unit); err != nil {
		return errors.Join(err, os.Remove(r.record()))
	}
	return nil
}
