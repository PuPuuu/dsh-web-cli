package dsh

import (
	"archive/tar"
	"archive/zip"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// NPM 优先使用和 Node 配套的 npm-cli.js，不需要在 Windows 上执行 npm.cmd。
func NPM(node string) (string, error) {
	home := filepath.Dir(node)
	if runtime.GOOS != "windows" {
		home = filepath.Join(home, "..", "lib")
	}
	cli := filepath.Join(home, "node_modules", "npm", "bin", "npm-cli.js")
	if info, err := os.Stat(cli); err == nil && info.Mode().IsRegular() {
		return cli, nil
	}
	if runtime.GOOS == "windows" || os.Getenv("DSH_WEB_NODE") != "" {
		return "", errors.New("未找到与指定 Node 配套的 npm-cli.js")
	}
	return exec.LookPath("npm")
}

// ImportNode 只从核实过摘要的本机官方包提取 Node 与 npm。不会修改系统 PATH 或旧实例。
func ImportNode(ctx context.Context, archive, dest, sum string, apply bool) (string, error) {
	if !filepath.IsAbs(archive) || len(sum) != 64 {
		return "", errors.New("需要官方归档绝对路径及独立核对的 SHA-256")
	}
	target, err := instance.Destination(dest, archive)
	if err != nil {
		return "", err
	}
	f, err := os.Open(archive)
	if err != nil {
		return "", err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil || !fi.Mode().IsRegular() || fi.Size() > 512<<20 {
		return "", errors.New("只接受不超过 512 MiB 的普通 Node 归档")
	}
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	if !strings.EqualFold(sum, hex.EncodeToString(h.Sum(nil))) {
		return "", errors.New("Node 归档校验失败")
	}
	if _, err := f.Seek(0, io.SeekStart); err != nil {
		return "", err
	}
	windows := runtime.GOOS == "windows"
	bin, modules := "bin/node", "lib/node_modules/npm/"
	platform, arch := runtime.GOOS, runtime.GOARCH
	if windows {
		platform = "win"
		bin = "node.exe"
		modules = "node_modules/npm/"
	}
	if arch == "amd64" {
		arch = "x64"
	}
	suffix := "-" + platform + "-" + arch
	var root *os.Root
	if apply {
		if err := instance.CreatePrivate(target); err != nil {
			return "", err
		}
		root, err = os.OpenRoot(target)
		if err != nil {
			return "", err
		}
		defer root.Close()
	}
	var prefix string
	var size int64
	found := map[string]bool{}
	extract := func(name string, n int64, r io.Reader) error {
		if err := ctx.Err(); err != nil {
			return err
		}
		dir, rel, ok := strings.Cut(name, "/")
		if !ok || !strings.HasPrefix(dir, "node-v") || !strings.HasSuffix(dir, suffix) || !NodeVersionOK(strings.TrimSuffix(strings.TrimPrefix(dir, "node-"), suffix)) || prefix != "" && dir != prefix {
			return errors.New("Node 版本或归档平台不匹配")
		}
		prefix = dir
		if rel != bin && !strings.HasPrefix(rel, modules) {
			return nil
		}
		path, err := filepath.Localize(rel)
		if err != nil || strings.ContainsAny(rel, "\\:") || found[rel] || n < 0 || n > 512<<20-size || len(found) > 30000 {
			return errors.New("Node 归档路径、内容或大小不安全")
		}
		found[rel] = true
		size += n
		if !apply {
			return nil
		}
		if err := root.MkdirAll(filepath.Dir(path), 0700); err != nil {
			return err
		}
		mode := os.FileMode(0600)
		if rel == bin {
			mode = 0700
		}
		out, err := root.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
		if err != nil {
			return err
		}
		_, err = io.CopyN(out, r, n)
		return errors.Join(err, out.Close())
	}
	if windows {
		z, err := zip.NewReader(f, fi.Size())
		if err != nil {
			return "", err
		}
		for _, entry := range z.File {
			if !entry.Mode().IsRegular() {
				continue
			}
			r, err := entry.Open()
			if err != nil {
				return "", err
			}
			if err := errors.Join(extract(entry.Name, int64(entry.UncompressedSize64), r), r.Close()); err != nil {
				return "", err
			}
		}
	} else {
		gz, err := gzip.NewReader(f)
		if err != nil {
			return "", err
		}
		defer gz.Close()
		tr := tar.NewReader(io.LimitReader(gz, 1<<30))
		for {
			entry, err := tr.Next()
			if err == io.EOF {
				break
			}
			if err != nil {
				return "", err
			}
			if entry.Typeflag == tar.TypeReg {
				if err := extract(entry.Name, entry.Size, tr); err != nil {
					return "", err
				}
			}
		}
	}
	if !found[bin] || !found[modules+"bin/npm-cli.js"] {
		return "", errors.New("Node 或 npm 入口缺失")
	}
	path := filepath.Join(target, bin)
	if apply {
		if _, err := Node(ctx, path); err != nil {
			return "", fmt.Errorf("导入的 Node 不可用：%w", err)
		}
		if err := instance.CreateJSON(filepath.Join(target, "distribution.json"), map[string]string{"distribution": prefix, "sha256": sum}); err != nil {
			return "", err
		}
	}
	return path, nil
}
