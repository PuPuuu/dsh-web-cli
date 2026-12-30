package manager

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// 锁定已存在的实例描述。锁随进程退出而释放；磁盘租约在监管者崩溃后继续保护 Host。
func lockInstance(c instance.Config) (*os.File, error) {
	if err := c.CheckLayout(); err != nil {
		return nil, err
	}
	return exclusive(c.File())
}

// Recover 仅隔离已证明两进程均不存在的残留记录。永不向旧 PID 发终止信号。
func Recover(ctx context.Context, c instance.Config, apply bool) (result error) {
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
	s, err := current(c)
	if err != nil {
		return err
	}
	for _, pid := range []int{s.PID, s.Supervisor} {
		if !absentPID(pid) {
			return errors.New("旧进程仍存在、PID 已复用或无法核实，拒绝恢复")
		}
	}
	if err := checkPort(c); err != nil {
		return err
	}
	for _, p := range []string{filepath.Join(c.Root, "run", "process.json"), filepath.Join(c.Root, "service.json")} {
		if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
			return errors.New("存在旧版或系统托管记录，需先人工核实")
		}
	}
	path := marker(c)
	entries, err := os.ReadDir(path)
	hasLease := err == nil
	if hasLease {
		if err := instance.PrivateDir(path); err != nil {
			return err
		}
		if len(entries) != 0 {
			return errors.New("租约包含未知内容，保留现场")
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if !apply {
		return nil
	}
	// 同卷隔离而非删除，先移动空租约。中断后运行记录仍会阻止重新启动。
	if hasLease {
		archive := path + ".stale-" + s.ID
		if _, err := os.Lstat(archive); !errors.Is(err, os.ErrNotExist) {
			return errors.New("已存在同代租约归档")
		}
		if err := os.Rename(path, archive); err != nil {
			return err
		}
	}
	now, err := current(c)
	if err != nil || now != s {
		return errors.Join(errors.New("运行记录已变化，拒绝移动"), err)
	}
	archive := filepath.Join(filepath.Dir(c.State()), "stale-"+s.ID+".json")
	if _, err := os.Lstat(archive); !errors.Is(err, os.ErrNotExist) {
		return errors.New("已存在同代状态归档")
	}
	return os.Rename(c.State(), archive)
}
