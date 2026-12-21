// Package ui contains Bubble Tea programs and non-interactive fallbacks.
package ui

import (
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"sync"

	"github.com/charmbracelet/bubbles/progress"
	"github.com/charmbracelet/bubbles/spinner"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	jprogress "jmanage/internal/progress"
)

// Operation performs work and reports its progress.
type Operation func(context.Context, jprogress.Reporter) error

// RunTask runs an operation with animated feedback in a TTY and plain
// start/finish messages otherwise.
func RunTask(ctx context.Context, input io.Reader, output io.Writer, interactive bool, title string, operation Operation) error {
	if operation == nil {
		return fmt.Errorf("task operation must not be nil")
	}
	if !interactive {
		fmt.Fprintf(output, "%s...\n", title)
		err := operation(ctx, nil)
		if err != nil {
			fmt.Fprintf(output, "%s failed\n", title)
			return err
		}
		fmt.Fprintf(output, "%s done\n", title)
		return nil
	}

	runCtx, cancel := context.WithCancel(ctx)
	defer cancel()
	events := make(chan taskEvent, 32)
	result := make(chan error, 1)
	var worker sync.WaitGroup
	worker.Add(1)
	go func() {
		defer worker.Done()
		reporter := jprogress.ReporterFunc(func(snapshot jprogress.Snapshot) {
			select {
			case events <- taskEvent{snapshot: snapshot}:
			case <-runCtx.Done():
			}
		})
		err := operation(runCtx, reporter)
		result <- err
		select {
		case events <- taskEvent{done: true, err: err}:
		case <-runCtx.Done():
		}
		close(events)
	}()

	model := newTaskModel(title, events, cancel)
	program := tea.NewProgram(model, tea.WithContext(runCtx), tea.WithInput(input), tea.WithOutput(output))
	finalModel, runErr := program.Run()
	runCtxErr := runCtx.Err()
	// Nothing drains events once the UI has exited, so release the worker before waiting for it.
	cancel()
	operationErr := <-result
	worker.Wait()
	if runErr != nil && runCtxErr == nil && errors.Is(operationErr, context.Canceled) {
		return runErr
	}
	if operationErr != nil {
		return operationErr
	}
	if runErr != nil && !errors.Is(runErr, tea.ErrProgramKilled) {
		return runErr
	}
	if ctx.Err() != nil {
		return ctx.Err()
	}
	if runCtxErr != nil {
		return runCtxErr
	}
	if task, ok := finalModel.(taskModel); ok && task.err != nil {
		return task.err
	}
	return nil
}

type taskEvent struct {
	snapshot jprogress.Snapshot
	done     bool
	err      error
}

type taskEventMsg struct{ event taskEvent }
type taskChannelClosedMsg struct{}

type taskModel struct {
	title    string
	spinner  spinner.Model
	bar      progress.Model
	events   <-chan taskEvent
	snapshot jprogress.Snapshot
	cancel   context.CancelFunc
	done     bool
	err      error
}

func newTaskModel(title string, events <-chan taskEvent, cancel context.CancelFunc) taskModel {
	spin := spinner.New(spinner.WithSpinner(spinner.Dot))
	spin.Style = lipgloss.NewStyle().Foreground(lipgloss.Color("42"))
	bar := progress.New(progress.WithWidth(24), progress.WithSolidFill("42"))
	bar.ShowPercentage = false
	return taskModel{title: title, spinner: spin, bar: bar, events: events, cancel: cancel}
}

func (m taskModel) Init() tea.Cmd {
	return tea.Batch(m.spinner.Tick, waitForTaskEvent(m.events))
}

func (m taskModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.KeyMsg:
		if msg.String() == "ctrl+c" {
			m.cancel()
			return m, tea.Quit
		}
	case taskEventMsg:
		if msg.event.done {
			m.done = true
			m.err = msg.event.err
			return m, tea.Quit
		}
		m.snapshot = msg.event.snapshot
		return m, waitForTaskEvent(m.events)
	case taskChannelClosedMsg:
		m.done = true
		m.err = fmt.Errorf("task stopped without a result")
		return m, tea.Quit
	case spinner.TickMsg:
		if !m.done {
			var cmd tea.Cmd
			m.spinner, cmd = m.spinner.Update(msg)
			return m, cmd
		}
	case tea.WindowSizeMsg:
		width := msg.Width - 50
		if width < 12 {
			width = 12
		}
		if width > 40 {
			width = 40
		}
		m.bar.Width = width
	}
	return m, nil
}

func (m taskModel) View() string {
	if m.done {
		if m.err != nil {
			return lipgloss.NewStyle().Foreground(lipgloss.Color("1")).Render("✗ "+m.title) + "\n"
		}
		return lipgloss.NewStyle().Foreground(lipgloss.Color("2")).Render("✓ "+m.title) + "\n"
	}
	phase := m.snapshot.Phase
	if phase == "" {
		phase = "Working"
	}
	details := ""
	if m.snapshot.Total > 0 {
		percent := float64(m.snapshot.Current) / float64(m.snapshot.Total)
		if percent > 1 {
			percent = 1
		}
		details = fmt.Sprintf("%s %3.0f%%  %s / %s",
			m.bar.ViewAs(percent), percent*100,
			formatBytes(m.snapshot.Current), formatBytes(m.snapshot.Total))
	} else if m.snapshot.Current > 0 {
		details = formatBytes(m.snapshot.Current)
	}
	line := strings.TrimSpace(fmt.Sprintf("%s %s  %s  %s", m.spinner.View(), m.title, phase, details))
	return line + "\n"
}

func waitForTaskEvent(events <-chan taskEvent) tea.Cmd {
	return func() tea.Msg {
		event, ok := <-events
		if !ok {
			return taskChannelClosedMsg{}
		}
		return taskEventMsg{event: event}
	}
}

func formatBytes(value int64) string {
	const unit = 1024
	if value < unit {
		return fmt.Sprintf("%d B", value)
	}
	divisor, exponent := int64(unit), 0
	for n := value / unit; n >= unit && exponent < 5; n /= unit {
		divisor *= unit
		exponent++
	}
	units := []string{"KiB", "MiB", "GiB", "TiB", "PiB", "EiB"}
	return fmt.Sprintf("%.1f %s", float64(value)/float64(divisor), units[exponent])
}
