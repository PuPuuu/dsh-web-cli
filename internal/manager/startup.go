package manager

import (
	"context"
	"errors"
	"net/http"
	"net/http/httptrace"
	"sync/atomic"
	"time"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// Probe 只包含无凭据的本机根请求结果。不保存响应体、跳转地址或原始错误。
type Probe struct {
	Outcome    string `json:"outcome"`
	ElapsedMS  int64  `json:"elapsed_ms"`
	ConnectMS  *int64 `json:"connect_ms"`
	HTTPStatus int    `json:"http_status,omitzero"`
}

func (p Probe) ok() bool { return p.Outcome == "ok" && p.HTTPStatus == http.StatusUnauthorized }

func probe(c instance.Config) bool { return probeWeb(context.Background(), c).ok() }

func probeWeb(ctx context.Context, c instance.Config) Probe {
	start := time.Now()
	var connected atomic.Pointer[int64]
	trace := &httptrace.ClientTrace{GotConn: func(httptrace.GotConnInfo) {
		ms := time.Since(start).Milliseconds()
		connected.Store(&ms)
	}}
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(ctx, trace), http.MethodGet, "http://"+c.Address()+"/", nil)
	if err != nil {
		return Probe{Outcome: "request_error"}
	}
	res, err := client.Do(req)
	p := Probe{ElapsedMS: time.Since(start).Milliseconds(), ConnectMS: connected.Load()}
	if err != nil {
		switch {
		case errors.Is(err, context.DeadlineExceeded):
			p.Outcome = "timeout"
		case p.ConnectMS == nil:
			p.Outcome = "connect_error"
		default:
			p.Outcome = "request_error"
		}
		return p
	}
	res.Body.Close()
	p.HTTPStatus, p.Outcome = res.StatusCode, "unexpected_http"
	if res.StatusCode == http.StatusUnauthorized {
		p.Outcome = "ok"
	}
	return p
}

// Startup 仅描述这个 Host 的启动历史，不是当前健康状态或业务就绪承诺。
type Startup struct {
	Phase         string `json:"phase"`
	ElapsedMS     int64  `json:"elapsed_ms"`
	FirstReadyMS  *int64 `json:"first_ready_ms"`
	StableAtMS    *int64 `json:"stable_at_ms"`
	Samples       int    `json:"samples"`
	Failures      int    `json:"failures"`
	Timeouts      int    `json:"timeouts"`
	MaxProbeMS    int64  `json:"max_probe_ms"`
	LastFailure   *Probe `json:"last_failure"`
	LastFailureMS *int64 `json:"last_failure_ms"`
}

const (
	startupWindow = 15 * time.Second
	startupLimit  = 2 * time.Minute
	maxSampleGap  = 2500 * time.Millisecond
)

type startupTracker struct {
	start, first, since, last time.Time
	report                    Startup
}

func (t *startupTracker) finished() bool {
	return t.report.Phase == "stable" || t.report.Phase == "unconfirmed"
}

func (t *startupTracker) record(now time.Time, p Probe) {
	if t.finished() {
		return
	}
	r := &t.report
	elapsed := now.Sub(t.start).Milliseconds()
	r.ElapsedMS = elapsed
	if !t.first.IsZero() && now.Sub(t.first) > startupLimit {
		r.Phase = "unconfirmed"
		return
	}
	r.Samples++
	r.MaxProbeMS = max(r.MaxProbeMS, p.ElapsedMS)
	if now.Sub(t.last) > maxSampleGap {
		t.since = time.Time{}
	}
	t.last = now
	if !p.ok() {
		r.Failures++
		if p.Outcome == "timeout" {
			r.Timeouts++
		}
		r.LastFailure = &p
		r.LastFailureMS = &elapsed
		t.since = time.Time{}
		return
	}
	if t.first.IsZero() {
		t.first = now
		r.FirstReadyMS = &elapsed
		r.Phase = "warming_up"
	}
	if t.since.IsZero() {
		t.since = now
	}
	if now.Sub(t.since) >= startupWindow {
		r.Phase = "stable"
		r.StableAtMS = &elapsed
	}
}

func (t *startupTracker) snapshot() *Startup {
	r := t.report
	if !t.finished() {
		r.ElapsedMS = time.Since(t.start).Milliseconds()
	}
	return &r
}
