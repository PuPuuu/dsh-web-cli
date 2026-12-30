//go:build !windows

package manager

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
)

func prepareSupervisor(cmd *exec.Cmd) { cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true} }
func prepareHost(cmd *exec.Cmd)       {}
func requestExit(p *os.Process) error { return p.Signal(syscall.SIGTERM) }
func absentPID(pid int) bool          { return errors.Is(syscall.Kill(pid, 0), syscall.ESRCH) }
func (s session) socket() string      { return filepath.Join("/tmp", "dsh-web-"+s.ID, "control") }
func exclusive(path string) (*os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		return nil, errors.Join(fmt.Errorf("实例正在运行或维护中：%w", err), f.Close())
	}
	return f, nil
}

func openPrivateLog(path string, flags int) (*os.File, error) {
	f, err := os.OpenFile(path, flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, errors.Join(errors.New("管理日志必须为独立的私有普通文件"), err, f.Close())
	}
	return f, nil
}
