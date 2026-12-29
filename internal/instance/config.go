// Package instance 管理实例描述；读取配置不会创建目录或启动 DSH。
package instance

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
)

const Pin = "0.3.0-rc.5"

// Config 只保存可公开描述的运行上下文，不保存进程环境和凭据。
type Config struct {
	Schema  int    `json:"schema_version"`
	Root    string `json:"root"`
	Data    string `json:"data_home"`
	Profile string `json:"profile"`
	Port    int    `json:"port"`
	Version string `json:"version"`
	Node    string `json:"node"`
}

func (c Config) File() string        { return filepath.Join(c.Root, "instance.json") }
func (c Config) Runtime() string     { return filepath.Join(c.Root, "runtime") }
func (c Config) State() string       { return filepath.Join(c.Root, "run", "go.json") }
func (c Config) Log() string         { return filepath.Join(c.Root, "logs", "manager.log") }
func (c Config) Address() string     { return "127.0.0.1:" + strconv.Itoa(c.Port) }
func (c Config) ProfilePath() string { return filepath.Join(c.Data, "profiles", c.Profile) }

// 解析最近存在的父目录，防止通过符号链接把尚未创建的路径放进受保护目录。
func canonical(path string) (string, error) {
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n\x00") {
		return "", errors.New("目录必须是绝对路径")
	}
	path = filepath.Clean(path)
	var suffix string
	for {
		_, err := os.Lstat(path)
		if err == nil {
			p, err := filepath.EvalSymlinks(path)
			if err != nil {
				return "", err
			}
			return filepath.Join(p, suffix), nil
		}
		if !errors.Is(err, os.ErrNotExist) || path == filepath.Dir(path) {
			return "", err
		}
		suffix = filepath.Join(filepath.Base(path), suffix)
		path = filepath.Dir(path)
	}
}
func contains(root, path string) bool {
	return root == path || strings.HasPrefix(path, root+string(os.PathSeparator))
}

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

func (c Config) Owner() string { return filepath.Join(c.Data, ".dsh-web-cli-owner.json") }

// 绑定首次安装的数据根，防止目录被替换后把另一实例的数据当成空白安装。
func (c Config) CheckLayout() error {
	for _, dir := range []string{c.Root, c.Data, filepath.Dir(c.Log()), filepath.Dir(c.State()), filepath.Join(c.Root, "work")} {
		if err := PrivateDir(dir); err != nil {
			return err
		}
	}
	var owner Config
	raw, err := os.ReadFile(c.Owner())
	if err != nil {
		return fmt.Errorf("不能核验数据目录归属，拒绝启动：%w", err)
	}
	if json.Unmarshal(raw, &owner) != nil || owner != c {
		return errors.New("数据目录归属与安装配置不符")
	}
	return nil
}

// Load 对已有实例拒绝隐式改址。调用方可在产生副作用前区分未安装和配置冲突。
func Load(portOverride string) (Config, bool, error) {
	var c Config
	home, err := os.UserHomeDir()
	if err != nil {
		return c, false, err
	}
	home, err = canonical(home)
	if err != nil {
		return c, false, err
	}
	root, err := canonical(cmp.Or(os.Getenv("DSH_WEB_HOME"), filepath.Join(home, ".local/share/dsh-web-cli-go")))
	if err != nil {
		return c, false, err
	}
	desktop, err := canonical(filepath.Join(home, ".dsh"))
	if errors.Is(err, os.ErrNotExist) {
		desktop = filepath.Join(home, ".dsh")
	} else if err != nil {
		return c, false, err
	}
	if root == filepath.Dir(root) || contains(root, home) || root == filepath.Join(home, ".local") || contains(desktop, root) {
		return c, false, errors.New("管理器目录不得使用系统根、用户目录或桌面数据目录")
	}
	c = Config{Schema: 1, Root: root, Data: filepath.Join(root, "dsh-home"), Profile: "web", Port: 7788, Version: Pin}
	raw, err := os.ReadFile(c.File())
	installed := err == nil
	if installed {
		if err := PrivateDir(root); err != nil {
			return c, false, err
		}
		var saved Config
		if err := json.Unmarshal(raw, &saved); err != nil || saved.Schema != 1 || saved.Root != root || !filepath.IsAbs(saved.Node) || saved.Version == "" {
			return c, false, errors.New("实例描述无效或已移动，拒绝操作")
		}
		c = saved
	} else if !errors.Is(err, os.ErrNotExist) {
		return c, false, err
	}
	original := c
	c.Profile = cmp.Or(os.Getenv("DSH_WEB_PROFILE"), c.Profile)
	c.Version = cmp.Or(os.Getenv("DSH_WEB_VERSION"), c.Version)
	c.Data, err = canonical(cmp.Or(os.Getenv("DSH_WEB_DSH_HOME"), c.Data))
	if err != nil {
		return c, false, err
	}
	if contains(desktop, c.Data) || c.Data == filepath.Dir(c.Data) || contains(c.Data, home) || contains(c.Data, root) || (contains(root, c.Data) && c.Data != filepath.Join(root, "dsh-home")) {
		return c, false, errors.New("数据目录与管理器目录重叠或不安全")
	}
	if c.Profile != "web" {
		return c, false, errors.New("预览版仅支持内置 web profile")
	}
	if port := cmp.Or(portOverride, os.Getenv("DSH_WEB_PORT")); port != "" {
		c.Port, err = strconv.Atoi(port)
	}
	if err != nil || c.Port < 1024 || c.Port > 65535 {
		return c, false, errors.New("端口须为 1024 至 65535")
	}
	if installed && c != original {
		return c, false, errors.New("配置冲突：数据目录、profile、端口或版本与已安装实例不同；请清除临时覆盖，不能隐式切换实例")
	}
	return c, installed, nil
}

// CreateJSON 在同一个目录中原子创建文件，目标已存在时绝不替换。
func CreateJSON(path string, value any) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".pending-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	encErr := json.NewEncoder(f).Encode(value)
	if err := errors.Join(encErr, f.Sync(), f.Close()); err != nil {
		return err
	}
	return os.Link(f.Name(), path)
}

func EmptyOrMissing(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("目录非空，预览版不会接管或覆盖：%s", dir)
	}
	return PrivateDir(dir)
}
