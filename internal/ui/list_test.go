package ui

import (
	"bytes"
	"context"
	"io"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
)

func TestListFiltersImmediatelyAsUserTypes(t *testing.T) {
	model := newListModel(testListItems(), ListOptions{Title: "Available JDKs"})
	for _, r := range "temurin" {
		updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(listModel)
	}
	if model.input.Value() != "temurin" {
		t.Fatalf("filter = %q", model.input.Value())
	}
	if len(model.filtered) != 1 || model.filtered[0].Value != "adoptium-21" {
		t.Fatalf("filtered items = %#v", model.filtered)
	}
}

func TestListArrowNavigationAndScrolling(t *testing.T) {
	model := newListModel(testListItems(), ListOptions{Title: "Available JDKs"})
	model.height = 7
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(listModel)
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(listModel)
	if model.cursor != 2 || model.offset == 0 {
		t.Fatalf("cursor = %d, offset = %d", model.cursor, model.offset)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyUp})
	model = updated.(listModel)
	if model.cursor != 1 {
		t.Fatalf("cursor = %d, want 1", model.cursor)
	}
}

func TestListEnterReturnsHighlightedItem(t *testing.T) {
	model := newListModel(testListItems(), ListOptions{Title: "Available JDKs", EnterEnabled: true})
	model.moveCursor(1)
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(listModel)
	if cmd == nil {
		t.Fatal("expected quit command")
	}
	if !model.selected || model.selection.Action != "enter" || model.selection.Item.Value != "oracle-21" {
		t.Fatalf("selection = %#v, selected = %v", model.selection, model.selected)
	}
}

func TestListDeleteRequiresConfirmation(t *testing.T) {
	for _, grouped := range []bool{false, true} {
		model := newListModel(testListItems(), ListOptions{Title: "Installed JDKs", DeleteEnabled: true, Grouped: grouped})
		model.cursor = 1
		updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyDelete})
		model = updated.(listModel)
		if cmd != nil || model.selected {
			t.Fatal("Del acted without confirmation")
		}
		if view := model.View(); !strings.Contains(view, "Uninstall ") || !strings.Contains(view, "y uninstall") {
			t.Fatalf("view has no confirmation prompt: %q", view)
		}
		updated, cmd = model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("y")})
		model = updated.(listModel)
		if cmd == nil || !model.selected || model.selection.Action != "delete" || model.selection.Item.Value != "oracle-21" {
			t.Fatalf("selection = %#v", model.selection)
		}
	}
}

func TestListDeleteCanBeCancelled(t *testing.T) {
	for _, key := range []tea.KeyMsg{
		{Type: tea.KeyRunes, Runes: []rune("n")},
		{Type: tea.KeyEsc},
		{Type: tea.KeyEnter},
	} {
		model := newListModel(testListItems(), ListOptions{EnterEnabled: true, DeleteEnabled: true, Grouped: true})
		updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDelete})
		updated, cmd := updated.(listModel).Update(key)
		model = updated.(listModel)
		if cmd != nil || model.selected || model.confirmingDelete || model.input.Value() != "" {
			t.Errorf("%s did not only cancel: %#v", key, model.selection)
		}
	}
}

func TestListTypedDelIsFilterText(t *testing.T) {
	model := newListModel(testListItems(), ListOptions{DeleteEnabled: true})
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune("del")})
	model = updated.(listModel)
	if model.confirmingDelete || model.input.Value() != "del" {
		t.Fatalf("confirming = %v, filter = %q", model.confirmingDelete, model.input.Value())
	}
}

func TestListBackspaceEditsFilterInsteadOfDeletingItem(t *testing.T) {
	model := newListModel(testListItems(), ListOptions{Title: "Installed JDKs", DeleteEnabled: true})
	model.input.SetValue("abc")
	model.input.CursorEnd()
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyBackspace})
	model = updated.(listModel)
	if model.selected {
		t.Fatal("backspace selected an item")
	}
	if model.input.Value() != "ab" {
		t.Fatalf("filter = %q, want ab", model.input.Value())
	}
}

func TestListHighlightsCurrentItemIndependentlyOfCursor(t *testing.T) {
	items := testListItems()
	items[1].Highlight = true
	model := newListModel(items, ListOptions{Title: "Installed JDKs"})
	view := model.View()
	if !strings.Contains(view, "* OpenJDK 21.0.2") {
		t.Fatalf("current item is not marked: %q", view)
	}
	if strings.Contains(view, "> OpenJDK 21.0.2") {
		t.Fatalf("current item incorrectly appears as the cursor: %q", view)
	}
	model.moveCursor(1)
	view = model.View()
	if !strings.Contains(view, "> OpenJDK 21.0.2") {
		t.Fatalf("current cursor is not visible: %q", view)
	}
}

func TestWriteListPlainOutputAndEmptyText(t *testing.T) {
	items := testListItems()
	options := ListOptions{Columns: []string{"VERSION", "VENDOR"}, EmptyText: "No JDKs installed."}
	var output bytes.Buffer
	if err := WriteList(&output, items, options); err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(output.String(), "VERSION") || !strings.Contains(output.String(), "21.0.2") {
		t.Fatalf("output = %q", output.String())
	}
	if strings.Contains(output.String(), "\x1b") {
		t.Fatalf("output contains escapes: %q", output.String())
	}
	output.Reset()
	if err := WriteList(&output, nil, options); err != nil {
		t.Fatal(err)
	}
	if output.String() != "No JDKs installed.\n" {
		t.Fatalf("empty output = %q", output.String())
	}
}

func TestRunListReturnsEnterSelection(t *testing.T) {
	input, inputWriter := io.Pipe()
	defer input.Close()
	defer inputWriter.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	type result struct {
		selection ListSelection
		selected  bool
		err       error
	}
	finished := make(chan result, 1)
	var output bytes.Buffer
	go func() {
		selection, selected, err := RunList(ctx, input, &output, testListItems(), ListOptions{Title: "Available JDKs", EnterEnabled: true})
		finished <- result{selection: selection, selected: selected, err: err}
	}()
	go func() { _, _ = inputWriter.Write([]byte{13}) }()
	select {
	case result := <-finished:
		if result.err != nil {
			t.Fatal(result.err)
		}
		if !result.selected || result.selection.Action != "enter" || result.selection.Item.Value != "oracle-17" {
			t.Fatalf("selection = %#v, selected = %v", result.selection, result.selected)
		}
	case <-ctx.Done():
		t.Fatal("list did not return after Enter")
	}
}

func testListItems() []ListItem {
	return []ListItem{
		{Label: "OpenJDK 17.0.1  Oracle  openjdk-17", SearchText: "oracle openjdk 17.0.1 openjdk-17 17", Columns: []string{"17.0.1", "Oracle"}, Value: "oracle-17"},
		{Label: "OpenJDK 21.0.2  Oracle  openjdk-21", SearchText: "oracle openjdk 21.0.2 openjdk-21 21", Columns: []string{"21.0.2", "Oracle"}, Value: "oracle-21"},
		{Label: "Temurin 21.0.2  Adoptium  temurin-21", SearchText: "adoptium temurin 21.0.2 temurin-21 21", Columns: []string{"21.0.2", "Adoptium"}, Value: "adoptium-21"},
	}
}
