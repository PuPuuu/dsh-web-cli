// Package snapshot 复制可信本地目录。调用方须先停写并持锁至复核结束，负责发布副本。
package snapshot

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// Copy 在已有父目录中独占创建 dst，返回复制流、源和目标三者一致的 SHA-256。
func Copy(ctx context.Context, src, dst string, runtime bool) (digest string, err error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if err := checkDestination(src, dst); err != nil {
		return "", err
	}
	dst = filepath.Clean(dst)
	if err := os.Mkdir(dst, 0700); err != nil {
		return "", err
	}
	defer func() {
		if err != nil {
			err = errors.Join(err, os.RemoveAll(dst))
		}
	}()
	out, err := os.OpenRoot(dst)
	if err != nil {
		return "", err
	}
	digest, err = walk(ctx, src, out, runtime)
	if err = errors.Join(err, out.Close()); err != nil {
		return "", err
	}
	for _, dir := range []string{src, dst} {
		got, err := Digest(ctx, dir, runtime)
		if err != nil {
			return "", fmt.Errorf("复核 %q：%w", dir, err)
		}
		if got != digest {
			return "", fmt.Errorf("复核 %q：快照摘要不一致", dir)
		}
	}
	return digest, nil
}

// 拒绝会被 Clean 折叠的父目录跳转；软链后的 .. 与字面路径含义可能不同。
func checkPath(path string) error {
	if path == "" {
		return errors.New("快照路径不能为空")
	}
	if filepath.Clean(path) != path {
		for part := range strings.SplitSeq(path, string(os.PathSeparator)) {
			if part == ".." {
				return fmt.Errorf("快照路径含有歧义的父目录跳转：%q", path)
			}
		}
	}
	return nil
}

func sourceDir(src string) (fs.FileInfo, error) {
	if err := checkPath(src); err != nil {
		return nil, err
	}
	info, err := os.Lstat(filepath.Clean(src))
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("快照源必须是非软链目录：%q", src)
	}
	return info, nil
}

func checkDestination(src, dst string) error {
	root, err := sourceDir(src)
	if err != nil {
		return err
	}
	if err := checkPath(dst); err != nil {
		return err
	}
	// 同时检查字面路径和实际父目录，按目录身份识别别名及大小写不敏感的卷。
	parent := filepath.Dir(filepath.Clean(dst))
	if !filepath.IsAbs(parent) {
		cwd, err := os.Getwd()
		if err != nil {
			return err
		}
		// 当前目录本身可能是软链，先保留相对路径开头的 .. 供实际解析。
		parent = cwd + string(os.PathSeparator) + parent
	}
	real, err := filepath.EvalSymlinks(parent)
	if err != nil {
		return err
	}
	for _, dir := range []string{filepath.Clean(parent), real} {
		for {
			info, err := os.Stat(dir)
			if err != nil {
				return err
			}
			if os.SameFile(root, info) {
				return fmt.Errorf("快照目标不能嵌套在源目录中：%q", dst)
			}
			if dir == filepath.Dir(dir) {
				break
			}
			dir = filepath.Dir(dir)
		}
	}
	return nil
}

// Digest 按 Copy 的相同规则只读计算十六进制摘要。仅运行目录允许树内相对软链。
func Digest(ctx context.Context, src string, runtime bool) (string, error) {
	return walk(ctx, src, nil, runtime)
}

