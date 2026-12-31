package main

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/manager"
)

func (o *output) statusOptions(args []string) (manager.ObserveOptions, error) {
	var opts manager.ObserveOptions
	for len(args) > 0 {
		flag := args[0]
		args = args[1:]
		switch flag {
		case "--watch":
			if opts.Progress != nil {
				return opts, errUsage
			}
			if o.machine {
				o.code = "unsupported_output"
				return opts, errUsage
			}
			opts.Progress = o.watchSample
		case "--stable-for", "--warmup":
			if len(args) == 0 {
				return opts, errUsage
			}
			d, err := time.ParseDuration(args[0])
			args = args[1:]
			if err != nil || d < time.Second {
				return opts, errUsage
			}
			if flag == "--stable-for" {
				if opts.StableFor != 0 || d > 5*time.Minute {
					return opts, errUsage
				}
				opts.StableFor = d
			} else {
				if opts.Warmup != 0 || d > 2*time.Minute {
					return opts, errUsage
				}
				opts.Warmup = d
			}
		default:
			return opts, errUsage
		}
	}
	if opts.Warmup > 0 && opts.StableFor == 0 {
		return opts, errUsage
	}
	return opts, nil
}

func phaseText(phase string) string {
	switch phase {
	case "starting":
		return "等待首次响应"
	case "warming_up":
		return "预热中"
	case "observing":
		return "连续观察中"
	case "waiting":
		return "等待恢复"
	case "stable":
		return "已通过稳定检查"
	case "unconfirmed":
		return "未确认稳定"
	case "interrupted":
		return "观察中断"
	default:
		return "未知"
	}
}

func probeText(p *manager.Probe) string {
	if p == nil {
		return "暂无探测数据"
	}
	result := "请求失败"
	switch p.Outcome {
	case "timeout":
		result = "超时"
	case "connect_error":
		result = "连接失败"
	}
	if p.HTTPStatus > 0 {
		result = fmt.Sprintf("HTTP %d", p.HTTPStatus)
	}
	if p.ConnectMS != nil {
		return fmt.Sprintf("%s · TCP %d ms · 总计 %d ms", result, *p.ConnectMS, p.ElapsedMS)
	}
	return fmt.Sprintf("%s · 总计 %d ms", result, p.ElapsedMS)
}

func msText(ms *int64) string {
	if ms == nil {
		return "—"
	}
	return fmt.Sprintf("%d ms", *ms)
}

func (o *output) watchSample(st manager.Status) error {
	a := st.Observation
	phase := a.Phase
	if a.RequiredMS == 0 && st.Startup != nil && st.Startup.Phase == "warming_up" && st.State == "web_ready" {
		phase = "warming_up"
	}
	_, err := fmt.Fprintf(o.text, "+%5.1fs  %s  %s  %s  连续 %.1fs\n", float64(a.ElapsedMS)/1000, stateLabels[st.State], phaseText(phase), probeText(st.Probe), float64(a.ContinuousMS/100)/10)
	return err
}

func (o *output) startupDoctor(ctx context.Context, c instance.Config, installed bool) error {
	st, err := manager.Inspect(ctx, c)
	issues := st.ReasonCodes
	fmt.Fprintf(o.text, "本轮启动 · %s · %s\n", stateLabels[st.State], c.Address())
	s := st.Startup
	if s == nil {
		switch {
		case err != nil:
			fmt.Fprintln(o.text, "无法确认本轮身份，请保留运行记录和锁。")
		case !st.Running:
			fmt.Fprintln(o.text, "没有正在运行的实例。启动统计只保存在监管者内存中。")
		default:
			fmt.Fprintln(o.text, "当前监管者未提供启动统计。更新命令入口不会替换常驻进程。")
		}
		issues = append(issues, "startup_unavailable")
	} else {
		fmt.Fprintf(o.text, "启动阶段  %s\n首次就绪  %s\n首次稳定  %s（连续 15 秒）\n", phaseText(s.Phase), msText(s.FirstReadyMS), msText(s.StableAtMS))
		fmt.Fprintf(o.text, "启动探测  %d 次 · 失败 %d 次 · 超时 %d 次 · 最慢 %d ms\n", s.Samples, s.Failures, s.Timeouts, s.MaxProbeMS)
		if s.LastFailure != nil {
			fmt.Fprintf(o.text, "最近失败  启动后 %s · %s\n", msText(s.LastFailureMS), probeText(s.LastFailure))
		}
		if s.Phase == "unconfirmed" {
			issues = append(issues, "startup_unconfirmed")
		}
	}
	fmt.Fprintf(o.text, "当前探测  %s\n", probeText(st.Probe))
	if s != nil && s.Phase == "warming_up" {
		fmt.Fprintln(o.text, "尚在观察首次稳定窗口，可用 status --watch 查看变化。")
	}
	if st.Probe != nil && st.Probe.Outcome == "timeout" && st.Probe.ConnectMS != nil {
		fmt.Fprintln(o.text, "TCP 已连接，但未及时收到 HTTP 响应。请观察是否自行恢复，不要自动重启。")
	}
	o.data = map[string]any{"installed": installed, "port": c.Port, "state": st.State, "startup": s, "probe": st.Probe, "issues": issues, "ready": nil}
	if err != nil || len(issues) > 0 || st.State != "web_ready" || !st.WebReady {
		o.code = "diagnostics_failed"
		return errors.Join(errors.New("启动信息不可用或 Web 尚未就绪"), err)
	}
	return nil
}
