package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/manager"
)

// 只在测试程序中用自身代替 Node 和 Host，覆盖真实子进程、管道、端口、信号及 Unix socket。
func TestMain(m *testing.M) {
	if len(os.Args) > 1 && os.Getenv("TEST_DSH_SUBPROCESS") == "1" {
		switch {
		case os.Args[1] == "run":
			main()
			return
		case os.Args[1] == "--version":
			fmt.Println("v24.22.3")
			return
		case filepath.Base(os.Args[1]) == "bin.js":
			if os.Getenv("TEST_DSH_WAIT") == "1" {
				time.Sleep(15 * time.Second)
				os.Exit(5)
			}
			port := os.Args[len(os.Args)-1]
			ln, err := net.Listen("tcp4", "127.0.0.1:"+port)
			if err != nil {
				os.Exit(3)
			}
			fmt.Printf("dsh web: http://127.0.0.1:%s/?token=TEST_ONLY_%d\n", port, os.Getpid())
			fmt.Println("此原始输出不得写入管理日志")
			if os.Getenv("TEST_DSH_STORAGE_ERROR") == "1" {
				fmt.Println("workspace: StorageError: unit workspace")
			}
			if os.Getenv("TEST_DSH_SHORT_LIVED") == "1" {
				time.AfterFunc(1200*time.Millisecond, func() { os.Exit(0) })
			}
			var requests atomic.Int32
			handler := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if requests.Add(1) == 2 && os.Getenv("TEST_DSH_DELAY_SECOND") == "1" {
					<-r.Context().Done()
					if err := os.WriteFile("test-timeout", nil, 0600); err != nil {
						os.Exit(6)
					}
					return
				}
				w.WriteHeader(http.StatusUnauthorized)
			})
			if err := http.Serve(ln, handler); err != nil {
				os.Exit(4)
			}
		}
	}
	os.Exit(m.Run())
}

