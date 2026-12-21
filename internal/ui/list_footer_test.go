package ui

import (
	"strings"
	"testing"

	"github.com/charmbracelet/lipgloss"
)

func TestGroupedFooterInstructionsRenderOnePerLine(t *testing.T) {
	model := newListModel(groupedTestItems(), ListOptions{
		Title:   "Available JDKs",
		Grouped: true,
		Footer:  "↑/↓ navigate  type to filter  enter install  esc quit",
	})
	model.width = 77
	lines := strings.Split(strings.TrimSuffix(model.View(), "\n"), "\n")
	want := []string{"3/3 JDKs", "↑/↓ navigate", "type to filter", "enter install", "esc quit"}
	if len(lines) < len(want) {
		t.Fatalf("view has only %d lines: %q", len(lines), model.View())
	}
	footer := lines[len(lines)-len(want):]
	for index, expected := range want {
		if !strings.Contains(footer[index], expected) {
			t.Errorf("footer line %d = %q, want it to contain %q", index, footer[index], expected)
		}
	}
	if strings.Contains(model.View(), "↑/↓ navigate  type to filter") {
		t.Fatalf("instructions remain on one line: %q", model.View())
	}
}

func TestGroupedFooterSplitsEveryInstruction(t *testing.T) {
	model := newListModel(groupedTestItems(), ListOptions{
		Title:   "Installed JDKs",
		Grouped: true,
		Footer:  "↑/↓ move  filter  enter select  del uninstall  * current  esc quit",
	})
	lines := model.footerLines()
	want := []string{"3/3 JDKs", "↑/↓ move", "filter", "enter select", "del uninstall", "* current", "esc quit"}
	if len(lines) != len(want) {
		t.Fatalf("footer lines = %#v, want %#v", lines, want)
	}
	for index, expected := range want {
		if lines[index] != expected {
			t.Errorf("footer line %d = %q, want %q", index, lines[index], expected)
		}
	}
}

func TestGroupedFooterHasHorizontalSeparator(t *testing.T) {
	model := newListModel(groupedTestItems(), ListOptions{
		Title:   "Available JDKs",
		Grouped: true,
		Footer:  "↑/↓ navigate  type to filter  enter install  esc quit",
	})
	model.width = 40
	lines := strings.Split(strings.TrimSuffix(model.View(), "\n"), "\n")
	footerLineCount := len(model.footerLines())
	separatorIndex := len(lines) - footerLineCount - 1
	if separatorIndex < 0 {
		t.Fatalf("no footer separator in %q", model.View())
	}
	separator := lines[separatorIndex]
	if got := lipgloss.Width(separator); got != 40 {
		t.Fatalf("separator width = %d, want 40: %q", got, separator)
	}
	if strings.TrimSpace(separator) != strings.Repeat("─", 40) {
		t.Fatalf("separator = %q", separator)
	}
	if !strings.Contains(lines[separatorIndex+1], "3/3 JDKs") {
		t.Fatalf("separator is not immediately before the footer count: %q", lines[separatorIndex+1])
	}
}

func TestGroupedVisibleCountIncludesFooterLines(t *testing.T) {
	model := newListModel(groupedTestItems(), ListOptions{
		Title:   "Available JDKs",
		Grouped: true,
		Footer:  "↑/↓ navigate  type to filter  enter install  esc quit",
	})
	model.height = 20
	// Four chrome/separator lines plus five footer lines leaves eleven JDK rows.
	if got := model.visibleCount(); got != 11 {
		t.Fatalf("visible rows = %d, want 11", got)
	}
	model.options.Warning = "warning"
	if got := model.visibleCount(); got != 10 {
		t.Fatalf("visible rows with warning = %d, want 10", got)
	}
}
