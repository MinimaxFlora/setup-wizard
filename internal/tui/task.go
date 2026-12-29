// SPDX-License-Identifier: MIT
// Adapted from EasySB (github.com/MinimaxFlora/EasySB), same author.
package tui

import (
	"context"
	"fmt"
	"strings"
	"time"

	"charm.land/bubbles/v2/spinner"
	tea "charm.land/bubbletea/v2"

	"github.com/MinimaxFlora/zerotools/internal/theme"
	"github.com/MinimaxFlora/zerotools/internal/ui"
)

// Never re-run automatically: a failed side effect stays failed until the user asks again.
type taskModel struct {
	title  string
	spin   spinner.Model
	cancel context.CancelFunc
	done   bool
	start  time.Time
	after  func(a *App, out string, err error) tea.Cmd
	lines  []string
	scroll int // lines scrolled up from the bottom; 0 follows
	logCh  chan string
	// quiet tasks (plugin installs) show stage + progress bar, not raw logs.
	quiet     bool
	progDone  int64
	progTotal int64
	progAt    time.Time
	progRate  float64 // bytes per second, smoothed
}

type taskDoneMsg struct {
	out string
	err error
}

type taskLogMsg string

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

// Log lines stream in-frame; Esc cancels the context, killing any child process.
func (a *App) startStreamTask(title string,
	run func(ctx context.Context, log func(string)) (string, error),
	after func(a *App, out string, err error) tea.Cmd) tea.Cmd {
	return a.startStreamTaskMode(title, run, after, false)
}

func (a *App) startStreamTaskMode(title string,
	run func(ctx context.Context, log func(string)) (string, error),
	after func(a *App, out string, err error) tea.Cmd, quiet bool) tea.Cmd {
	ctx, cancel := context.WithCancel(context.Background())
	sp := spinner.New(spinner.WithSpinner(spinner.MiniDot))
	logCh := make(chan string, 256)
	a.task = &taskModel{title: title, spin: sp, cancel: cancel, start: time.Now(), after: after, logCh: logCh, quiet: quiet}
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

// setProgress records a download sample and smooths the transfer rate.
func (t *taskModel) setProgress(done, total int64) {
	now := time.Now()
	if !t.progAt.IsZero() && done > t.progDone {
		if dt := now.Sub(t.progAt).Seconds(); dt > 0 {
			rate := float64(done-t.progDone) / dt
			if t.progRate == 0 {
				t.progRate = rate
			} else {
				t.progRate = t.progRate*0.6 + rate*0.4
			}
		}
	}
	t.progDone, t.progTotal, t.progAt = done, total, now
}

func humanSize(n int64) string {
	const unit = 1024
	if n < unit {
		return fmt.Sprintf("%d B", n)
	}
	div, exp := int64(unit), 0
	for v := n / unit; v >= unit; v /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.1f %ciB", float64(n)/float64(div), "KMGT"[exp])
}

// progressBar renders one bar with percent, sizes and rate.
func (t *taskModel) progressBar(width int) string {
	if width < 10 {
		width = 10
	}
	frac := 0.0
	if t.progTotal > 0 {
		frac = float64(t.progDone) / float64(t.progTotal)
	}
	if frac > 1 {
		frac = 1
	}
	filled := int(frac * float64(width))
	bar := strings.Repeat("█", filled) + strings.Repeat("░", width-filled)
	text := fmt.Sprintf("%s %.0f%% %s", bar, frac*100, humanSize(t.progDone))
	if t.progTotal > 0 {
		text += " / " + humanSize(t.progTotal)
	}
	if t.progRate > 0 {
		text += "  " + humanSize(int64(t.progRate)) + "/s"
	}
	return text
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
	if t.quiet {
		if stage := lastStageLine(t.lines); stage != "" {
			body = append(body, st.Dim(theme.Truncate(stage, inner)))
		}
		if t.progDone > 0 {
			body = append(body, st.Accented(theme.Truncate(t.progressBar(inner/2), inner)))
		}
		return ui.Card(st, a.t("task.running"), "", body, w)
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

// lastStageLine is the newest step line, skipping raw installer output.
func lastStageLine(lines []string) string {
	for i := len(lines) - 1; i >= 0; i-- {
		if strings.HasSuffix(lines[i], "…") || strings.HasSuffix(lines[i], "...") {
			return lines[i]
		}
	}
	return ""
}

// errorLines extracts the lines that explain a failure, not the whole log.
func errorLines(lines []string) []string {
	var out []string
	for _, line := range lines {
		low := strings.ToLower(line)
		for _, kw := range []string{"error", "failed", "failure", "not found", "no space", "permission", "checksum", "错误", "失败"} {
			if strings.Contains(low, kw) {
				out = append(out, line)
				break
			}
		}
	}
	if len(out) == 0 && len(lines) > 0 {
		out = lines[max(0, len(lines)-5):]
	}
	if len(out) > 8 {
		out = out[len(out)-8:]
	}
	return out
}
