package ui

import (
	"bytes"
	"context"
	"errors"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"

	jprogress "jmanage/internal/progress"
)

func TestTaskModelShowsDeterminateProgress(t *testing.T) {
	model := newTaskModel("Installing JDK", nil, func() {})
	model.snapshot = jprogress.Snapshot{Phase: "Downloading", Current: 50, Total: 100}
	view := model.View()
	for _, expected := range []string{"Installing JDK", "Downloading", "50%", "50 B / 100 B"} {
		if !strings.Contains(view, expected) {
			t.Errorf("view %q does not contain %q", view, expected)
		}
	}
}

func TestTaskModelDoesNotInventPercentage(t *testing.T) {
	model := newTaskModel("Installing JDK", nil, func() {})
	model.snapshot = jprogress.Snapshot{Phase: "Downloading", Current: 2048}
	view := model.View()
	if strings.Contains(view, "%") {
		t.Fatalf("unknown-total view contains percentage: %q", view)
	}
	if !strings.Contains(view, "2.0 KiB") {
		t.Fatalf("view does not contain bytes: %q", view)
	}
}

func TestRunTaskNonInteractiveIsPlain(t *testing.T) {
	var output bytes.Buffer
	err := RunTask(context.Background(), strings.NewReader(""), &output, false, "Installing JDK", func(ctx context.Context, reporter jprogress.Reporter) error {
		jprogress.Send(reporter, jprogress.Snapshot{Phase: "Downloading", Current: 1, Total: 2})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "Installing JDK...") || !strings.Contains(output.String(), "Installing JDK done") {
		t.Fatalf("output = %q", output.String())
	}
	if strings.Contains(output.String(), "\x1b") {
		t.Fatalf("output contains terminal escapes: %q", output.String())
	}
}

func TestRunTaskReturnsOperationError(t *testing.T) {
	want := errors.New("download failed")
	var output bytes.Buffer
	err := RunTask(context.Background(), strings.NewReader(""), &output, false, "Installing JDK", func(context.Context, jprogress.Reporter) error {
		return want
	})
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}

func TestRunTaskInteractiveCompletes(t *testing.T) {
	input, inputWriter := io.Pipe()
	defer input.Close()
	defer inputWriter.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	var output bytes.Buffer
	finished := make(chan error, 1)
	go func() {
		finished <- RunTask(ctx, input, &output, true, "Working", func(ctx context.Context, reporter jprogress.Reporter) error {
			jprogress.Send(reporter, jprogress.Snapshot{Phase: "Downloading", Current: 1, Total: 2})
			return nil
		})
	}()
	select {
	case err := <-finished:
		if err != nil {
			t.Fatalf("RunTask returned %v", err)
		}
	case <-ctx.Done():
		t.Fatal("interactive task did not complete")
	}
}

func TestRunTaskInteractiveCancellation(t *testing.T) {
	input, inputWriter := io.Pipe()
	defer input.Close()
	defer inputWriter.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	started := make(chan struct{})
	finished := make(chan error, 1)
	var output bytes.Buffer
	go func() {
		finished <- RunTask(ctx, input, &output, true, "Working", func(ctx context.Context, reporter jprogress.Reporter) error {
			close(started)
			<-ctx.Done()
			return ctx.Err()
		})
	}()
	<-started
	if _, err := inputWriter.Write([]byte{3}); err != nil {
		t.Fatal(err)
	}
	select {
	case err := <-finished:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled", err)
		}
	case <-ctx.Done():
		t.Fatal("interactive cancellation did not complete")
	}
}

func TestTaskModelCancelKeyCancelsContext(t *testing.T) {
	cancelled := false
	model := newTaskModel("Working", nil, func() { cancelled = true })
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyCtrlC})
	if !cancelled {
		t.Fatal("cancel function was not called")
	}
	if cmd == nil {
		t.Fatal("expected quit command")
	}
	if updated.(taskModel).done {
		t.Fatal("cancellation should let the operation return its result")
	}
}

type failingReader struct{ err error }

func (r failingReader) Read([]byte) (int, error) { return 0, r.err }

func TestRunTaskReturnsWhenUIFails(t *testing.T) {
	want := errors.New("terminal is gone")
	finished := make(chan error, 1)
	go func() {
		finished <- RunTask(context.Background(), failingReader{want}, io.Discard, true, "Working", func(ctx context.Context, reporter jprogress.Reporter) error {
			for ctx.Err() == nil {
				jprogress.Send(reporter, jprogress.Snapshot{Phase: "Downloading", Current: 1})
			}
			return ctx.Err()
		})
	}()
	select {
	case err := <-finished:
		if !errors.Is(err, want) {
			t.Fatalf("error = %v, want %v", err, want)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("RunTask hung after the UI failed")
	}
}
