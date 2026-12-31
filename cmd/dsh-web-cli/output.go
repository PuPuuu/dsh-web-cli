package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"runtime"
	"slices"
	"strings"

	"github.com/shkey/dsh-web-cli/internal/manager"
)

func currentPlatform() string { return runtime.GOOS + "/" + runtime.GOARCH }

type output struct {
	text    io.Writer
	command string
	machine bool
	data    any
	status  *manager.Status
	code    string
}

type problem struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// 兼容原 status 顶层字段，其他命令的数据与状态字段隔离。错误只使用受控文本。
type response struct {
	Schema  int      `json:"schema_version"`
	Command string   `json:"command"`
	OK      bool     `json:"ok"`
	Exit    int      `json:"exit_code"`
	Error   *problem `json:"error,omitempty"`
	Data    any      `json:"data,omitempty"`
	*manager.Status
}

func exitCode(err error) int {
	if err == nil {
		return 0
	}
	if errors.Is(err, errUsage) {
		return 2
	}
	return 1
}

var messages = map[string]string{
	"invalid_usage":      "参数不正确，请查看命令帮助。",
	"unsupported_output": "此命令不提供 JSON 输出。",
	"unsupported":        "当前平台或版本不支持该操作。",
	"invalid_config":     "实例配置无效或存在冲突。",
	"not_installed":      "未找到 Go 实例。",
	"existing_home":      "已有 DSH 数据；未切换目录。请核实停写、原版本及冷备，查看 help adopt。",
	"already_installed":  "该实例已安装，未覆盖。",
	"not_ready":          "实例尚未就绪，请检查 state 和 reason_codes。",
	"status_failed":      "无法确认实例状态。",
	"diagnostics_failed": "预检发现问题，请检查 issues。",
	"check_failed":       "无法确认版本目标。",
	"cancelled":          "操作已取消，变更结果请重新核实。",
	"timeout":            "等待超时，请核实当前状态。",
	"operation_failed":   "操作未确认成功，请先核实状态，不要自动重试写操作。",
}

func (o *output) problem(err error) *problem {
	if err == nil {
		return nil
	}
	code := o.code
	switch {
	case errors.Is(err, errUsage) && code != "unsupported_output":
		code = "invalid_usage"
	case errors.Is(err, context.Canceled):
		code = "cancelled"
	case errors.Is(err, context.DeadlineExceeded):
		code = "timeout"
	case errors.Is(err, errUnhealthy):
		code = "not_ready"
	case code == "":
		code = "operation_failed"
	}
	return &problem{code, messages[code]}
}

func execute(ctx context.Context, args []string) error {
	return invoke(ctx, args, os.Stdout, os.Stderr)
}

func invoke(ctx context.Context, args []string, stdout, stderr io.Writer) error {
	o := output{text: stdout, command: "help"}
	invalid := false
	if i := slices.Index(args, "--json"); i >= 0 {
		o.machine = true
		o.text = io.Discard
		switch i {
		case 0:
			args = args[1:]
		case len(args) - 1:
			args = args[:i]
		default:
			if args[0] == "status" && i == 1 {
				args = slices.Delete(slices.Clone(args), i, i+1)
			} else {
				invalid = true
			}
		}
		invalid = invalid || slices.Contains(args, "--json")
	}
	topic, isHelp := helpArgs(args)
	if !isHelp && len(args) > 0 {
		o.command = args[0]
		if o.command == "--version" {
			o.command = "version"
		} else if _, known := lookup(o.command); !known {
			o.command = "unknown"
		}
	}
	var err error
	switch {
	case invalid:
		err = errUsage
	case isHelp:
		o.data, err = help(o.text, topic)
	case o.machine && (o.command == "url" || o.command == "run"):
		o.code = "unsupported_output"
		err = fmt.Errorf("%w：此命令不支持 --json", errUsage)
	default:
		err = o.dispatch(ctx, args)
	}
	if o.machine {
		result := response{Schema: 1, Command: o.command, OK: err == nil, Exit: exitCode(err), Error: o.problem(err), Data: o.data, Status: o.status}
		if e := json.NewEncoder(stdout).Encode(result); e != nil {
			return e
		}
	} else if err != nil && !errors.Is(err, errUnhealthy) {
		if errors.Is(err, errUsage) {
			hint := "dsh-web-cli help"
			if _, ok := lookup(o.command); ok {
				hint += " " + o.command
			}
			fmt.Fprintf(stderr, "参数不正确。请查看 %s\n", hint)
		} else {
			fmt.Fprintln(stderr, "dsh-web-cli：", err)
		}
	}
	return err
}

var stateLabels = map[string]string{"web_ready": "Web 已就绪", "starting": "启动中", "stopping": "停止中", "stopped": "已停止", "unknown": "状态未确认", "degraded": "运行异常", "stabilizing": "等待稳定"}

func (o *output) showStatus(st manager.Status, installed bool) {
	o.status = &st
	if o.machine {
		return
	}
	label := stateLabels[st.State]
	if label == "" {
		label = st.State
	}
	if !installed && st.State == "stopped" {
		label = "尚未安装"
	}
	fmt.Fprintf(o.text, "%s  ·  127.0.0.1:%d\n", label, st.Port)
	if s := st.Startup; s != nil {
		fmt.Fprintf(o.text, "启动记录  %s\n", phaseText(s.Phase))
	}
	if a := st.Observation; a != nil {
		fmt.Fprintf(o.text, "本次观察  %s · %d 次 · 连续 %.1fs · 重置 %d 次\n", phaseText(a.Phase), a.Samples, float64(a.ContinuousMS/100)/10, a.Resets)
		if a.LastFailure != nil {
			fmt.Fprintf(o.text, "最近失败  %s\n", probeText(a.LastFailure))
		}
	}
	if st.RunningVersion != nil {
		fmt.Fprintln(o.text, "DSH       ", *st.RunningVersion)
	}
	if st.PID != nil {
		fmt.Fprintln(o.text, "Host PID  ", *st.PID)
	}
	if st.Supervisor != nil {
		fmt.Fprintln(o.text, "监管 PID  ", *st.Supervisor)
	}
	if st.Probe != nil && !st.WebReady {
		fmt.Fprintln(o.text, "当前探测 ", probeText(st.Probe))
	}
	if len(st.ReasonCodes) > 0 {
		fmt.Fprintln(o.text, "原因      ", strings.Join(st.ReasonCodes, ", "))
	}
	switch {
	case st.State == "web_ready":
		fmt.Fprintln(o.text, "\n登录：dsh-web-cli url\n工作区和会话未独立验证。")
	case !installed && st.State == "stopped":
		fmt.Fprintln(o.text, "\n先运行 dsh-web-cli doctor，再查看 help install。")
	case st.State == "stopped":
		fmt.Fprintln(o.text, "\n手动实例可用 dsh-web-cli start 启动。")
	case st.State == "unknown":
		fmt.Fprintln(o.text, "\n请核实运行记录，不要删除锁或强杀进程。")
	case st.State == "stabilizing":
		fmt.Fprintln(o.text, "\n未完成连续检查，不能据此判定服务已停止。")
	case st.Reason == "auth_unavailable":
		fmt.Fprintln(o.text, "\n认证探测暂不可用，先用 status --stable-for 15s 复核。")
	case st.State == "degraded":
		fmt.Fprintln(o.text, "\n请运行 dsh-web-cli doctor 检查。")
	}
}
