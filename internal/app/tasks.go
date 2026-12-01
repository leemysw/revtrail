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
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync/atomic"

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
	a.term.open, a.term.view, a.term.focus = true, panelTasks, nil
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
	gen, root, post := a.gen, a.root, a.post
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
			executable, err = exec.LookPath("go")
			if err == nil {
				err = tasks.Run(ctx, executable, root, kind, run.output)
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

func (a *App) taskView(c *ui.Context) {
	ui.Column(c).Fill().Children(func() {
		ui.Row(c).FillWidth().Padding(6, 12).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, locales.TasksTitle()).Bold().Grow(1)
			ui.Button(c, locales.TasksBuild()).Label(commandLabel("Go: Build Workspace")).OnClick(func() { a.runGoTask(tasks.Build) })
			ui.Button(c, locales.TasksTest()).Label(commandLabel("Go: Test Workspace")).OnClick(func() { a.runGoTask(tasks.Test) })
			if a.task != nil && a.task.status == "taskRunning" {
				ui.Button(c, locales.TasksStop()).Label(commandLabel("Tasks: Stop")).OnClick(a.stopGoTask)
			}
		})
		run := a.task
		if run == nil {
			ui.Text(c, locales.TasksEmpty()).TextColor(theme.Of(c).Muted).Padding(12)
			return
		}
		ui.Text(c, "go "+strings.Join(run.kind.Args(), " ")+" — "+taskStatusLabel(run.status)).FontSize(widget.FontSize(c, 12)).Padding(4, 12)
		if run.err != nil && run.status == "taskFailed" {
			ui.Text(c, run.err.Error()).TextColor(theme.Of(c).Err).Padding(4, 12)
		}
		lines, truncated := run.outputLines()
		if truncated {
			ui.Text(c, locales.TasksTruncated()).TextColor(theme.Of(c).Muted).Padding(4, 12)
		}
		ui.List(c, &a.taskList, len(lines), func(i int) {
			line := lines[i]
			path, pos, linked := taskLocation(a.root, line)
			if linked {
				row := ui.ButtonBase(c.Key(i)).Justify(ui.Start).FillWidth().Height(24).Padding(2, 12).Radius(4).Label(fmt.Sprintf("%s:%d:%d", path, pos.Line+1, pos.Col+1)).Tooltip(line)
				if row.Hovered() {
					row.Background(theme.Of(c).Pill)
				}
				row.OnClick(func() { a.openTaskLocation(path, pos) })
				row.Children(func() { ui.Text(c, line).FontSize(widget.FontSize(c, 12)).SingleLine().TextColor(c.Theme().Accent) })
			} else {
				ui.Text(c.Key(i), line).FontSize(widget.FontSize(c, 12)).Padding(2, 12).Selectable()
			}
		}).Grow(1).FillWidth().Label(locales.TasksTitle())
	})
}
