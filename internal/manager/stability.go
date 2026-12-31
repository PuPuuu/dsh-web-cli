package manager

import (
	"context"
	"errors"
	"time"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// Observation 只描述本次客户端观测，不能把监管者记录的历史稳定期算入本次窗口。
type Observation struct {
	Phase        string `json:"phase"`
	WarmupMS     int64  `json:"warmup_ms"`
	RequiredMS   int64  `json:"required_ms"`
	ElapsedMS    int64  `json:"elapsed_ms"`
	ContinuousMS int64  `json:"continuous_ms"`
	Samples      int    `json:"samples"`
	Resets       int    `json:"resets"`
	AuthFailures int    `json:"auth_failures"`
	MaxProbeMS   *int64 `json:"max_probe_ms"`
	LastFailure  *Probe `json:"last_failure"`
}

func (a *Observation) note(p *Probe) {
	if p == nil {
		return
	}
	if a.MaxProbeMS == nil || *a.MaxProbeMS < p.ElapsedMS {
		ms := p.ElapsedMS
		a.MaxProbeMS = &ms
	}
	if !p.ok() {
		a.LastFailure = p
	}
}

type ObserveOptions struct {
	Warmup, StableFor time.Duration
	Progress          func(Status) error
}

// WaitStable 保留原窗口语义，系统托管也使用同一套判定。
func WaitStable(ctx context.Context, c instance.Config, window time.Duration) (Status, error) {
	return Observe(ctx, c, ObserveOptions{StableFor: window})
}

func Observe(ctx context.Context, c instance.Config, opts ObserveOptions) (Status, error) {
	if opts.StableFor == 0 && opts.Progress == nil {
		return Inspect(ctx, c)
	}
	s, err := current(c)
	if err != nil {
		st := Status{Schema: 1, Port: c.Port, State: "unknown", ReasonCodes: []string{}}
		if errors.Is(err, ErrStopped) {
			st.State = "stopped"
			return st, nil
		}
		st.addReason("identity_unverified")
		return st, err
	}
	return observe(ctx, opts, func(ctx context.Context) (Status, error) {
		st, err := Inspect(ctx, c)
		if err != nil || !st.Running {
			return st, err
		}
		now, err := current(c)
		if err != nil || s != now || st.PID == nil || *st.PID != s.PID || st.Supervisor == nil || *st.Supervisor != s.Supervisor {
			st.State = "unknown"
			st.WebReady = false
			st.addReason("generation_changed")
			return st, errors.Join(errors.New("观测期间实例已变化，请重新检查"), err)
		}
		return st, nil
	})
}

func observe(ctx context.Context, opts ObserveOptions, sample func(context.Context) (Status, error)) (Status, error) {
	start := time.Now()
	window := opts.StableFor
	interval := time.Second
	if window > 0 {
		var cancel context.CancelFunc
		ctx, cancel = context.WithTimeout(ctx, opts.Warmup+window+45*time.Second)
		defer cancel()
		interval = min(interval, window)
	}
	tick := time.NewTicker(interval)
	defer tick.Stop()
	var since, last time.Time
	var startupFailures int
	obs := Observation{WarmupMS: opts.Warmup.Milliseconds(), RequiredMS: window.Milliseconds()}
	var st Status
	incomplete := func() (Status, error) {
		obs.Phase = "unconfirmed"
		obs.ElapsedMS = time.Since(start).Milliseconds()
		if st.State == "web_ready" {
			st.State = "stabilizing"
			st.addReason("stability_unconfirmed")
		}
		return st, errors.Join(errors.New("未完成连续就绪验证"), ctx.Err())
	}
	for {
		var err error
		st, err = sample(ctx)
		now := time.Now()
		obs.Samples++
		obs.ElapsedMS = now.Sub(start).Milliseconds()
		// 监管者在两次前台采样之间也可能测到一次失败。只比较本次观察开始后的增量。
		missed := false
		if history := st.Startup; history != nil {
			missed = obs.Samples > 1 && history.Failures > startupFailures
			if missed {
				obs.note(history.LastFailure)
			}
			startupFailures = history.Failures
		}
		obs.note(st.Probe)
		st.Observation = &obs
		if ctx.Err() != nil {
			return incomplete()
		}
		ready := st.State == "web_ready" && st.WebReady && len(st.ReasonCodes) == 0
		auth := st.State == "degraded" && len(st.ReasonCodes) == 1 && st.ReasonCodes[0] == "auth_unavailable"
		if auth {
			obs.AuthFailures++
		}
		if err != nil || (!ready && !auth && !(st.State == "starting" && len(st.ReasonCodes) == 0)) {
			obs.Phase = "interrupted"
			obs.ContinuousMS = 0
			return st, err
		}
		if !ready || missed || now.Sub(last) > maxSampleGap {
			if !since.IsZero() {
				obs.Resets++
			}
			since = time.Time{}
			obs.ContinuousMS = 0
		}
		last = now
		switch {
		case now.Sub(start) < opts.Warmup:
			obs.Phase = "warming_up"
		case !ready:
			obs.Phase = "waiting"
		default:
			if since.IsZero() {
				since = now
			}
			obs.ContinuousMS = now.Sub(since).Milliseconds()
			obs.Phase = "observing"
			if window > 0 && now.Sub(since) >= window {
				obs.Phase = "stable"
			}
		}
		if opts.Progress != nil {
			snapshot := obs
			st.Observation = &snapshot
			if err := opts.Progress(st); err != nil {
				return st, err
			}
		}
		st.Observation = &obs
		if ctx.Err() != nil {
			return incomplete()
		}
		if obs.Phase == "stable" {
			return st, nil
		}
		select {
		case <-ctx.Done():
			return incomplete()
		case <-tick.C:
		}
	}
}
