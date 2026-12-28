// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"context"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/MinimaxFlora/setup-wizard/internal/theme"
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
	lines  []string // streamed log lines, rendered inside the frame
	scroll int      // lines scrolled up from the bottom; 0 follows
	logCh  chan string
}

type taskDoneMsg struct {
	out string
	err error
}

type taskLogMsg string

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

// startStreamTask runs a long operation whose log lines stream into
// the task card's viewport as they arrive (plugin installs). The
// operation never leaves the TUI frame; Esc cancels its context,
// which kills any child process it started.
func (a *App) startStreamTask(title string,
	run func(ctx context.Context, log func(string)) (string, error),
	after func(a *App, out string, err error) tea.Cmd) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	logCh := make(chan string, 256)
	a.task = &taskModel{title: title, spin: sp, cancel: cancel, start: time.Now(), after: after, logCh: logCh}
	log := func(line string) {
		select {
		case logCh <- line:
		default: // never block the worker on a full UI buffer
		}
	}
	return tea.Batch(sp.Tick, listenLog(logCh), func() tea.Msg {
		out, err := run(ctx, log)
		return taskDoneMsg{out: out, err: err}
	})
}

func listenLog(ch chan string) tea.Cmd {
	return func() tea.Msg { return taskLogMsg(<-ch) }
}

// reportTask is the default after-handler: show output or error.
func reportTask(title string) func(a *App, out string, err error) tea.Cmd {
	return func(a *App, out string, err error) tea.Cmd {
		if err != nil {
			a.report = &reportModel{title: title, body: a.tr.Format(err), isErr: true}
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
	a.lastLog = t.lines
	var cmd tea.Cmd
	if t.after != nil {
		cmd = t.after(a, msg.out, msg.err)
	}
	return a, tea.Batch(cmd, a.collectStatus())
}

func (a *App) taskCard(w int) []string {
	st := a.style()
	t := a.task
	inner := ui.InnerWidth(st, w)
	elapsed := time.Since(t.start).Round(time.Second)
	body := []string{
		t.spin.View() + " " + st.Value(t.title+"…"),
		st.Dim(a.t("task.elapsed", elapsed.String())),
	}
	if len(t.lines) > 0 {
		maxRows := a.height - 12
		if maxRows < 3 {
			maxRows = 3
		}
		end := len(t.lines) - t.scroll
		if end < 0 {
			end = 0
		}
		start := end - maxRows
		if start < 0 {
			start = 0
		}
		for _, line := range t.lines[start:end] {
			body = append(body, st.Dim(theme.Truncate(line, inner)))
		}
	}
	return ui.Card(st, a.t("task.running"), "", body, w)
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
