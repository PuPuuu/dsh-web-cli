// Package instance 管理实例描述；读取配置不会创建目录或启动 DSH。
package instance

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

const Pin = "0.3.0-rc.5"

const (
	DefaultPort      = 3080
	LegacyAdoption   = 2
	OfficialAdoption = 3
)

func (c Config) Adopted() bool { return c.Schema == LegacyAdoption || c.Schema == OfficialAdoption }

// OfficialHome 遵循上游的 DSH_HOME 和 ~/.dsh 解析顺序。只用于新装和诊断，不能重定向已保存的实例。
func OfficialHome() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	p := os.Getenv("DSH_HOME")
	switch {
	case strings.TrimSpace(p) == "":
		p = filepath.Join(home, ".dsh")
	case p == "~":
		p = home
	case strings.HasPrefix(p, "~/"), strings.HasPrefix(p, `~\`):
		p = filepath.Join(home, p[2:])
	}
	p, err = filepath.Abs(p)
	if err != nil {
		return "", err
	}
	return canonical(p)
}

// Config 只保存可公开描述的运行上下文，不保存进程环境和凭据。
type Config struct {
	Schema         int    `json:"schema_version"`
	Root           string `json:"root"`
	Data           string `json:"data_home"`
	Profile        string `json:"profile"`
	Port           int    `json:"port"`
	Version        string `json:"version"`
	Node           string `json:"node"`
	LegacyRoot     string `json:"legacy_root,omitempty"`
	PrimaryRuntime string `json:"primary_runtime,omitempty"`
	WorkDir        string `json:"work_dir,omitempty"`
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
	rel, err := filepath.Rel(root, path)
	return err == nil && filepath.IsLocal(rel)
}

// Overlap 检查已规范化的两个路径是否相同或嵌套。
func Overlap(a, b string) bool { return contains(a, b) || contains(b, a) }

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
	return load(os.Getenv("DSH_WEB_HOME"), portOverride, true)
}

// Destination 不继承当前实例指向的目录或版本。只有不存在的同级新目录能接收副本。
func Destination(path string, sources ...string) (string, error) {
	if path == "" {
		return "", errors.New("必须指定新目录的绝对路径")
	}
	dst, err := canonical(path)
	if err != nil {
		return "", err
	}
	for _, src := range sources {
		real, err := canonical(src)
		if err != nil {
			return "", err
		}
		if contains(real, dst) || contains(dst, real) {
			return "", errors.New("目标与源目录或其他输出目录重叠")
		}
	}
	if info, err := os.Stat(filepath.Dir(dst)); err != nil || !info.IsDir() {
		return "", errors.New("目标父目录必须已存在")
	}
	if _, err := os.Lstat(dst); !errors.Is(err, os.ErrNotExist) {
		return "", errors.New("目标必须不存在，不能覆盖")
	}
	for dir := filepath.Dir(dst); dir != filepath.Dir(dir); dir = filepath.Dir(dir) {
		for _, name := range []string{"instance.json", ".dsh-web-cli-owner.json", ".dsh-web-cli-active", ".installing"} {
			if _, err := os.Lstat(filepath.Join(dir, name)); !errors.Is(err, os.ErrNotExist) {
				return "", errors.New("不能在已有实例或数据目录内生成副本")
			}
		}
	}
	if _, _, err := load(dst, "", false); err != nil {
		return "", err
	}
	return dst, nil
}

func load(selected, portOverride string, environment bool) (Config, bool, error) {
	var c Config
	home, err := os.UserHomeDir()
	if err != nil {
		return c, false, err
	}
	home, err = canonical(home)
	if err != nil {
		return c, false, err
	}
	root, err := canonical(cmp.Or(selected, filepath.Join(home, ".local/share/dsh-web-cli-go")))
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
	c = Config{Schema: 1, Root: root, Data: desktop, Profile: "web", Port: DefaultPort, Version: Pin}
	raw, err := os.ReadFile(c.File())
	installed := err == nil
	if installed {
		if err := PrivateDir(root); err != nil {
			return c, false, err
		}
		var saved Config
		if err := json.Unmarshal(raw, &saved); err != nil || (saved.Schema != 1 && !saved.Adopted()) || saved.Root != root || !filepath.IsAbs(saved.Node) || saved.Version == "" {
			return c, false, errors.New("实例描述无效或已移动，拒绝操作")
		}
		if err := saved.validateMode(desktop); err != nil {
			return c, false, err
		}
		c = saved
	} else if !errors.Is(err, os.ErrNotExist) {
		return c, false, err
	}
	if !environment {
		return c, installed, nil
	}
	original := c
	c.Profile = cmp.Or(os.Getenv("DSH_WEB_PROFILE"), c.Profile)
	c.Version = cmp.Or(os.Getenv("DSH_WEB_VERSION"), c.Version)
	if !installed && os.Getenv("DSH_WEB_DSH_HOME") == "" {
		c.Data, err = OfficialHome()
	} else {
		c.Data, err = canonical(cmp.Or(os.Getenv("DSH_WEB_DSH_HOME"), c.Data))
	}
	if err != nil {
		return c, false, err
	}
	if (c.Data != desktop && Overlap(desktop, c.Data)) || c.Data == filepath.Dir(c.Data) || contains(c.Data, home) || contains(c.Data, root) || (contains(root, c.Data) && c.Data != filepath.Join(root, "dsh-home")) {
		return c, false, errors.New("数据目录与管理器目录重叠或不安全")
	}
	if !installed && c.Data == desktop && desktop != filepath.Join(home, ".dsh") {
		return c, false, errors.New("默认 DSH 数据目录是软链接，请先核实实际目录，未自动绑定")
	}
	if c.Profile != "web" && c.Schema != LegacyAdoption {
		return c, false, errors.New("新装仅支持内置 web profile")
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

var ErrNonEmpty = errors.New("目录非空")

func EmptyOrMissing(dir string) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if len(entries) != 0 {
		return fmt.Errorf("%w，不会接管或覆盖：%s", ErrNonEmpty, dir)
	}
	return PrivateDir(dir)
}

// EnsurePrivate 只创建缺失的目录，绝不调整已存在目录的权限。
func EnsurePrivate(path string) error {
	if _, err := os.Lstat(path); !errors.Is(err, os.ErrNotExist) {
		return PrivateDir(path)
	}
	if err := os.MkdirAll(filepath.Dir(path), 0700); err != nil {
		return err
	}
	if err := CreatePrivate(path); err != nil {
		return err
	}
	return PrivateDir(path)
}

var safeProfile = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9._-]*$`)

// 新装和官方目录交接只使用 web；旧版接管另需核验原启动器信息。
func (c Config) validateMode(desktop string) error {
	if c.Schema == 1 || c.Schema == OfficialAdoption {
		if c.LegacyRoot != "" || c.PrimaryRuntime != "" || c.WorkDir != "" {
			return errors.New("不能使用旧版接管字段")
		}
		return nil
	}
	if c.Schema != LegacyAdoption || !safeProfile.MatchString(c.Profile) || strings.EqualFold(c.Profile, "desktop") || !filepath.IsAbs(c.LegacyRoot) || c.LegacyRoot != filepath.Clean(c.LegacyRoot) || contains(c.LegacyRoot, c.Root) || contains(c.Root, c.LegacyRoot) || contains(c.Root, c.Data) || contains(c.Data, c.Root) || contains(c.Data, c.LegacyRoot) || contains(c.LegacyRoot, c.Data) || (contains(desktop, c.Data) && c.Data != desktop) {
		return errors.New("接管描述中的目录或 profile 不符合约束")
	}
	if c.PrimaryRuntime != "" && c.PrimaryRuntime != filepath.Join(c.Data, "dsh-runtimes", "dsh-primary-runtime") {
		return errors.New("接管的主运行目录与旧配置不符")
	}
	if c.WorkDir != "" && (!filepath.IsAbs(c.WorkDir) || filepath.Clean(c.WorkDir) != c.WorkDir || strings.ContainsAny(c.WorkDir, "\r\n\x00")) {
		return errors.New("接管工作目录无效")
	}
	return nil
}

func (c Config) ValidateAdoption() error {
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	desktop, err := canonical(filepath.Join(home, ".dsh"))
	if err != nil {
		return err
	}
	if c.Schema != 2 {
		return errors.New("不是接管实例")
	}
	if err := c.validateMode(desktop); err != nil {
		return err
	}
	if err := PrivateDir(c.Data); err != nil {
		return err
	}
	for _, path := range []string{c.WorkDir, c.PrimaryRuntime, filepath.Join(c.ProfilePath(), "package.json")} {
		if path == "" {
			continue
		}
		resolved, err := filepath.EvalSymlinks(path)
		if err != nil || resolved != path {
			return errors.New("接管路径缺失或含软链接")
		}
		info, err := os.Stat(path)
		if err != nil {
			return err
		}
		if path == filepath.Join(c.ProfilePath(), "package.json") {
			if !info.Mode().IsRegular() {
				return errors.New("需要原 profile 的普通清单文件")
			}
		} else if !info.IsDir() {
			return errors.New("原工作目录或主运行目录不可用")
		}
	}
	return nil
}
