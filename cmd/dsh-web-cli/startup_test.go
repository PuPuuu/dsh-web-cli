package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/shkey/dsh-web-cli/internal/manager"
)

type cancelOnSample struct {
	bytes.Buffer
	cancel context.CancelFunc
}

func (w *cancelOnSample) Write(p []byte) (int, error) {
	n, err := w.Buffer.Write(p)
	w.cancel()
	return n, err
}

func TestStartupCommands(t *testing.T) {
	c := testInstance(t)
	for _, args := range [][]string{
		{"status", "--watch", "--json"}, {"status", "--watch", "--watch"},
		{"status", "--warmup", "1s"}, {"status", "--stable-for", "1s", "--warmup", "121s"},
		{"status", "--stable-for", "1s", "--stable-for", "1s"}, {"status", "--warmup", "0s", "--stable-for", "1s"},
		{"doctor", "--startup", "--startup"}, {"doctor", "--startup=false"},
	} {
		if args[len(args)-1] != "--json" {
			args = append(args, "--json")
		}
		jsonCall(t, 2, args...)
	}
	if _, err := os.Lstat(c.State()); !os.IsNotExist(err) {
		t.Fatal("仅查询不得产生运行记录")
	}
	if got := jsonCall(t, 1, "doctor", "--startup", "--json")["data"].(map[string]any); got["state"] != "stopped" || got["startup"] != nil {
		t.Fatal("停止后不能使用旧启动代的统计")
	}
	jsonCall(t, 0, "start", "--json")
	defer func() {
		if err := manager.Stop(t.Context(), c); err != nil {
			t.Error(err)
		}
	}()
	got := jsonCall(t, 0, "doctor", "--startup", "--json")["data"].(map[string]any)
	if got["startup"].(map[string]any)["phase"] != "warming_up" || got["probe"].(map[string]any)["http_status"] != float64(401) || got["ready"] != nil {
		t.Fatalf("缺少启动和探测信息：%v", got)
	}
	st := jsonCall(t, 0, "status", "--json", "--warmup", "1s", "--stable-for", "1s")
	obs := st["observation"].(map[string]any)
	if st["state"] != "web_ready" || obs["phase"] != "stable" || obs["elapsed_ms"].(float64) < 2000 || obs["continuous_ms"].(float64) < 1000 {
		t.Fatal("预热不应被计入稳定窗口")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	text := cancelOnSample{cancel: cancel}
	var diag bytes.Buffer
	err := invoke(ctx, []string{"status", "--watch"}, &text, &diag)
	if err != nil || !strings.Contains(text.String(), "401") || strings.Contains(text.String()+diag.String(), "TEST_ONLY_") {
		t.Fatal("实时观察未输出首个样本、取消异常或泄露凭据")
	}
	jsonCall(t, 0, "status", "--json")
}

func TestSlowHostDoesNotLoseStartupEvidence(t *testing.T) {
	c := testInstance(t)
	t.Setenv("TEST_DSH_DELAY_SECOND", "1")
	jsonCall(t, 0, "start", "--json")
	defer func() {
		if err := manager.Stop(t.Context(), c); err != nil {
			t.Error(err)
		}
	}()
	// 没有客户端轮询时也要记录第二个请求的超时。通过临时标记确认请求已经被取消。
	until := time.Now().Add(7 * time.Second)
	for {
		if _, err := os.Stat(filepath.Join(c.Root, "work", "test-timeout")); err == nil {
			break
		}
		if time.Now().After(until) {
			t.Fatal("没有完成后台探测")
		}
		time.Sleep(20 * time.Millisecond)
	}
	r := jsonCall(t, 0, "doctor", "--startup", "--json")["data"].(map[string]any)
	a := r["startup"].(map[string]any)
	last := a["last_failure"].(map[string]any)
	if a["timeouts"] != float64(1) || last["outcome"] != "timeout" || last["connect_ms"] == nil || a["failures"] != float64(1) || r["state"] != "web_ready" || a["phase"] != "warming_up" {
		t.Fatalf("恢复后丢失了预热失败信息：%v", r)
	}
	var text, diag bytes.Buffer
	if err := invoke(t.Context(), []string{"status", "--watch", "--stable-for", "1s"}, &text, &diag); err != nil || !strings.Contains(text.String(), "401") || strings.Contains(text.String()+diag.String(), "TEST_ONLY_") {
		t.Fatalf("持续观测未正常完成：%v", err)
	}
}

func TestWatchUsage(t *testing.T) {
	r := jsonCall(t, 2, "status", "--json", "--watch")
	if r["error"].(map[string]any)["code"] != "unsupported_output" {
		t.Fatal("实时输出不能污染 JSON")
	}
	for _, args := range [][]string{{"status", "--watch", "--watch"}, {"doctor", "--startup", "extra"}, {"status", "--watch", "--warmup", "15s"}, {"status", "--stable-for", "301s"}} {
		var out, diag bytes.Buffer
		if exitCode(invoke(t.Context(), args, &out, &diag)) != 2 || out.Len() != 0 {
			t.Fatal("未正确拒绝参数", args)
		}
	}
}
