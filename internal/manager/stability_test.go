package manager

import (
	"context"
	"errors"
	"testing"
	"time"
)

func TestStableRequiresFreshWindow(t *testing.T) {
	count := 0
	got, err := observe(t.Context(), ObserveOptions{StableFor: 15 * time.Millisecond}, func(context.Context) (Status, error) {
		count++
		if count == 2 {
			return Status{Running: true, State: "degraded", ReasonCodes: []string{"auth_unavailable"}}, nil
		}
		return Status{Running: true, State: "web_ready", WebReady: true}, nil
	})
	if err != nil || got.State != "web_ready" || count < 4 {
		t.Fatalf("未在短暂超时后重新确认就绪：%v %v %d", err, got, count)
	}
}
func TestStableNeverHidesHardFailure(t *testing.T) {
	got, err := observe(t.Context(), ObserveOptions{StableFor: time.Second}, func(context.Context) (Status, error) {
		return Status{Running: true, State: "degraded", ReasonCodes: []string{"auth_unavailable", "runtime_changed"}}, nil
	})
	if err != nil || got.State != "degraded" {
		t.Fatal("不能忽略运行包变化")
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	got, err = observe(ctx, ObserveOptions{StableFor: time.Second}, func(context.Context) (Status, error) {
		cancel()
		return Status{Running: true, State: "web_ready", WebReady: true}, nil
	})
	if !errors.Is(err, context.Canceled) || got.State == "web_ready" {
		t.Fatal("取消后不能报告稳定成功")
	}
}
