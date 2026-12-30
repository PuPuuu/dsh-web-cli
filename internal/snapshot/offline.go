package snapshot

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
)

// VerifyOffline 对比操作者停写后建立的独立冷副本。只比较普通文件字节及链接本身，
// 不跟随插件软链，不执行数据库恢复，也不把字节相同当作在线数据库一致性的证明。
func VerifyOffline(ctx context.Context, src, copyDir string) error {
	return verifyOffline(ctx, src, copyDir, true)
}

// VerifyOfficialOffline 不接管外部链接。原 Bash 交接可核对历史链接，新入口没有相同的来源证据。
func VerifyOfficialOffline(ctx context.Context, src, copyDir string) error {
	return verifyOffline(ctx, src, copyDir, false)
}

func verifyOffline(ctx context.Context, src, copyDir string, allowLinks bool) error {
	a, err := sourceDir(src)
	if err != nil {
		return err
	}
	b, err := sourceDir(copyDir)
	if err != nil {
		return err
	}
	if os.SameFile(a, b) {
		return errors.New("不允许将原目录当作备份")
	}
	original, err := os.OpenRoot(src)
	if err != nil {
		return err
	}
	defer original.Close()
	backup, err := os.OpenRoot(copyDir)
	if err != nil {
		return err
	}
	defer backup.Close()
	entries := 0
	buf := make([]byte, 128<<10)
	err = fs.WalkDir(original.FS(), ".", func(path string, de fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		entries++
		left, err := original.Lstat(path)
		if err != nil {
			return err
		}
		right, err := backup.Lstat(path)
		if err != nil {
			return err
		}
		if left.Mode().Type() != right.Mode().Type() || os.SameFile(left, right) {
			return errors.New("备份类型不同或与源共用同一文件")
		}
		switch {
		case left.IsDir():
			return nil
		case left.Mode()&os.ModeSymlink != 0:
			if !allowLinks {
				return errors.New("官方数据目录含软链接，冷备不包含链接目标，不能自动交接")
			}
			x, err := original.Readlink(path)
			if err != nil {
				return err
			}
			y, err := backup.Readlink(path)
			if err != nil {
				return err
			}
			if x != y {
				return errors.New("冷备份的链接发生变化")
			}
			return nil
		case left.Mode().IsRegular():
			if left.Size() != right.Size() {
				return errors.New("备份文件大小不匹配")
			}
			sum := func(root *os.Root) (string, error) {
				f, err := root.Open(path)
				if err != nil {
					return "", err
				}
				h := sha256.New()
				err = stream(ctx, f, h, left.Size(), buf)
				return string(h.Sum(nil)), errors.Join(err, f.Close())
			}
			x, err := sum(original)
			if err != nil {
				return err
			}
			y, err := sum(backup)
			if err != nil {
				return err
			}
			if x != y {
				return errors.New("冷备份内容不一致，可能仍有写入者")
			}
			return nil
		default:
			return fmt.Errorf("不能验证特殊文件：%s", filepath.Ext(path))
		}
	})
	if err != nil {
		return err
	}
	if err := fs.WalkDir(backup.FS(), ".", func(_ string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		entries--
		return ctx.Err()
	}); err != nil {
		return err
	}
	if entries != 0 {
		return errors.New("备份文件集合与原目录不同")
	}
	return nil
}
