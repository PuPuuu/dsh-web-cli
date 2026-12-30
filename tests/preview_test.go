package tests

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/cookiejar"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// TestPreview 是显式开启的发行包验收。只使用临时 HOME，不继承用户账号、代理或 npm 凭据。
func TestPreview(t *testing.T) {
	bin := os.Getenv("DSH_TEST_BINARY")
	if bin == "" {
		t.Skip("设置 DSH_TEST_BINARY 为本机解包的绝对路径后才会安装官方 DSH")
	}
	if !filepath.IsAbs(bin) {
		t.Fatal("请使用绝对路径")
	}
	home := t.TempDir()
	root := filepath.Join(home, "Go 实例")
	env := []string{"HOME=" + home, "TMPDIR=" + home, "PATH=" + os.Getenv("PATH"), "DSH_WEB_HOME=" + root, "DSH_TELEMETRY_DISABLED=1"}
	if node := os.Getenv("DSH_TEST_PRIVATE_NODE"); node != "" {
		if !filepath.IsAbs(node) {
			t.Fatal("私有 Node 必须为绝对路径")
		}
		env = append(env, "DSH_WEB_NODE="+node, "PATH=/nonexistent")
	}
	if cache := os.Getenv("DSH_TEST_NPM_CACHE"); cache != "" {
		env = append(env, "npm_config_cache="+cache, "npm_config_offline=true")
	}
	if version := os.Getenv("DSH_TEST_VERSION"); version != "" {
		env = append(env, "DSH_WEB_VERSION="+version)
	}
	run := func(args ...string) ([]byte, error) {
		t.Helper()
		ctx, cancel := context.WithTimeout(t.Context(), 11*time.Minute)
		defer cancel()
		cmd := exec.CommandContext(ctx, bin, args...)
		cmd.Env = env
		cmd.Dir = home
		return cmd.Output()
	}
	must := func(args ...string) []byte {
		t.Helper()
		out, err := run(args...)
		if err != nil {
			t.Fatalf("%s 失败：%v", args[0], err)
		}
		if args[0] != "url" && bytes.Contains(out, []byte("?token=")) {
			t.Fatal("发现登录凭据泄露")
		}
		return out
	}
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := ln.Addr().(*net.TCPAddr).Port
	ln.Close()
	env = append(env, fmt.Sprintf("DSH_WEB_PORT=%d", port))
	must("doctor")
	defer func() {
		if _, err := os.Stat(filepath.Join(root, "instance.json")); err == nil {
			if _, err := run("stop"); err != nil {
				t.Errorf("临时实例未正常停止：%v", err)
			}
		}
	}()
	must("install", "--no-autostart", "--port", fmt.Sprint(port))
	var status struct {
		Running     bool
		Supervisor  int      `json:"supervisor"`
		PID         int      `json:"pid"`
		ReasonCodes []string `json:"reason_codes"`
		WebReady    bool     `json:"web_ready"`
		Port        int
		Version     string `json:"running_version"`
	}
	statusRaw := must("status", "--json")
	if err := json.Unmarshal(statusRaw, &status); err != nil || status.Port != port || !status.Running || !status.WebReady || status.Version == "" {
		t.Fatal("启动状态不符合契约")
	}
	if status.Supervisor < 2 || status.PID < 2 || status.Supervisor == status.PID || status.ReasonCodes == nil || len(status.ReasonCodes) != 0 {
		t.Fatal("运行身份或诊断字段不符合契约")
	}
	if want := os.Getenv("DSH_TEST_VERSION"); want != "" && want != status.Version {
		t.Fatal("未运行指定的 DSH 版本")
	}
	must("doctor")
	login := strings.TrimSpace(string(must("url", "--raw")))
	origin := fmt.Sprintf("http://127.0.0.1:%d/", port)
	if !strings.HasPrefix(login, origin+"?token=") {
		t.Fatal("登录地址不是当前实例")
	}
	jar, err := cookiejar.New(nil)
	if err != nil {
		t.Fatal(err)
	}
	client := http.Client{Jar: jar, Transport: &http.Transport{DisableKeepAlives: true}, Timeout: 5 * time.Second, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get(login)
	if err != nil {
		t.Fatal("登录请求失败，隐藏含凭据的请求地址")
	}
	res.Body.Close()
	if (res.StatusCode != 302 && res.StatusCode != 303) || len(jar.Cookies(res.Request.URL)) == 0 {
		t.Fatal("未换得登录 cookie")
	}
	res, err = client.Get(origin)
	if err != nil {
		t.Fatal(err)
	}
	page, err := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	res.Body.Close()
	if err != nil || res.StatusCode != 200 || !bytes.Contains(bytes.ToLower(page), []byte("<html")) {
		t.Fatal("认证后未返回 HTML")
	}
	must("restart")
	if strings.TrimSpace(string(must("url", "--raw"))) == login {
		t.Fatal("重启后登录链接未更新")
	}
	must("logs")
	must("stop")
	if _, err := run("status", "--json"); err == nil {
		t.Fatal("停止后 status 应当返回非零")
	}
	if conn, err := net.DialTimeout("tcp4", fmt.Sprintf("127.0.0.1:%d", port), time.Second); err == nil {
		conn.Close()
		t.Fatal("测试端口仍有监听")
	}
	if os.Getenv("DSH_TEST_METRICS") == "1" {
		measure(t, root, env, must)
	}
	if target := os.Getenv("DSH_TEST_UPGRADE"); target != "" {
		if status.Version != "0.3.0-rc.5" {
			t.Fatal("迁移夹具需要 v2 源版本")
		}
		workspace := filepath.Join(home, "workspace example")
		if err := os.Mkdir(workspace, 0700); err != nil {
			t.Fatal(err)
		}
		fixture := fmt.Sprintf(`{"unit":{"name":"workspace","version":2},"global":{"initialized":true,"workspaceIds":["sample"],"archivedSessionIds":[],"pinnedSessionIds":[]},"tables":{"workspaces":{"sample":{"path":%q,"title":"Fixture","sessionIds":[],"createdAt":"2026-12-28T00:00:00.000Z","updatedAt":"2026-12-28T00:00:00.000Z"}}}}`, workspace)
		storage := func(dir string) string {
			if dir == root {
				return filepath.Join(home, ".dsh", "storages", "workspace.json")
			}
			return filepath.Join(dir, "dsh-home", "storages", "workspace.json")
		}
		if err := os.WriteFile(storage(root), []byte(fixture), 0600); err != nil {
			t.Fatal(err)
		}
		snap := filepath.Join(home, "snapshot")
		dst := filepath.Join(home, "candidate")
		restored := filepath.Join(home, "restored")
		for _, mode := range []string{"--dry-run", "--apply"} {
			must("upgrade", "--to", target, "--backup", snap, "--dest", dst, mode)
			if mode == "--dry-run" {
				for _, p := range []string{snap, dst} {
					if _, err := os.Lstat(p); !os.IsNotExist(err) {
						t.Fatal("预检产生了副作用")
					}
				}
			}
		}
		must("verify", "--from", snap)
		must("restore", "--from", snap, "--dest", restored, "--apply")
		for _, pair := range [][2]string{{dst, target}, {restored, status.Version}, {root, status.Version}} {
			env = append(env, "DSH_WEB_HOME="+pair[0], "DSH_WEB_VERSION="+pair[1])
			must("start")
			if err := json.Unmarshal(must("status", "--json"), &status); err != nil || status.Version != pair[1] || !status.WebReady {
				t.Fatal("副本验证失败")
			}
			must("stop")
			b, err := os.ReadFile(storage(pair[0]))
			if err != nil {
				t.Fatal(err)
			}
			var data struct {
				Unit   struct{ Version int }
				Tables struct {
					Workspaces   map[string]struct{ Title, Path, DefaultEnvironmentID string }
					Environments map[string]struct{ Resources []struct{ Path string } }
				}
			}
			if json.Unmarshal(b, &data) != nil || data.Tables.Workspaces["sample"].Title != "Fixture" {
				t.Fatal("工作区 ID 或标题丢失")
			}
			ws := data.Tables.Workspaces["sample"]
			if pair[0] == dst {
				res := data.Tables.Environments[ws.DefaultEnvironmentID].Resources
				if data.Unit.Version != 3 || ws.DefaultEnvironmentID == "" || len(res) != 1 || res[0].Path != workspace {
					t.Fatal("v3 环境关联错误")
				}
			} else if data.Unit.Version != 2 || ws.Path != workspace {
				t.Fatal("源或恢复副本的 v2 工作区被改写")
			}
		}
		t.Log("非空工作区 v2 → v3、ID 和环境关联通过")
		t.Log("旁路升级、验证快照、恢复及源实例回读通过")
	}
	t.Logf("DSH %s：全新安装、认证、重启、凭据轮换、端口释放通过", status.Version)
}
