package manager

import (
	"context"
	"errors"
	"time"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

// WaitStable 对同一代实例连续取样。只重试启动阶段和短暂认证不可用，
// 不把身份、数据或运行包冲突当作需要等待的瞬时故障。
func WaitStable(ctx context.Context, c instance.Config, window time.Duration) (Status, error) {
	if window <= 0 {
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
	return observe(ctx, window, func(ctx context.Context) (Status, error) {
		st, err := Inspect(ctx, c)
		if err != nil || !st.Running {
			return st, err
		}
		now, err := current(c)
		if err != nil || s != now {
			st.State = "unknown"
			st.WebReady = false
			st.addReason("generation_changed")
			return st, errors.Join(errors.New("观测期间实例已变化，请重新检查"), err)
		}
		return st, nil
	})
}

func observe(ctx context.Context, window time.Duration, sample func(context.Context) (Status, error)) (Status, error) {
	wait, cancel := context.WithTimeout(ctx, window+45*time.Second)
	defer cancel()
	tick := time.NewTicker(min(window, time.Second))
	defer tick.Stop()
	var since time.Time
	for {
		st, err := sample(wait)
		if err != nil {
			return st, err
		}
		switch {
		case st.State == "web_ready" && st.WebReady:
			if since.IsZero() {
				since = time.Now()
			}
			if time.Since(since) >= window && wait.Err() == nil {
				return st, nil
			}
		case st.State == "starting" || st.State == "degraded" && len(st.ReasonCodes) == 1 && st.ReasonCodes[0] == "auth_unavailable":
			since = time.Time{}
		default:
			return st, nil
		}
		select {
		case <-wait.Done():
			if st.State == "web_ready" {
				st.State = "stabilizing"
				st.addReason("stability_unconfirmed")
			}
			return st, errors.Join(errors.New("未完成连续就绪验证"), wait.Err())
		case <-tick.C:
		}
	}
}
