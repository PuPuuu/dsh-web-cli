//go:build !windows

package instance

import (
	"fmt"
	"os"
	"syscall"
)

// 不修改预先存在目录的权限，也不沿软链接进入其他实例。
func PrivateDir(path string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if !info.IsDir() || info.Mode().Perm() != 0700 || info.Sys().(*syscall.Stat_t).Uid != uint32(os.Geteuid()) {
		return fmt.Errorf("请使用当前用户独占的私有目录（0700）：%s", path)
	}
	return nil
}

func CreatePrivate(path string) error { return os.Mkdir(path, 0700) }
