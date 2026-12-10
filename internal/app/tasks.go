// INPUT: tasks 包与 shellpath。
// OUTPUT: Go 构建 / 测试任务的运行、停止与输出视图。
// POS: Tasks 面板。
// PROTOCOL: 变更时更新此头部，然后检查本包 doc.go

package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"

	"revtrail/internal/shellpath"
	"revtrail/internal/tasks"
	"revtrail/internal/theme"
	"revtrail/internal/widget"
	"revtrail/locales"
)

type taskRun struct {
	kind      tasks.Kind
	output    *tasks.Output
	cancel    context.CancelFunc
	status    string
	err       error
	cachedVer uint64
	cached    bool
	truncated bool
	lines     []string
}

func taskStatusLabel(status string) string {
	switch status {
	case "taskRunning":
		return locales.TaskRunning()
	case "taskSucceeded":
		return locales.TaskSucceeded()
	case "taskFailed":
		return locales.TaskFailed()
	case "taskCancelled":
		return locales.TaskCancelled()
	default:
		return status
	}
}

func (a *App) showTasks() {
	a.openTerminalWindow(panelTasks)
}

func (a *App) runGoTask(kind tasks.Kind) {
	if a.root == "" || kind.Args() == nil {
		return
	}
	if !a.cfg.IsTrusted(a.root) {
		a.trustAsk = true
		a.afterTrust = func() { a.runGoTask(kind) }
		return
	}
	a.showTasks()
	a.ensureFiles()
	if a.task != nil && a.task.status == "taskRunning" {
		return
	}
	if !a.saveNamedFiles() {
		return
	}
	ctx, cancel := context.WithCancel(a.wsCtx)
	run := &taskRun{kind: kind, output: &tasks.Output{}, cancel: cancel, status: "taskRunning"}
	a.task = run
	gen, root, post, goEnv := a.gen, a.root, a.post, a.goEnv()
	var pending atomic.Bool
	run.output.Changed = func() {
		if pending.CompareAndSwap(false, true) {
			post.Post(func() { pending.Store(false) })
		}
	}
	go func() {
		defer cancel()
		err := shellpath.Wait(ctx)
		if err == nil {
			var executable string
			executable, err = goEnv.Go()
			if err == nil {
				err = tasks.Run(ctx, executable, root, goEnv.Environ(os.Environ()), kind, run.output)
			}
		}
		post.Post(func() {
			if a.gen != gen || a.task != run {
				return
			}
			run.err = err
			switch {
			case errors.Is(err, context.Canceled):
				run.status = "taskCancelled"
			case err != nil:
				run.status = "taskFailed"
				a.notifyEvent(notifyFailed, "go "+strings.Join(run.kind.Args(), " "), err.Error())
			default:
				run.status = "taskSucceeded"
				a.notifyEvent(notifyDone, "go "+strings.Join(run.kind.Args(), " "), locales.TaskSucceeded())
			}
		})
	}()
}

func (a *App) stopGoTask() {
	if a.task != nil && a.task.status == "taskRunning" {
		a.task.cancel()
	}
}

var goOutputLocation = regexp.MustCompile(`^\s*(.+?):([0-9]+)(?::([0-9]+))?:\s`)

func taskLocation(root, line string) (string, editor.Pos, bool) {
	m := goOutputLocation.FindStringSubmatch(line)
	if m == nil {
		return "", editor.Pos{}, false
	}
	n, err := strconv.Atoi(m[2])
	if err != nil || n < 1 {
		return "", editor.Pos{}, false
	}
	col := 1
	if m[3] != "" {
		col, err = strconv.Atoi(m[3])
		if err != nil || col < 1 {
			return "", editor.Pos{}, false
		}
	}
	path := m[1]
	if !filepath.IsAbs(path) {
		path = filepath.Join(root, path)
	}
	return filepath.Clean(path), editor.Pos{Line: n - 1, Col: col - 1}, true
}

