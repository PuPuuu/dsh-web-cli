// Package manager 管理单用户本机实例。客户端不从 PID 文件直接发送系统信号。
package manager

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"path/filepath"
	"regexp"
	"time"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
)

// 目录只由当前用户访问。用短路径避免 macOS Unix socket 路径长度限制。
type session struct {
	Config     instance.Config `json:"config"`
	ID         string          `json:"id"`
	PID        int             `json:"pid"`
	Supervisor int             `json:"supervisor_pid"`
}

type Status struct {
	Startup        *Startup     `json:"startup,omitempty"`
	Probe          *Probe       `json:"probe,omitempty"`
	Observation    *Observation `json:"observation,omitempty"`
	Supervisor     *int         `json:"supervisor"`
	ReasonCodes    []string     `json:"reason_codes"`
	Running        bool         `json:"running"`
	PID            *int         `json:"pid"`
	Port           int          `json:"port"`
	Installed      *string      `json:"installed_version"`
	RunningVersion *string      `json:"running_version"`
	Schema         int          `json:"schema_version"`
	State          string       `json:"state"`
	WebReady       bool         `json:"web_ready"`
	Ready          *bool        `json:"ready"`
	Reason         string       `json:"reason,omitempty"`
}

type request struct {
	Session session
	Action  string
}
type response struct {
	ID     string
	Status Status
	URL    string `json:",omitempty"`
	Error  string `json:",omitempty"`
}

var idPattern = regexp.MustCompile(`^[a-f0-9]{32}$`)
var ErrStopped = errors.New("实例未运行")

func marker(c instance.Config) string { return filepath.Join(c.Data, ".dsh-web-cli-active") }
func current(c instance.Config) (session, error) {
	var s session
	raw, err := os.ReadFile(c.State())
	if errors.Is(err, os.ErrNotExist) {
		for _, p := range []string{marker(c), filepath.Join(c.Root, "run", "process.json")} {
			if _, err := os.Lstat(p); !errors.Is(err, os.ErrNotExist) {
				return s, errors.New("存在启动租约或旧版进程记录，请先核对实际运行状态")
			}
		}
		return s, ErrStopped
	}
	if err != nil {
		return s, err
	}
	if json.Unmarshal(raw, &s) != nil || s.Config != c || !idPattern.MatchString(s.ID) || s.PID < 2 || s.Supervisor < 2 {
		return s, errors.New("实例状态损坏或身份冲突，拒绝操作")
	}
	return s, nil
}

func call(ctx context.Context, c instance.Config, op string) (response, error) {
	var reply response
	s, err := current(c)
	if err != nil {
		return reply, err
	}
	if err := instance.PrivateDir(filepath.Dir(s.socket())); err != nil {
		return reply, fmt.Errorf("无法核验控制目录：%w", err)
	}
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	conn, err := (&net.Dialer{}).DialContext(ctx, "unix", s.socket())
	if err != nil {
		return reply, fmt.Errorf("无法核验运行实例，未对 PID 执行操作：%w", err)
	}
	defer conn.Close()
	if op == "status" {
		stopCancel := context.AfterFunc(ctx, func() { conn.Close() })
		defer stopCancel()
	}
	deadline, _ := ctx.Deadline()
	if err := conn.SetDeadline(deadline); err != nil {
		return reply, err
	}
	if err := json.NewEncoder(conn).Encode(request{Session: s, Action: op}); err != nil {
		return reply, err
	}
	if err := json.NewDecoder(io.LimitReader(conn, 16384)).Decode(&reply); err != nil {
		return reply, err
	}
	if reply.ID != s.ID || reply.Status.PID == nil || *reply.Status.PID != s.PID || reply.Status.Supervisor == nil || *reply.Status.Supervisor != s.Supervisor {
		return response{}, errors.New("运行实例已变化")
	}
	if reply.Error != "" {
		return reply, errors.New(reply.Error)
	}
	return reply, nil
}

func (s *Status) addReason(reason string) {
	if s.Reason == "" {
		s.Reason = reason
	}
	s.ReasonCodes = append(s.ReasonCodes, reason)
}

func Inspect(ctx context.Context, c instance.Config) (Status, error) {
	local := Status{ReasonCodes: []string{}, Schema: 1, Port: c.Port, State: "stopped"}
	if _, err := dsh.Entry(c.Runtime(), c.Version); err == nil {
		local.Installed = &c.Version
	}
	reply, err := call(ctx, c, "status")
	if errors.Is(err, ErrStopped) {
		return local, nil
	}
	if err != nil {
		local.State = "unknown"
		local.addReason("identity_unverified")
		if ctx.Err() == nil && (errors.Is(err, os.ErrDeadlineExceeded) || errors.Is(err, context.DeadlineExceeded)) {
			local.addReason("control_timeout")
		}
		return local, err
	}
	result := reply.Status
	result.Installed = local.Installed
	if err := c.CheckLayout(); err != nil {
		result.State = "degraded"
		result.addReason("layout_changed")
	}
	if result.Installed == nil {
		result.State = "degraded"
		result.addReason("runtime_changed")
	}
	return result, nil
}

func URL(ctx context.Context, c instance.Config) (string, error) {
	if err := c.CheckLayout(); err != nil {
		return "", err
	}
	r, err := call(ctx, c, "url")
	if err != nil {
		return "", err
	}
	if _, err := dsh.Entry(c.Runtime(), c.Version); err != nil {
		return "", err
	}
	if r.Status.State != "web_ready" || !validURL(c, r.URL) {
		return "", errors.New("本次启动没有可用的登录链接")
	}
	return r.URL, nil
}

func Stop(ctx context.Context, c instance.Config) error {
	if err := manual(c); err != nil {
		return err
	}
	reply, err := call(ctx, c, "stop")
	if errors.Is(err, ErrStopped) {
		return nil
	}
	if err != nil {
		return err
	}
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	tick := time.NewTicker(100 * time.Millisecond)
	defer tick.Stop()
	for {
		select {
		case <-ctx.Done():
			return errors.New("等待退出超时，未强杀或清理运行记录")
		case <-tick.C:
			s, err := current(c)
			if errors.Is(err, ErrStopped) {
				return nil
			}
			if err != nil {
				return err
			}
			if s.ID != reply.ID {
				return errors.New("实例已被重新启动，未停止新的进程")
			}
		}
	}
}

type control struct {
	req   request
	reply chan response
}

func serve(ln net.Listener, in chan<- control, closed <-chan struct{}) {
	for {
		conn, err := ln.Accept()
		if err != nil {
			return
		}
		func() {
			defer conn.Close()
			if conn.SetDeadline(time.Now().Add(3*time.Second)) != nil {
				return
			}
			msg := control{reply: make(chan response, 1)}
			if json.NewDecoder(io.LimitReader(conn, 16384)).Decode(&msg.req) != nil {
				return
			}
			select {
			case in <- msg:
			case <-closed:
				return
			}
			// 无缓冲 inbox 成功交接后，事件循环保证回复。不能在进程退出时丢失 stop 确认。
			if err := json.NewEncoder(conn).Encode(<-msg.reply); err != nil {
				return // 客户端已断开，不能重放修改请求。
			}
		}()
	}
}
