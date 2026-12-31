package manager

import (
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

func TestProbeDoesNotFollowRedirectOrExposeResponse(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/" {
			w.WriteHeader(http.StatusUnauthorized)
			return
		}
		http.Redirect(w, r, "/private?token=TEST_ONLY", http.StatusFound)
	}))
	defer server.Close()
	cfg := instance.Config{Port: server.Listener.Addr().(*net.TCPAddr).Port}
	p := probeWeb(t.Context(), cfg)
	b, err := json.Marshal(p)
	if err != nil || p.ok() || p.Outcome != "unexpected_http" || p.HTTPStatus != 302 || p.ConnectMS == nil || strings.Contains(string(b), "TEST_ONLY") {
		t.Fatal("重定向不应被跟随或保存")
	}
	server.Close()
	p = probeWeb(t.Context(), cfg)
	if p.Outcome != "connect_error" || p.ConnectMS != nil || p.ok() {
		t.Fatalf("连接失败未区分：%+v", p)
	}
}

func TestStartupWindow(t *testing.T) {
	t0 := time.Now()
	tracker := startupTracker{start: t0, report: Startup{Phase: "starting"}}
	ok := Probe{Outcome: "ok", HTTPStatus: 401, ElapsedMS: 2}
	for i := 1; i <= 23; i++ {
		p := ok
		if i == 4 || i == 8 {
			p = Probe{Outcome: "timeout", ElapsedMS: 1001}
		}
		tracker.record(t0.Add(time.Duration(i)*time.Second), p)
		if tracker.report.Phase != "warming_up" {
			t.Fatal("不能把首次 401 当作稳定就绪")
		}
	}
	tracker.record(t0.Add(24*time.Second), ok)
	st := tracker.snapshot()
	if st.Phase != "stable" || *st.FirstReadyMS != 1000 || *st.StableAtMS != 24000 || st.Timeouts != 2 || st.Failures != 2 || st.Samples != 24 || *st.LastFailureMS != 8000 || st.MaxProbeMS != 1001 {
		t.Fatalf("意外统计：%+v", st)
	}
	tracker.record(t0.Add(time.Minute), Probe{Outcome: "timeout"})
	if *st != tracker.report {
		t.Fatal("后续请求修改了已经完成的启动历史")
	}
}

func TestStartupGapAndDeadline(t *testing.T) {
	t0 := time.Now()
	tracker := startupTracker{start: t0}
	ok := Probe{Outcome: "ok", HTTPStatus: 401}
	tracker.record(t0, ok)
	tracker.record(t0.Add(20*time.Second), ok)
	if tracker.finished() {
		t.Fatal("没有采样的时间被当作稳定期")
	}
	tracker.record(t0.Add(startupLimit+time.Millisecond), ok)
	if tracker.report.Phase != "unconfirmed" || tracker.report.StableAtMS != nil {
		t.Fatal("超出期限后不应继续计时")
	}
}

func TestWarmupAndTimeoutEvidence(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		start := time.Now()
		var calls int
		st, err := observe(t.Context(), ObserveOptions{Warmup: 20 * time.Second, StableFor: 45 * time.Second}, func(ctx context.Context) (Status, error) {
			calls++
			if calls%20 == 5 {
				return Status{State: "degraded", ReasonCodes: []string{"auth_unavailable"}, Probe: &Probe{Outcome: "timeout", ElapsedMS: 1000}}, nil
			}
			return Status{State: "web_ready", WebReady: true, Probe: &Probe{Outcome: "ok", HTTPStatus: 401, ElapsedMS: 2}}, nil
		})
		a := st.Observation
		if !errors.Is(err, context.DeadlineExceeded) || time.Since(start) != 110*time.Second || st.State == "web_ready" || a.Phase != "unconfirmed" || a.AuthFailures != 6 || a.Resets != 5 || a.LastFailure.Outcome != "timeout" || *a.MaxProbeMS != 1000 {
			t.Fatalf("超时原因丢失：%+v，%v", a, err)
		}
	})
}

func TestBackgroundFailureResetsObservation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		n := 0
		var samples []Status
		st, err := observe(t.Context(), ObserveOptions{StableFor: 3 * time.Second, Progress: func(s Status) error { samples = append(samples, s); return nil }}, func(context.Context) (Status, error) {
			n++
			history := &Startup{Phase: "warming_up"}
			if n >= 3 {
				history.Failures = 1
				history.LastFailure = &Probe{Outcome: "timeout", ElapsedMS: 1002}
			}
			return Status{State: "web_ready", WebReady: true, Startup: history}, nil
		})
		if err != nil || st.Observation.ElapsedMS != 5000 || st.Observation.Resets != 1 || samples[0].Observation.ElapsedMS != 0 || st.Observation.LastFailure == nil {
			t.Fatalf("遗漏了两次查询之间的失败或覆盖了早期样本：%+v", st.Observation)
		}
	})
}
