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
	t.Logf("DSH %s：全新安装、认证、重启、凭据轮换、端口释放通过", status.Version)
}
