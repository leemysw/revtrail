// INPUT: 工作区、任务种类、go 命令与它的环境。
// OUTPUT: Run、Output：go build / go test 与有上限的输出。
// POS: Go 开发任务的执行。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package tasks

import (
	"context"
	"fmt"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const MaxOutput = 256 << 10

type Kind string

const (
	Build Kind = "build"
	Test  Kind = "test"
)

func (k Kind) Args() []string {
	switch k {
	case Build:
		return []string{"build", "./..."}
	case Test:
		return []string{"test", "./..."}
	}
	return nil
}

// Output retains the newest bytes and can be read while a task writes.
type Output struct {
	mu        sync.Mutex
	buf       []byte
	version   uint64
	validVer  uint64
	validText string
	truncated bool
	Changed   func()
}

func (o *Output) Write(p []byte) (int, error) {
	if len(p) == 0 {
		return 0, nil
	}
	o.mu.Lock()
	if len(p) >= MaxOutput {
		o.buf = append(o.buf[:0], p[len(p)-MaxOutput:]...)
		o.truncated = true
	} else {
		need := len(o.buf) + len(p)
		if need > MaxOutput {
			drop := need - MaxOutput
			copy(o.buf, o.buf[drop:])
			o.buf = o.buf[:len(o.buf)-drop]
			o.truncated = true
		}
		o.buf = append(o.buf, p...)
	}
	o.version++
	o.mu.Unlock()
	if o.Changed != nil {
		o.Changed()
	}
	return len(p), nil
}

// Version increases whenever new bytes are written.
func (o *Output) Version() uint64 {
	o.mu.Lock()
	defer o.mu.Unlock()
	return o.version
}

func (o *Output) Snapshot() (text string, truncated bool) {
	o.mu.Lock()
	defer o.mu.Unlock()
	if o.validVer != o.version || (o.version == 0 && o.validText != "") {
		o.validText = strings.ToValidUTF8(string(o.buf), "\uFFFD")
		o.validVer = o.version
	}
	return o.validText, o.truncated
}

// Run invokes Go directly in env (nil for this process's). Cancellation
// terminates the task's process tree.
func Run(ctx context.Context, executable, root string, env []string, kind Kind, output *Output) error {
	args := kind.Args()
	if args == nil {
		return fmt.Errorf("unknown Go task %q", kind)
	}
	cmd := exec.CommandContext(ctx, executable, args...)
	cmd.Dir = root
	cmd.Env = env
	cmd.Stdout, cmd.Stderr = output, output
	cmd.WaitDelay = 2 * time.Second
	configureProcess(cmd)
	err := cmd.Run()
	if ctx.Err() != nil {
		return ctx.Err()
	}
	return err
}
