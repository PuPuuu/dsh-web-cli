// Package legacy 只读识别旧 Bash 安装，不执行启动器、Node 或服务管理命令。
package legacy

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
)

var profileName = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)

// Scan 仅识别显式指定的旧管理根。失败时已核验的字段仅供预览，不能用于接管。
// 版本来自安装记录和私有包，Node 及实际迁移条件由调用方另行核验。
func Scan(root string) (instance.Config, error) {
	var c instance.Config
	if err := checkPath(root, true); err != nil {
		return c, fmt.Errorf("旧管理根无效：%w", err)
	}
	home, err := os.UserHomeDir()
	if err != nil || !filepath.IsAbs(home) {
		return c, errors.New("无法确认用户主目录")
	}
	home, err = filepath.EvalSymlinks(home)
	if err != nil {
		return c, err
	}
	if under(root, home) || root == filepath.Join(home, ".local") || under(filepath.Join(home, ".dsh"), root) {
		return c, errors.New("旧管理根不能是用户主目录、其上级或桌面数据目录")
	}
	c.Schema, c.Root = 1, root
	version, versionErr := installed(c)
	c.Version = version
	raw, err := readFile(filepath.Join(root, "bin", "dsh-web-cli"))
	if err != nil {
		return c, errors.Join(versionErr, fmt.Errorf("读取旧启动器：%w", err))
	}
	d, err := parseLauncher(raw)
	if err != nil {
		return c, errors.Join(versionErr, err)
	}
	if d.root != root {
		return c, errors.Join(versionErr, errors.New("旧启动器记录的管理根与指定目录不一致"))
	}
	if versionErr == nil && d.version != "" && d.version != version {
		versionErr = errors.New("旧启动器指定版本与 install.json 不一致")
	}
	port, err := strconv.Atoi(d.port)
	if err != nil || port < 1024 || port > 65535 || strconv.Itoa(port) != d.port {
		err = errors.New("旧启动器端口无效，须为 1024 至 65535")
	} else {
		c.Port = port
	}
	if !profileName.MatchString(d.profile) || strings.EqualFold(d.profile, "desktop") {
		err = errors.Join(err, errors.New("旧启动器 profile 无效或为 desktop"))
	} else {
		c.Profile = d.profile
	}
	if e := checkPath(d.data, true); e != nil {
		return c, errors.Join(versionErr, err, fmt.Errorf("旧数据目录无效：%w", e))
	}
	if under(d.data, home) || under(d.data, root) || (under(root, d.data) && d.data != filepath.Join(root, "dsh-home")) {
		return c, errors.Join(versionErr, err, errors.New("旧数据目录与管理根或用户主目录重叠"))
	}
	c.Data = d.data
	if bytes.HasPrefix(raw, []byte("#!/bin/sh\n# Local instance:")) {
		c.PrimaryRuntime = filepath.Join(c.Data, "dsh-runtimes", "dsh-primary-runtime")
	}
	if c.Profile != "" {
		if e := checkPath(filepath.Join(c.ProfilePath(), "package.json"), false); e != nil {
			err = errors.Join(err, fmt.Errorf("无法确认旧 profile：%w", e))
		}
	}
	return c, errors.Join(versionErr, err, checkState(c), checkUnits(home, c))
}

func under(dir, path string) bool {
	return path == dir || strings.HasPrefix(path, dir+"/")
}

// Bash 没有记录目录移动或链接目标；不能清理、展开或替换原路径来猜测归属。
func checkPath(path string, dir bool) error {
	if !filepath.IsAbs(path) || path == "/" || filepath.Clean(path) != path || !utf8.ValidString(path) || strings.ContainsAny(path, "\x00\r\n") {
		return errors.New("须使用规范绝对路径")
	}
	resolved, err := filepath.EvalSymlinks(path)
	if err != nil {
		return err
	}
	if resolved != path {
		return fmt.Errorf("路径含符号链接：%s", path)
	}
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if dir && !info.IsDir() || !dir && !info.Mode().IsRegular() {
		return fmt.Errorf("路径类型不符：%s", path)
	}
	return nil
}

func readFile(path string) ([]byte, error) {
	if err := checkPath(path, false); err != nil {
		return nil, err
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	const limit = 1 << 20
	b, err := io.ReadAll(io.LimitReader(f, limit+1))
	if len(b) > limit {
		return nil, fmt.Errorf("文件过大，无法核验：%s", path)
	}
	return b, err
}

func installed(c instance.Config) (string, error) {
	b, err := readFile(filepath.Join(c.Root, "install.json"))
	if err != nil {
		return "", err
	}
	// install.sh 写 version 和 source；update.sh 只写 version。拒绝重复键及未知字段。
	invalid := errors.New("旧 install.json 格式、来源或版本未获确认")
	dec := json.NewDecoder(bytes.NewReader(b))
	if start, err := dec.Token(); err != nil || start != json.Delim('{') {
		return "", invalid
	}
	fields := map[string]string{}
	for dec.More() {
		key, err := dec.Token()
		if err != nil || key != "version" && key != "source" {
			return "", invalid
		}
		var value string
		if dec.Decode(&value) != nil || value == "" || fields[key.(string)] != "" {
			return "", invalid
		}
		fields[key.(string)] = value
	}
	if end, err := dec.Token(); err != nil || end != json.Delim('}') || dec.Decode(new(any)) != io.EOF {
		return "", invalid
	}
	switch fields["source"] {
	case "", "https://registry.npmjs.org/" + dsh.Package, "registry.npmjs.org", "registry.npmmirror.com":
	default:
		return "", invalid
	}
	version := fields["version"]
	if !dsh.Supported(version) {
		return "", invalid
	}
	pkg := filepath.Join(c.Runtime(), "node_modules", dsh.Package, "package.json")
	if err := checkPath(pkg, false); err != nil {
		return "", err
	}
	entry, err := dsh.Entry(c.Runtime(), version)
	if err != nil {
		return "", fmt.Errorf("旧私有 runtime 与 install.json 不符：%w", err)
	}
	if err := checkPath(entry, false); err != nil {
		return "", err
	}
	return version, nil
}
