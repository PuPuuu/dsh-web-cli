package manager

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/shkey/dsh-web-cli/internal/dsh"
	"github.com/shkey/dsh-web-cli/internal/instance"
	"github.com/shkey/dsh-web-cli/internal/service"
)

const readyMessage = "Web 已就绪；使用 dsh-web-cli url 获取登录链接。"

// Start 只等待托管进程的握手，不把用户终端或控制管道传给 Node。
func Start(ctx context.Context, c instance.Config) error {
	if err := manual(c); err != nil {
		return err
	}
	if status, err := Inspect(ctx, c); err != nil {
		return err
	} else if status.Running {
		if !status.WebReady || status.State == "degraded" {
			return errors.New("已有实例尚未就绪，请检查 status")
		}
		return nil
	}
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer r.Close()
	cmd := exec.Command(exe, "run", "--handshake")
	control, err := cmd.StdinPipe()
	if err != nil {
		w.Close()
		return err
	}
	defer control.Close()
	prepareSupervisor(cmd)
	cmd.Stdout = w
	cmd.Stderr = w
	cmd.Dir = filepath.Join(c.Root, "work")
	cmd.Env = append(cmd.Environ(), "DSH_WEB_HOME="+c.Root, fmt.Sprintf("DSH_WEB_PORT=%d", c.Port))
	err = cmd.Start()
	w.Close()
	if err != nil {
		return err
	}
	// 用单独的 stdin 管道确认握手；启动器取消或消失时，监管者只停止自己的 Host。
	defer cmd.Process.Release()
	wait, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	wake := context.AfterFunc(wait, func() { r.Close() })
	line, err := bufio.NewReader(r).ReadString('\n')
	wake()
	if err != nil || wait.Err() != nil {
		_, signalErr := control.Write([]byte{0})
		return fmt.Errorf("启动握手中断，请核对 status：%w", errors.Join(wait.Err(), err, signalErr))
	}
	if strings.TrimSpace(line) != readyMessage {
		return errors.New(strings.TrimSpace(line))
	}
	_, err = control.Write([]byte{1})
	return err
}

// CheckStart 与 restart 共用非破坏性检查。真正启动时在持有租约后检查存储。
func CheckStart(ctx context.Context, c instance.Config) (string, error) {
	if err := c.CheckLayout(); err != nil {
		return "", err
	}
	if c.Schema == instance.OfficialAdoption {
		if err := dsh.OfficialProfiles(c); err != nil {
			return "", err
		}
	}
	if c.Schema == instance.LegacyAdoption {
		if err := c.ValidateAdoption(); err != nil {
			return "", err
		}
		if _, err := os.Lstat(filepath.Join(c.LegacyRoot, "run", "process.json")); !errors.Is(err, os.ErrNotExist) {
			return "", errors.New("旧管理器有进程记录，无法安全启动")
		}
	}
	entry, err := dsh.Entry(c.Runtime(), c.Version)
	if err != nil {
		return "", err
	}
	if _, err := dsh.Node(ctx, c.Node); err != nil {
		return "", err
	}
	return entry, nil
}

