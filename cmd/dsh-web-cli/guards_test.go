package main

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/shkey/dsh-web-cli/internal/manager"
)

func TestChangedIdentityCannotStop(t *testing.T) {
	c := testInstance(t)
	ctx := t.Context()
	if err := manager.Start(ctx, c); err != nil {
		t.Fatal(err)
	}
	raw, err := os.ReadFile(c.State())
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := os.WriteFile(c.State(), raw, 0600); err != nil {
			t.Error(err)
		}
		if err := manager.Stop(ctx, c); err != nil {
			t.Error(err)
		}
	}()
	for _, key := range []string{"pid", "supervisor_pid"} {
		var state map[string]any
		if err := json.Unmarshal(raw, &state); err != nil {
			t.Fatal(err)
		}
		state[key] = state[key].(float64) + 1
		bad, err := json.Marshal(state)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(c.State(), bad, 0600); err != nil {
			t.Fatal(err)
		}
		if manager.Stop(ctx, c) == nil {
			t.Fatalf("未拒绝 %s 冲突", key)
		}
		if err := os.WriteFile(c.State(), raw, 0600); err != nil {
			t.Fatal(err)
		}
		if st, err := manager.Inspect(ctx, c); err != nil || st.State != "web_ready" {
			t.Fatalf("错误请求影响了真实 Host：%v %s", err, st.State)
		}
	}
}

func TestConcurrentStart(t *testing.T) {
	c := testInstance(t)
	ctx := t.Context()
	defer func() {
		if err := manager.Stop(ctx, c); err != nil {
			t.Error(err)
		}
	}()
	var wg sync.WaitGroup
	for range 6 {
		wg.Go(func() { _ = manager.Start(ctx, c) })
	}
	wg.Wait()
	if st, err := manager.Inspect(ctx, c); err != nil || st.State != "web_ready" {
		t.Fatalf("没有可用实例：%s %v", st.State, err)
	}
	b, err := os.ReadFile(c.Log())
	if err != nil {
		t.Fatal(err)
	}
	if count := strings.Count(string(b), "host_started"); count != 1 {
		t.Fatalf("创建了 %d 个 Host", count)
	}
}

func TestDoctorRejectsImpossibleInstall(t *testing.T) {
	testInstance(t)
	t.Setenv("DSH_WEB_HOME", filepath.Join(os.Getenv("HOME"), "fresh"))
	t.Setenv("DSH_WEB_VERSION", "0.0.0")
	if err := execute(t.Context(), []string{"doctor"}); err == nil {
		t.Fatal("doctor 放行了未支持版本")
	}
}

func TestInvalidInstallFlags(t *testing.T) {
	testInstance(t)
	for _, args := range [][]string{{"help", "--typo"}, {"install", "--port="}, {"install", "--no-autostart=false"}} {
		if err := execute(t.Context(), args); !errors.Is(err, errUsage) {
			t.Errorf("未拒绝 %q：%v", args, err)
		}
	}
}

func TestRestartPreservesLiveHostOnPreflightFailure(t *testing.T) {
	c := testInstance(t)
	ctx := t.Context()
	if err := manager.Start(ctx, c); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if err := manager.Stop(ctx, c); err != nil {
			t.Error(err)
		}
	}()
	if err := os.Rename(c.Owner(), c.Owner()+".backup"); err != nil {
		t.Fatal(err)
	}
	if execute(ctx, []string{"restart"}) == nil {
		t.Fatal("不应重启归属未知的实例")
	}
	st, err := manager.Inspect(ctx, c)
	if err != nil || !st.Running || st.State != "degraded" || st.Reason != "layout_changed" {
		t.Fatalf("预检失败后运行状态：%+v %v", st, err)
	}
	if _, err := manager.URL(ctx, c); err == nil {
		t.Fatal("降级实例不应发放链接")
	}
}

func TestLogRejectsSymlink(t *testing.T) {
	c := testInstance(t)
	if err := os.Symlink(c.File(), c.Log()); err != nil {
		t.Fatal(err)
	}
	if execute(t.Context(), []string{"logs"}) == nil || manager.Start(t.Context(), c) == nil {
		t.Fatal("不应读写链接目标")
	}
}

func TestSupervisorLossBlocksTakeover(t *testing.T) {
	c := testInstance(t)
	// 夹具使用短寿命 Host。仅终止测试直接创建的监管子进程，不向状态中的 PID 发信号。
	t.Setenv("TEST_DSH_SHORT_LIVED", "1")
	cmd := exec.CommandContext(t.Context(), c.Node, "run")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	defer func() {
		if cmd.ProcessState == nil {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()
	ctx, cancel := context.WithTimeout(t.Context(), 6*time.Second)
	defer cancel()
	var status manager.Status
	for ctx.Err() == nil {
		status, _ = manager.Inspect(ctx, c)
		if status.State == "web_ready" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if status.State != "web_ready" {
		t.Fatal("监管进程未就绪")
	}
	raw, err := os.ReadFile(c.State())
	if err != nil {
		t.Fatal(err)
	}
	var state struct{ ID string }
	if err := json.Unmarshal(raw, &state); err != nil || len(state.ID) != 32 {
		t.Fatal("运行记录错误")
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatal(err)
	}
	if err := cmd.Wait(); err == nil {
		t.Fatal("监管进程异常退出未被观察到")
	}
	st, err := manager.Inspect(ctx, c)
	if err == nil || st.State != "unknown" || manager.Start(ctx, c) == nil || manager.Stop(ctx, c) == nil {
		t.Fatal("不应在监管进程丢失后接管或误停")
	}
	// 只清理该模拟监管者创建的短路径套接字。等待模拟 Host 自行关闭监听。
	socketDir := filepath.Join("/tmp", "dsh-web-"+state.ID)
	for _, path := range []string{filepath.Join(socketDir, "control"), socketDir} {
		if err := os.Remove(path); err != nil {
			t.Error(err)
		}
	}
	for ctx.Err() == nil {
		ln, err := net.Listen("tcp4", c.Address())
		if err == nil {
			ln.Close()
			return
		}
		time.Sleep(30 * time.Millisecond)
	}
	t.Fatal("短寿命测试 Host 未退出")
}
