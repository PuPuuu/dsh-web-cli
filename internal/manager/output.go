package manager

import (
	"errors"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/shkey/dsh-web-cli/internal/instance"
)

var tokenRE = regexp.MustCompile(`^[a-zA-Z0-9_-]+$`)

func validURL(c instance.Config, u string) bool {
	token, ok := strings.CutPrefix(u, "http://"+c.Address()+"/?token=")
	return ok && len(token) <= 4096 && tokenRE.MatchString(token)
}

// 只识别本轮输出中的允许字段，不存储原始日志。登录凭据只在内存中保留。
type output struct {
	mu      sync.Mutex
	c       instance.Config
	pending string
	url     string
	reason  string
}

func (o *output) Write(p []byte) (int, error) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.pending += string(p)
	for {
		line, rest, ok := strings.Cut(o.pending, "\n")
		if !ok {
			break
		}
		o.pending = rest
		line = strings.TrimSpace(line)
		if u, ok := strings.CutPrefix(line, "dsh web: "); ok && validURL(o.c, u) {
			if o.url == "" {
				o.url = strings.Clone(u)
			}
		}
		if strings.Contains(line, "StorageError:") || strings.Contains(line, "waiting for service: workspaceRegistry") {
			o.reason = "workspace_unavailable"
		}
	}
	if len(o.pending) > 65536 {
		o.pending = ""
	}
	return len(p), nil
}
func (o *output) snapshot() (string, string) {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.url, o.reason
}

func probe(c instance.Config) bool {
	client := http.Client{Timeout: time.Second, Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Get("http://" + c.Address() + "/")
	if err != nil {
		return false
	}
	res.Body.Close()
	return res.StatusCode == http.StatusUnauthorized
}

// OpenLog 限制读写目标为私有普通文件，避免误把上游日志当作管理事件。
func OpenLog(c instance.Config, appendEvents bool) (*os.File, error) {
	if err := instance.PrivateDir(filepath.Dir(c.Log())); err != nil {
		return nil, err
	}
	flags := os.O_RDONLY
	if appendEvents {
		flags = os.O_APPEND | os.O_CREATE | os.O_WRONLY
	}
	f, err := os.OpenFile(c.Log(), flags|syscall.O_NOFOLLOW|syscall.O_NONBLOCK, 0600)
	if err != nil {
		return nil, err
	}
	info, err := f.Stat()
	if err != nil || !info.Mode().IsRegular() || info.Mode().Perm()&0077 != 0 || info.Sys().(*syscall.Stat_t).Nlink != 1 {
		return nil, errors.Join(errors.New("管理日志必须为独立的私有普通文件"), err, f.Close())
	}
	return f, nil
}