func walk(ctx context.Context, src string, out *os.Root, runtime bool) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if _, err := sourceDir(src); err != nil {
		return "", err
	}
	root, err := os.OpenRoot(src)
	if err != nil {
		return "", err
	}
	defer root.Close()
	h := sha256.New()
	tree := treeReader{root: root, out: out, runtime: runtime, buf: make([]byte, 64*1024)}
	// WalkDir 按文件名排序且不跟随软链。变长字段按字节数分帧，路径相对根目录。
	err = fs.WalkDir(root.FS(), ".", func(name string, entry fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		if name == "." {
			return nil
		}
		if !runtime && (name == ".dsh-web-cli-owner.json" || name == ".dsh-web-cli-active") {
			if entry.IsDir() {
				return fs.SkipDir
			}
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		fmt.Fprintf(h, "%d:%s", len(name), name)
		switch {
		case info.IsDir():
			io.WriteString(h, "d")
			if out != nil {
				return out.Mkdir(name, 0700)
			}
		case info.Mode().IsRegular():
			if err := tree.file(ctx, name, info, h); err != nil {
				return fmt.Errorf("快照文件 %q：%w", name, err)
			}
		case runtime && info.Mode()&fs.ModeSymlink != 0:
			// Stat 在 Root 内逐段解析整条链；不能先 Clean 再判断 .. 是否越界。
			if _, err := root.Stat(name); err != nil {
				return fmt.Errorf("运行目录软链必须在树内有效：%q：%w", name, err)
			}
			target, err := root.Readlink(name)
			if err != nil {
				return err
			}
			fmt.Fprintf(h, "l%d:%s", len(target), target)
			if out != nil {
				err := out.Symlink(target, name)
				var linkErr *os.LinkError
				if errors.As(err, &linkErr) {
					// LinkError.Old 是软链内容，不能带到日志里。
					return fmt.Errorf("创建软链 %q：%w", name, linkErr.Err)
				}
				return err
			}
		default:
			return fmt.Errorf("快照不支持软链或特殊文件：%q", name)
		}
		return nil
	})
	if err != nil {
		return "", err
	}
	if err := ctx.Err(); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

type treeReader struct {
	root, out *os.Root
	runtime   bool
	buf       []byte
}

func (tree *treeReader) file(ctx context.Context, name string, info fs.FileInfo, h io.Writer) error {
	in, err := tree.root.Open(name)
	if err != nil {
		return err
	}
	defer in.Close()
	if !tree.runtime {
		if err := checkBackend(in, name); err != nil {
			return err
		}
	}
	// 仅保留所有者的执行位，不把源的组权限或其他用户权限带到副本。
	mode := 0600 | info.Mode()&0100
	fmt.Fprintf(h, "f%o:%d:", mode, info.Size())
	if tree.out == nil {
		return stream(ctx, in, h, info.Size(), tree.buf)
	}
	f, err := tree.out.OpenFile(name, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	err = stream(ctx, in, io.MultiWriter(h, f), info.Size(), tree.buf)
	return errors.Join(err, f.Close())
}

func stream(ctx context.Context, in io.Reader, w io.Writer, size int64, buf []byte) error {
	for {
		if err := ctx.Err(); err != nil {
			return err
		}
		n, err := in.Read(buf)
		if n > 0 {
			size -= int64(n)
			if size < 0 {
				return errors.New("读取期间文件增长")
			}
			written, writeErr := w.Write(buf[:n])
			if writeErr != nil {
				return writeErr
			}
			if written != n {
				return io.ErrShortWrite
			}
		}
		if err == io.EOF {
			if size != 0 {
				return io.ErrUnexpectedEOF
			}
			return nil
		}
		if err != nil {
			return err
		}
	}
}

func checkBackend(f *os.File, name string) error {
	unsupported := errors.New("无法保证 SQLite、WAL 或其他数据库后端的一致性")
	lower := strings.ToLower(name)
	for _, suffix := range []string{".db", ".db3", ".sqlite", ".sqlite3", "-wal", "-shm", "-journal", ".wal", ".shm", ".mdb", ".ldb", ".sst"} {
		if strings.HasSuffix(lower, suffix) {
			return unsupported
		}
	}
	// 扩展名不可靠，同时识别改过名的 SQLite 主文件、WAL 和回滚日志。
	var header [16]byte
	n, err := f.ReadAt(header[:], 0)
	if err != nil && err != io.EOF {
		return err
	}
	prefix := string(header[:n])
	if prefix == "SQLite format 3\x00" || strings.HasPrefix(prefix, "\x37\x7f\x06\x82") ||
		strings.HasPrefix(prefix, "\x37\x7f\x06\x83") || strings.HasPrefix(prefix, "\xd9\xd5\x05\xf9\x20\xa1\x63\xd7") {
		return unsupported
	}
	return nil
}
