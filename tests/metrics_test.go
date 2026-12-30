package tests

import (
	"context"
	"encoding/json"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
)

// 仅用于一次性 TestPreview 实例。RSS 是各自进程的瞬时采样，不可当作唯一物理内存求和。
func measure(t *testing.T, root string, env []string, must func(...string) []byte) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(root, "instance.json"))
	if err != nil {
		t.Fatal(err)
	}
	var c instance.Config
	if json.Unmarshal(raw, &c) != nil {
		t.Fatal("无法读取临时实例")
	}
	entry, err := dsh.Entry(c.Runtime(), c.Version)
	if err != nil {
		t.Fatal(err)
	}
	rss := func(pid int) int {
		if pid < 2 {
			t.Fatal("无效 PID")
		}
		b, err := exec.CommandContext(t.Context(), "ps", "-o", "rss=", "-p", strconv.Itoa(pid)).Output()
		if err != nil {
			t.Fatal(err)
		}
		n, err := strconv.Atoi(strings.TrimSpace(string(b)))
		if err != nil || n <= 0 {
			t.Fatal("无法测量 RSS")
		}
		return n
	}
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	wait401 := func(ctx context.Context, start time.Time) time.Duration {
		for ctx.Err() == nil {
			res, err := client.Get("http://" + c.Address() + "/")
			if err == nil {
				res.Body.Close()
				if res.StatusCode == 401 {
					return time.Since(start)
				}
			}
			time.Sleep(25 * time.Millisecond)
		}
		t.Fatal("等待 401 超时")
		return 0
	}
	// 两条路径都从创建启动命令前开始，观察到首个本机 401 为止，不计浏览器或 npm。
	for i := range 6 {
		managed := i%2 == 1
		func() {
			ctx, cancel := context.WithTimeout(t.Context(), 60*time.Second)
			defer cancel()
			var pid, supervisor int
			start := time.Now()
			if managed {
				cmd := exec.CommandContext(ctx, os.Getenv("DSH_TEST_BINARY"), "start")
				cmd.Dir = filepath.Dir(root)
				cmd.Env = env
				if err := cmd.Start(); err != nil {
					t.Fatal(err)
				}
				defer func() { must("stop") }()
				defer func() {
					if cmd.ProcessState == nil {
						_ = cmd.Wait()
					}
				}()
				defer cancel()
				elapsed := wait401(ctx, start)
				if err := cmd.Wait(); err != nil {
					t.Fatal(err)
				}
				var st struct{ PID, Supervisor int }
				if json.Unmarshal(must("status", "--json"), &st) != nil {
					t.Fatal("状态无效")
				}
				pid, supervisor = st.PID, st.Supervisor
				time.Sleep(2 * time.Second)
				t.Logf("managed: first401=%dms host_rss=%dKiB supervisor_rss=%dKiB", elapsed.Milliseconds(), rss(pid), rss(supervisor))
				return
			}
			cmd := dsh.Command(c, entry)
			cmd.Env = append(env, "DSH_HOME="+c.Data, "NO_COLOR=1", "PATH="+filepath.Dir(c.Node)+string(os.PathListSeparator)+envPath(env))
			if err := cmd.Start(); err != nil {
				t.Fatal(err)
			}
			defer func() {
				if err := cmd.Process.Signal(os.Interrupt); err != nil {
					t.Error(err)
				}
				done := make(chan error, 1)
				go func() { done <- cmd.Wait() }()
				select {
				case <-done:
				case <-time.After(20 * time.Second):
					t.Fatal("直接 Host 未退出")
				}
			}()
			elapsed := wait401(ctx, start)
			time.Sleep(2 * time.Second)
			t.Logf("direct: first401=%dms host_rss=%dKiB", elapsed.Milliseconds(), rss(cmd.Process.Pid))
		}()
	}
}

func envPath(env []string) string {
	for i := len(env) - 1; i >= 0; i-- {
		if path, ok := strings.CutPrefix(env[i], "PATH="); ok {
			return path
		}
	}
	return ""
}
