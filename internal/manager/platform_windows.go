package manager

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"syscall"
	"unsafe"
)

// Windows 试验路径：使用独立隐藏控制台和专属进程组，不向组 0 广播。
var kernel32 = syscall.NewLazyDLL("kernel32.dll")

func prepareSupervisor(cmd *exec.Cmd) {
	const createNewConsole = 0x10
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: createNewConsole, HideWindow: true}
}
func prepareHost(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP}
}
func requestExit(p *os.Process) error {
	if p.Pid < 2 {
		return errors.New("无法确认子进程组")
	}
	ok, _, err := kernel32.NewProc("GenerateConsoleCtrlEvent").Call(syscall.CTRL_BREAK_EVENT, uintptr(p.Pid))
	if ok == 0 {
		return fmt.Errorf("无法向受管进程组发送退出请求：%w", err)
	}
	return nil
}
func absentPID(pid int) bool {
	if pid < 2 || uint64(pid) > 0xffffffff {
		return false
	}
	const queryLimited = 0x1000
	h, err := syscall.OpenProcess(queryLimited, false, uint32(pid))
	if err != nil {
		return errors.Is(err, syscall.Errno(87))
	}
	syscall.CloseHandle(h)
	return false
}
func (s session) socket() string { return filepath.Join(s.Config.Root, "run", s.ID, "control") }
func exclusive(path string) (*os.File, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	// 锁定远超配置长度的一个字节，保留 status 与 stop 的正常读取能力。
	ov := syscall.Overlapped{Offset: 0x7fffffff}
	const failImmediatelyExclusive = 3
	ok, _, err := kernel32.NewProc("LockFileEx").Call(f.Fd(), failImmediatelyExclusive, 0, 1, 0, uintptr(unsafe.Pointer(&ov)))
	if ok == 0 {
		return nil, errors.Join(fmt.Errorf("无法取得实例锁：%w", err), f.Close())
	}
	return f, nil
}
func openPrivateLog(path string, flags int) (*os.File, error) {
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		return nil, err
	}
	access, mode := uint32(syscall.GENERIC_READ), uint32(syscall.OPEN_EXISTING)
	if flags&os.O_APPEND != 0 {
		const fileReadAttributes = 0x0080
		access = syscall.FILE_APPEND_DATA | fileReadAttributes
		mode = syscall.OPEN_ALWAYS
	}
	h, err := syscall.CreateFile(name, access, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE, nil, mode, syscall.FILE_FLAG_OPEN_REPARSE_POINT, 0)
	if err != nil {
		return nil, err
	}
	var info syscall.ByHandleFileInformation
	if err := syscall.GetFileInformationByHandle(h, &info); err != nil || info.NumberOfLinks != 1 || info.FileAttributes&(syscall.FILE_ATTRIBUTE_REPARSE_POINT|syscall.FILE_ATTRIBUTE_DIRECTORY) != 0 {
		return nil, errors.Join(errors.New("拒绝非独立的普通日志文件"), err, syscall.CloseHandle(h))
	}
	return os.NewFile(uintptr(h), path), nil
}