func Run(ctx context.Context, c instance.Config, managed bool) (result error) {
	if managed {
		if err := service.CheckManaged(c); err != nil {
			return err
		}
	} else {
		lease, err := exclusive(c.Owner())
		if err != nil {
			return err
		}
		defer func() { result = errors.Join(result, lease.Close()) }()
		if err := manual(c); err != nil {
			return err
		}
	}
	lock, err := lockInstance(c)
	if err != nil {
		return err
	}
	defer func() { result = errors.Join(result, lock.Close()) }()
	if _, err := current(c); !errors.Is(err, ErrStopped) {
		return errors.New("已有运行记录或租约，拒绝重复启动")
	}
	entry, err := CheckStart(ctx, c)
	if err != nil {
		return err
	}
	if err := checkPort(c); err != nil {
		return err
	}
	// 故障退出时保留目录，防止父进程消失而仍有 Node 写入。
	if err := instance.CreatePrivate(marker(c)); err != nil {
		return fmt.Errorf("无法取得数据目录独占租约：%w", err)
	}
	var saved *session
	defer func() {
		// 先释放数据租约，最后撤下进程记录。stop 看到记录消失时已能安全重启。
		result = errors.Join(result, os.Remove(marker(c)))
		if saved != nil {
			// 不清除已经被替换或损坏的记录。
			if active, err := current(c); err != nil || active != *saved {
				result = errors.Join(result, errors.New("运行记录已变化，保留现场"), err)
			} else {
				result = errors.Join(result, os.Remove(c.State()))
			}
		}
	}()
	// 先取得独占租约，再检查存储，避免沿用其他进程写入前的检查结果。
	if err := dsh.DataCheck(c); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	var nonce [16]byte
	rand.Read(nonce[:])
	s := session{Config: c, ID: hex.EncodeToString(nonce[:]), Supervisor: os.Getpid()}
	dir := filepath.Dir(s.socket())
	if err := instance.CreatePrivate(dir); err != nil {
		return err
	}
	defer os.Remove(dir)
	ln, err := net.Listen("unix", s.socket())
	if err != nil {
		return err
	}
	defer ln.Close()
	log, err := OpenLog(c, true)
	if err != nil {
		return err
	}
	defer log.Close()
	event := func(name string) {
		if _, err := fmt.Fprintln(log, time.Now().UTC().Format(time.RFC3339), name); err != nil {
			fmt.Fprintln(os.Stderr, "无法写入管理日志：", err)
		}
	}
	out := &output{c: c}
	cmd := dsh.Command(c, entry)
	prepareHost(cmd)
	cmd.Stdout = out
	cmd.Stderr = out
	cmd.WaitDelay = 2 * time.Second
	if err := ctx.Err(); err != nil {
		return err
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	tracker := startupTracker{start: time.Now(), report: Startup{Phase: "starting"}}
	s.PID = cmd.Process.Pid
	if err := instance.CreateJSON(c.State(), s); err != nil {
		signalErr := requestExit(cmd.Process)
		return errors.Join(err, signalErr, cmd.Wait())
	}
	saved = &s
	event("host_started")
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	inbox := make(chan control)
	closed := make(chan struct{})
	var serving sync.WaitGroup
	serving.Go(func() { serve(ln, inbox, closed) })
	defer func() {
		close(closed)
		ln.Close()
		serving.Wait()
	}()
	started := false
	stopping := false
	stop := func() error {
		if stopping {
			return nil
		}
		if err := requestExit(cmd.Process); err != nil && !errors.Is(err, os.ErrProcessDone) {
			return err
		}
		stopping = true
		event("stop_requested")
		return nil
	}
	tick := time.NewTicker(150 * time.Millisecond)
	defer tick.Stop()
	timeout := time.NewTimer(45 * time.Second)
	defer timeout.Stop()
	// 预热探测不占用控制循环。每次只允许一个后台请求，控制查询可共享在途请求。
	var pending <-chan Probe
	probeCtx, cancelProbe := context.WithCancel(ctx)
	defer func() {
		cancelProbe()
		if pending != nil {
			<-pending
		}
	}()
	record := func(p Probe) {
		tracker.record(time.Now(), p)
		if tracker.finished() {
			tick.Stop()
		}
	}
	cancel := ctx.Done()
	for {
		select {
		case err := <-done:
			if stopping {
				event("host_stopped")
				return result
			}
			event(fmt.Sprintf("host_exited_unexpectedly code=%d", cmd.ProcessState.ExitCode()))
			if !started {
				return errors.Join(errors.New("DSH 在就绪前退出，请检查版本、profile 和端口"), err)
			}
			return errors.Join(errors.New("DSH 意外退出"), err)
		case <-cancel:
			cancel = nil
			result = errors.Join(result, stop())
		case <-timeout.C:
			if !started && !stopping {
				event("startup_timeout")
				result = errors.Join(errors.New("启动超时，未同时确认认证响应与登录入口"), stop())
			}
		case p := <-pending:
			pending = nil
			record(p)
		case <-tick.C:
			if stopping {
				continue
			}
			if started {
				if pending == nil && !tracker.finished() {
					ch := make(chan Probe, 1)
					pending = ch
					go func() { ch <- probeWeb(probeCtx, c) }()
				}
				continue
			}
			u, reason := out.snapshot()
			if reason != "" {
				event(reason)
				result = errors.Join(errors.New(reason), stop())
				continue
			}
			if u != "" {
				p := probeWeb(probeCtx, c)
				record(p)
				if !p.ok() {
					continue
				}
				started = true
				tick.Reset(time.Second)
				timeout.Stop()
				event("web_ready")
				if _, err := fmt.Println(readyMessage); err != nil {
					result = errors.Join(err, stop())
				}
			}
		case msg := <-inbox:
			r := response{ID: s.ID, Status: Status{Supervisor: &s.Supervisor, ReasonCodes: []string{}, Running: true, PID: &s.PID, Port: c.Port, RunningVersion: &c.Version, Schema: 1, State: "starting"}}
			if msg.req.Session != s {
				r.Error = "运行实例身份冲突"
				msg.reply <- r
				continue
			}
			switch msg.req.Action {
			case "stop":
				if err := stop(); err != nil {
					r.Error = err.Error()
				}
			case "status", "url":
				if stopping {
					r.Status.State = "stopping"
				} else if started {
					var p Probe
					shared := pending != nil
					if shared {
						p = <-pending
						pending = nil
						record(p)
					}
					// 只有状态查询共享在途探测，取链接前必须重新核实。
					if !shared || msg.req.Action == "url" {
						p = probeWeb(probeCtx, c)
						record(p)
					}
					if !tracker.finished() {
						// 让一秒一次的前台观察承担采样，避免定时器紧接着重复探测。
						tick.Reset(1100 * time.Millisecond)
					}
					u, reason := out.snapshot()
					r.Status.Probe = &p
					r.Status.WebReady = p.ok()
					switch {
					case reason != "":
						r.Status.State = "degraded"
						r.Status.addReason(reason)
					case !r.Status.WebReady:
						r.Status.State = "degraded"
						r.Status.addReason("auth_unavailable")
					default:
						r.Status.State = "web_ready"
						if msg.req.Action == "url" {
							r.URL = u
						}
					}
				}
			default:
				r.Error = "未知控制命令"
			}
			r.Status.Startup = tracker.snapshot()
			msg.reply <- r
		}
	}
}