func testInstance(t *testing.T) instance.Config {
	t.Helper()
	t.Setenv("TEST_DSH_SUBPROCESS", "1")
	t.Setenv("GORACE", "atexit_sleep_ms=0")
	for _, k := range []string{"HOME", "PROFILE", "PORT", "DSH_HOME", "VERSION", "NODE", "REGISTRY", "CHANNEL", "AUTOUPDATE"} {
		t.Setenv("DSH_WEB_"+k, "")
	}
	t.Setenv("HOME", t.TempDir())
	t.Setenv("DSH_HOME", "")
	t.Setenv("DSH_WEB_HOME", filepath.Join(os.Getenv("HOME"), "Go 实例"))
	ln, err := net.Listen("tcp4", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	// 旧版夹具继续覆盖 v0.1.0 的独立目录，不污染后续切换到的其他管理根。
	t.Setenv("DSH_WEB_DSH_HOME", filepath.Join(os.Getenv("DSH_WEB_HOME"), "dsh-home"))
	c, _, err := instance.Load(fmt.Sprint(ln.Addr().(*net.TCPAddr).Port))
	t.Setenv("DSH_WEB_DSH_HOME", "")
	if err != nil {
		t.Fatal(err)
	}
	c.Node, err = os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	pkg := filepath.Join(c.Runtime(), "node_modules", dsh.Package)
	for _, dir := range []string{c.Data, filepath.Join(c.Root, "work"), filepath.Dir(c.State()), filepath.Dir(c.Log()), filepath.Join(pkg, "lib")} {
		if err := os.MkdirAll(dir, 0700); err != nil {
			t.Fatal(err)
		}
	}
	if err := instance.CreateJSON(c.Owner(), c); err != nil {
		t.Fatal(err)
	}
	if err := instance.CreateJSON(c.File(), c); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "package.json"), []byte(`{"name":"@deepseek-ai/dsh","version":"0.3.0-rc.5","bin":{"dsh":"lib/bin.js"}}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(pkg, "lib", "bin.js"), nil, 0600); err != nil {
		t.Fatal(err)
	}
	return c
}

func TestCancelWhileStarting(t *testing.T) {
	c := testInstance(t)
	t.Setenv("TEST_DSH_WAIT", "1")
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- manager.Start(ctx, c) }()
	deadline := time.After(8 * time.Second)
	for {
		if _, err := os.Stat(c.State()); err == nil {
			break
		}
		select {
		case err := <-done:
			t.Fatalf("启动过早结束：%v", err)
		case <-deadline:
			t.Fatal("未收到启动记录")
		case <-time.After(10 * time.Millisecond):
		}
	}
	cancel()
	select {
	case err := <-done:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("未报告取消：%v", err)
		}
	case <-deadline:
		t.Fatal("取消未唤醒握手")
	}
	for {
		_, err := os.Stat(c.State())
		if os.IsNotExist(err) {
			break
		}
		select {
		case <-deadline:
			t.Fatal("取消后仍残留运行记录")
		case <-time.After(10 * time.Millisecond):
		}
	}
	if err := manager.Stop(t.Context(), c); err != nil {
		t.Fatal(err)
	}
}

func TestManualLifecycle(t *testing.T) {
	c := testInstance(t)
	ctx := t.Context()
	defer func() {
		if err := manager.Stop(ctx, c); err != nil {
			t.Error(err)
		}
	}()
	var oldURL string
	for range 2 {
		if err := execute(ctx, []string{"start"}); err != nil {
			t.Fatal(err)
		}
		st, err := manager.Inspect(ctx, c)
		if err != nil || !st.WebReady || !st.Running || st.Ready != nil || st.PID == nil {
			t.Fatalf("状态 %+v %v", st, err)
		}
		u, err := manager.URL(ctx, c)
		if err != nil || u == oldURL || !strings.Contains(u, "?token=TEST_ONLY_") {
			t.Fatal("本轮登录入口错误")
		}
		oldURL = u
		if err := manager.Start(ctx, c); err != nil {
			t.Fatal(err)
		}
		if err := manager.Stop(ctx, instance.Config{Root: c.Root, Data: c.Data, Port: c.Port + 1}); err == nil {
			t.Fatal("接受了不匹配的停止请求")
		}
		if err := execute(ctx, []string{"stop"}); err != nil {
			t.Fatal(err)
		}
		if _, err := manager.URL(ctx, c); !errors.Is(err, manager.ErrStopped) {
			t.Fatalf("停止后仍能读取凭据：%v", err)
		}
	}
	raw, err := os.ReadFile(c.Log())
	if err != nil || strings.Contains(string(raw), "token") || strings.Contains(string(raw), "原始输出") {
		t.Fatal("日志未隔离")
	}
}
func TestBrokenWorkspaceRefusesSuccess(t *testing.T) {
	c := testInstance(t)
	t.Setenv("TEST_DSH_STORAGE_ERROR", "1")
	defer manager.Stop(t.Context(), c)
	if err := manager.Start(t.Context(), c); err == nil || !strings.Contains(err.Error(), "workspace_unavailable") {
		t.Fatalf("不应仅依据 401 报就绪：%v", err)
	}
}
func TestUnknownStateDoesNotSignal(t *testing.T) {
	c := testInstance(t)
	if err := os.WriteFile(c.State(), []byte(`{"pid":123}`), 0600); err != nil {
		t.Fatal(err)
	}
	if err := manager.Stop(t.Context(), c); err == nil {
		t.Fatal("状态无效时不得停止")
	}
	if err := manager.Start(t.Context(), c); err == nil {
		t.Fatal("状态无效时不得接管")
	}
}
func TestForeignListener(t *testing.T) {
	c := testInstance(t)
	ln, err := net.Listen("tcp4", c.Address())
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	if err := manager.Start(t.Context(), c); err == nil {
		t.Fatal("端口已占用")
	}
	conn, err := net.DialTimeout("tcp4", c.Address(), time.Second)
	if err != nil {
		t.Fatal(err)
	}
	conn.Close()
}
func TestRejectOptions(t *testing.T) {
	for _, args := range [][]string{{"status", "--typo"}, {"install", "--autostart"}, {"url", "--raw", "other"}, {"stop", "--force"}} {
		if !errors.Is(execute(t.Context(), args), errUsage) {
			t.Fatalf("未知参数未拒绝：%v", args)
		}
	}
}