func (a *App) openTaskLocation(path string, pos editor.Pos) {
	if fi, err := os.Stat(path); err != nil || fi.IsDir() {
		rel, _ := filepath.Rel(a.root, path)
		suffix := "/" + filepath.ToSlash(rel)
		matched := ""
		for _, candidate := range a.quick.files {
			if strings.HasSuffix("/"+filepath.ToSlash(candidate), suffix) {
				if matched != "" {
					a.note(locales.TasksAmbiguousSource(), true)
					return
				}
				matched = filepath.Join(a.root, filepath.FromSlash(candidate))
			}
		}
		if matched == "" {
			a.note(locales.TasksMissingSource(), true)
			return
		}
		path = matched
	}
	if from, ok := a.here(); ok {
		a.leave(from)
	}
	a.cancelNav()
	a.openFile(path, &pos)
}

func (r *taskRun) outputLines() ([]string, bool) {
	ver := r.output.Version()
	if !r.cached || r.cachedVer != ver {
		text, truncated := r.output.Snapshot()
		r.lines = strings.Split(text, "\n")
		r.truncated = truncated
		r.cachedVer = ver
		r.cached = true
	}
	return r.lines, r.truncated
}

func (a *App) taskView() {
	ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Width(s.Fill), s.Padding(6, 12), s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(locales.TasksTitle()).Style(s.FontWeight(s.Bold), s.Grow(1))
			ui.Button(locales.TasksBuild()).Label(commandLabel("Go: Build Workspace")).OnClick(a.do(func() { a.runGoTask(tasks.Build) }))
			ui.Button(locales.TasksTest()).Label(commandLabel("Go: Test Workspace")).OnClick(a.do(func() { a.runGoTask(tasks.Test) }))
			a.when(func() bool { return a.task != nil && a.task.status == "taskRunning" }, func() {
				ui.Button(locales.TasksStop()).Label(commandLabel("Tasks: Stop")).OnClick(a.do(a.stopGoTask))
			})
		})
		on(a, func() *taskRun { return a.task }, func(run *taskRun) {
			if run == nil {
				ui.Text(locales.TasksEmpty()).Style(s.TextColor(theme.Of().Muted), s.Padding(12))
				return
			}
			a.taskRunView(run)
		})
	})
}

// taskRunView is the output of the task run, its locations linked.
func (a *App) taskRunView(run *taskRun) {
	ui.Text(a.text(func() string {
		return "go " + strings.Join(run.kind.Args(), " ") + " — " + taskStatusLabel(run.status)
	})).Style(s.FontSize(widget.FontSize(12)), s.Padding(4, 12))
	a.when(func() bool { return run.err != nil && run.status == "taskFailed" }, func() {
		ui.Text(a.text(func() string { return run.err.Error() })).Style(s.TextColor(theme.Of().Err), s.Padding(4, 12))
	})
	a.when(func() bool { _, truncated := run.outputLines(); return truncated }, func() {
		ui.Text(locales.TasksTruncated()).Style(s.TextColor(theme.Of().Muted), s.Padding(4, 12))
	})
	type line struct {
		i    int
		text string
	}
	lines := func() []line {
		a.track()
		texts, _ := run.outputLines()
		out := make([]line, len(texts))
		for i, t := range texts {
			out[i] = line{i, t}
		}
		return out
	}
	ui.List(lines, func(l line) int { return l.i }, func(l line, _ ui.ListRow) {
		path, pos, linked := taskLocation(a.root, l.text)
		if !linked {
			ui.Text(l.text).Style(s.FontSize(widget.FontSize(12)), s.Padding(2, 12)).Selectable()
			return
		}
		row := ui.ButtonBase().Style(s.Justify(s.Start), s.Width(s.Fill), s.Height(24), s.Padding(2, 12), s.Radius(4), s.Hover(s.Background(theme.Of().Pill))).Label(fmt.Sprintf("%s:%d:%d", path, pos.Line+1, pos.Col+1))
		row.OnClick(a.do(func() { a.openTaskLocation(path, pos) }))
		row.Children(func() {
			ui.Text(l.text).Style(s.FontSize(widget.FontSize(12)), s.SingleLine(true), s.TextColor(s.Palette.Accent)).TooltipTruncated()
		})
	}).Style(s.Grow(1), s.Width(s.Fill)).Label(locales.TasksTitle())
}
