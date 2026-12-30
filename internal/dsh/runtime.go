// Package dsh 集中维护官方发行包的调用、版本和数据格式契约。
package dsh

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

const Package = "@deepseek-ai/dsh"
const Candidate = "0.4.0-rc.2"

// 按已验证的发行顺序排列。未知版本不参与升级判断。
var verified = []string{instance.Pin, "0.4.0-rc.1", Candidate}

func Supported(v string) bool { return slices.Contains(verified, v) }

func Forward(from, to string) bool {
	return Supported(from) && slices.Index(verified, from) < slices.Index(verified, to)
}

func CompareTarget(installed, target string) string {
	i, j := slices.Index(verified, installed), slices.Index(verified, target)
	switch {
	case i < 0 || j < 0:
		return "有未验证版本，不判断升级方向。"
	case i < j:
		return "目标版本较新；不会自动升级。"
	case i > j:
		return "实例版本较新；不会降级。"
	default:
		return "与目标版本相同。"
	}
}

func Registry() (string, error) {
	switch r := strings.TrimSuffix(os.Getenv("DSH_WEB_REGISTRY"), "/"); r {
	case "", "https://registry.npmjs.org":
		return "https://registry.npmjs.org", nil
	case "https://registry.npmmirror.com":
		return r, nil
	default:
		return "", errors.New("不支持该 registry")
	}
}

func Target(ctx context.Context, channel string) (string, error) {
	if channel == "stable" {
		return instance.Pin, nil
	}
	if channel != "next" && channel != "alpha" && channel != "latest" {
		return "", errors.New("通道必须为 stable、latest、next 或 alpha")
	}
	registry, err := Registry()
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, "GET", registry+"/@deepseek-ai%2fdsh/"+channel, nil)
	if err != nil {
		return "", err
	}
	client := &http.Client{Timeout: 10 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return "", fmt.Errorf("registry 查询失败：%w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != 200 {
		return "", fmt.Errorf("registry 返回 HTTP %d", res.StatusCode)
	}
	var pkg struct{ Name, Version string }
	if json.NewDecoder(io.LimitReader(res.Body, 2<<20)).Decode(&pkg) != nil || pkg.Name != Package || !regexp.MustCompile(`^[0-9]+\.[0-9]+\.[0-9]+([-+][0-9A-Za-z.+-]+)?$`).MatchString(pkg.Version) {
		return "", errors.New("无法识别 registry 元数据")
	}
	return pkg.Version, nil
}

func NodeVersionOK(v string) bool {
	v = strings.TrimPrefix(strings.TrimSpace(v), "v")
	parts := strings.Split(v, ".")
	if len(parts) != 3 {
		return false
	}
	var nums [3]int
	for i, s := range parts {
		n, err := strconv.Atoi(s)
		if err != nil || n < 0 || strconv.Itoa(n) != s {
			return false
		}
		nums[i] = n
	}
	return nums[0] == 24 && slices.Compare(nums[:], []int{24, 22, 3}) >= 0 || slices.Compare(nums[:], []int{26, 13, 1}) >= 0
}

func Node(ctx context.Context, path string) (string, error) {
	var err error
	if path == "" {
		path = os.Getenv("DSH_WEB_NODE")
	}
	if path == "" {
		path, err = exec.LookPath("node")
		if err != nil {
			return "", errors.New("未找到 Node，请先安装兼容版本")
		}
		path, err = filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
	}
	if !filepath.IsAbs(path) || strings.ContainsAny(path, "\r\n\x00") {
		return "", errors.New("Node 入口必须是绝对路径")
	}
	ctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, path, "--version").Output()
	if err != nil {
		return "", fmt.Errorf("Node 不可用：%w", err)
	}
	if !NodeVersionOK(string(out)) {
		return "", errors.New("需要 Node ^24.22.3 或 >=26.13.1")
	}
	return path, nil
}

func Entry(runtime, version string) (string, error) {
	if !Supported(version) {
		return "", errors.New("未验证的 DSH 版本")
	}
	dir := filepath.Join(runtime, "node_modules", Package)
	b, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return "", err
	}
	var pkg struct {
		Name, Version string
		Bin           map[string]string
	}
	if json.Unmarshal(b, &pkg) != nil || pkg.Name != Package || pkg.Version != version || pkg.Bin["dsh"] != "lib/bin.js" {
		return "", errors.New("DSH 包名、版本或 bin.dsh 入口与预期不符")
	}
	entry := filepath.Join(dir, pkg.Bin["dsh"])
	resolved, err := filepath.EvalSymlinks(entry)
	if err != nil {
		return "", err
	}
	rel, err := filepath.Rel(runtime, resolved)
	if err != nil || !filepath.IsLocal(rel) {
		return "", errors.New("DSH 入口超出私有 runtime")
	}
	info, err := os.Stat(entry)
	if err != nil || !info.Mode().IsRegular() {
		return "", errors.New("DSH 入口不是普通文件")
	}
	return entry, nil
}

// 仅为已知的默认 JSON 后端预检。存在未知的存储代时不得启动。
func DataCheck(c instance.Config) error {
	if !Supported(c.Version) {
		return errors.New("未知 DSH 版本，无法判定存储兼容性")
	}
	for _, name := range []string{"workspace", "schedule"} {
		path := filepath.Join(c.Data, "storages", name+".json")
		f, err := os.Open(path)
		if errors.Is(err, os.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		var storage struct {
			Unit struct {
				Name    string
				Version int
			}
		}
		dec := json.NewDecoder(f)
		err = dec.Decode(&storage)
		if err == nil && dec.Decode(new(any)) != io.EOF {
			err = errors.New("存储存在尾随内容")
		}
		err = errors.Join(err, f.Close())
		if err != nil || storage.Unit.Name != name || storage.Unit.Version < 2 || storage.Unit.Version > 3 {
			return fmt.Errorf("%s 存储格式未知，未启动", name)
		}
		if storage.Unit.Version == 3 && c.Version == instance.Pin {
			return fmt.Errorf("%s v3 不能由 %s 打开，拒绝降级", name, c.Version)
		}
	}
	return nil
}

func Command(c instance.Config, entry string) *exec.Cmd {
	cmd := exec.Command(c.Node, entry, "--profile", c.Profile, "--no-open", "--host", "127.0.0.1", "--port", strconv.Itoa(c.Port))
	cmd.Dir = filepath.Join(c.Root, "work")
	if c.WorkDir != "" {
		cmd.Dir = c.WorkDir
	}
	cmd.Env = append(cmd.Environ(), "DSH_HOME="+c.Data, "NO_COLOR=1", "PATH="+filepath.Dir(c.Node)+string(os.PathListSeparator)+os.Getenv("PATH"))
	if c.PrimaryRuntime != "" {
		cmd.Env = append(cmd.Env, "DSH_PRIMARY_RUNTIME="+c.PrimaryRuntime)
	}
	if c.Schema == instance.LegacyAdoption {
		cmd.Env = append(cmd.Env, "DSH_WEB_HOME="+c.Root, "DSH_WEB_DSH_HOME="+c.Data, "DSH_WEB_PROFILE="+c.Profile, "DSH_WEB_PORT="+strconv.Itoa(c.Port), "DSH_WEB_VERSION="+c.Version, "DSH_WEB_AUTOUPDATE=0")
	}
	return cmd
}
