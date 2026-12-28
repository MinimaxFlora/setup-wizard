// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"context"
	"os/exec"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/MinimaxFlora/setup-wizard/internal/ui"
)

// taskModel runs one long operation as a Bubble Tea command. It is
// cancellable through its context and is never re-run automatically:
// a failed side effect stays failed until the user asks again.
type taskModel struct {
	title  string
	spin   spinner.Model
	cancel context.CancelFunc
	done   bool
	start  time.Time
	after  func(a *App, out string, err error) tea.Cmd
}

type taskDoneMsg struct {
	out string
	err error
}

type execDoneMsg struct {
	title   string
	cleanup func()
	err     error
}

// reportModel shows a finished task's output.
type reportModel struct {
	title  string
	body   string
	isErr  bool
	scroll int
}

func (a *App) startTask(title string, run func(ctx context.Context) (string, error),
	after func(a *App, out string, err error) tea.Cmd) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	a.task = &taskModel{title: title, spin: sp, cancel: cancel, start: time.Now(), after: after}
	return tea.Batch(sp.Tick, func() tea.Msg {
		out, err := run(ctx)
		return taskDoneMsg{out: out, err: err}
	})
}

// reportTask is the default after-handler: show output or error.
func reportTask(title string) func(a *App, out string, err error) tea.Cmd {
	return func(a *App, out string, err error) tea.Cmd {
		if err != nil {
			a.report = &reportModel{title: title, body: err.Error(), isErr: true}
		} else {
			a.report = &reportModel{title: title, body: out}
		}
		return nil
	}
}

func (a *App) finishTask(msg taskDoneMsg) (tea.Model, tea.Cmd) {
	t := a.task
	a.task = nil
	if t == nil {
		return a, nil
	}
	t.done = true
	var cmd tea.Cmd
	if t.after != nil {
		cmd = t.after(a, msg.out, msg.err)
	}
	return a, tea.Batch(cmd, a.collectStatus())
}

// execInstaller suspends the panel and runs a verified .run installer
// attached to the real terminal, then resumes.
func (a *App) execInstaller(title, path string, cleanup func()) tea.Cmd {
	cmd := exec.Command(path)
	return tea.ExecProcess(cmd, func(err error) tea.Msg {
		return execDoneMsg{title: title, cleanup: cleanup, err: err}
	})
}

func (a *App) finishExec(msg execDoneMsg) (tea.Model, tea.Cmd) {
	if msg.cleanup != nil {
		msg.cleanup()
	}
	if msg.err != nil {
		a.report = &reportModel{title: msg.title, body: "安装程序退出异常: " + msg.err.Error(), isErr: true}
	} else {
		a.report = &reportModel{title: msg.title, body: msg.title + " 安装完成"}
	}
	return a, a.collectStatus()
}

func (a *App) taskCard(w int) []string {
	st := a.style()
	t := a.task
	elapsed := time.Since(t.start).Round(time.Second)
	body := []string{
		t.spin.View() + " " + st.Value(t.title+"…"),
		st.Dim("已用时 " + elapsed.String() + "，Esc 取消"),
	}
	return ui.Card(st, "正在执行", "", body, w)
}

func (a *App) reportCard(w int) []string {
	st := a.style()
	r := a.report
	inner := ui.InnerWidth(st, w)
	lines := wrapLines(strings.TrimSpace(r.body), inner)
	maxRows := a.height - 10
	if maxRows < 3 {
		maxRows = 3
	}
	if r.scroll > len(lines)-1 {
		r.scroll = len(lines) - 1
	}
	if r.scroll < 0 {
		r.scroll = 0
	}
	end := r.scroll + maxRows
	if end > len(lines) {
		end = len(lines)
	}
	body := lines[r.scroll:end]
	if r.isErr {
		for i := range body {
			body[i] = st.Colored(st.Err, body[i])
		}
	}
	badge := a.ic.OK
	if r.isErr {
		badge = a.ic.Err
	}
	return ui.Card(st, r.title, badge, body, w)
}
