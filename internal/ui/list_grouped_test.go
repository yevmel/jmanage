package ui

import (
	"fmt"
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

func TestGroupedRowsCombineMajorHeadings(t *testing.T) {
	model := newListModel(groupedTestItems(), ListOptions{Title: "Available JDKs", Grouped: true})
	wantOrder := []string{"oracle-27", "eclipse-27", "amazon-26"}
	for index, want := range wantOrder {
		if got := model.filtered[index].Value; got != want {
			t.Fatalf("item %d = %v, want %v", index, got, want)
		}
	}
	rows := model.buildRows()
	wantKinds := []listRowKind{rowGroup, rowItem, rowItem, rowGroup, rowItem}
	if len(rows) != len(wantKinds) {
		t.Fatalf("rows = %d, want %d", len(rows), len(wantKinds))
	}
	for index, want := range wantKinds {
		if rows[index].kind != want {
			t.Errorf("row %d kind = %v, want %v", index, rows[index].kind, want)
		}
	}
	if rows[0].groupLabel != "JDK 27" || rows[0].groupCount != 2 {
		t.Fatalf("first heading = %#v", rows[0])
	}
	if rows[3].groupLabel != "JDK 26" || rows[3].groupCount != 1 {
		t.Fatalf("second heading = %#v", rows[3])
	}
	view := model.View()
	if strings.Contains(view, "\n\nJDK 26") {
		t.Fatalf("blank line found between groups: %q", view)
	}
}

func TestGroupedHeadingCountsFollowFilter(t *testing.T) {
	model := newListModel(groupedTestItems(), ListOptions{Title: "Available JDKs", Grouped: true})
	for _, r := range "eclipse" {
		updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{r}})
		model = updated.(listModel)
	}
	rows := model.buildRows()
	if len(rows) != 2 || rows[0].kind != rowGroup || rows[0].groupCount != 1 || rows[0].groupLabel != "JDK 27" {
		t.Fatalf("filtered rows = %#v", rows)
	}
	view := model.View()
	if !strings.Contains(view, "1/3 JDKs") || strings.Contains(view, "JDK 26") {
		t.Fatalf("filtered view = %q", view)
	}
}

func TestGroupedNavigationSkipsHeadings(t *testing.T) {
	model := newListModel(groupedTestItems(), ListOptions{Title: "Available JDKs", Grouped: true, EnterEnabled: true})
	updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(listModel)
	if model.cursor != 1 || model.filtered[model.cursor].Value != "eclipse-27" {
		t.Fatalf("first Down cursor = %d", model.cursor)
	}
	updated, _ = model.Update(tea.KeyMsg{Type: tea.KeyDown})
	model = updated.(listModel)
	if model.cursor != 2 || model.filtered[model.cursor].Value != "amazon-26" {
		t.Fatalf("second Down cursor = %d", model.cursor)
	}
	updated, cmd := model.Update(tea.KeyMsg{Type: tea.KeyEnter})
	model = updated.(listModel)
	if cmd == nil || !model.selected || model.selection.Action != "enter" || model.selection.Item.Value != "amazon-26" {
		t.Fatalf("selection = %#v, selected = %v", model.selection, model.selected)
	}
}

func TestGroupedScrollingKeepsCursorAndFirstGroupHeadingVisible(t *testing.T) {
	items := scrollingGroupedItems()
	model := newListModel(items, ListOptions{Title: "Available JDKs", Grouped: true})
	model.height = 7 // Two visible rows after chrome, separator, and footer.
	for index := 0; index < len(items); index++ {
		assertGroupedCursorVisible(t, model)
		if index < len(items)-1 {
			updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyDown})
			model = updated.(listModel)
		}
	}
	for index := len(items) - 1; index >= 0; index-- {
		assertGroupedCursorVisible(t, model)
		if index > 0 {
			updated, _ := model.Update(tea.KeyMsg{Type: tea.KeyUp})
			model = updated.(listModel)
		}
	}
}

func TestGroupedLayoutUsesDisplayWidthAndTruncates(t *testing.T) {
	items := []ListItem{{
		Label:        "Azul Zulu Community™  27.0.1.1  a-very-long-sdk-name-that-needs-truncation",
		SearchText:   "azul zulu community",
		GroupLabel:   "JDK 27",
		GroupColumns: []string{"Azul Zulu Community™", "27.0.1.1", "a-very-long-sdk-name-that-needs-truncation"},
		Value:        "azul-27",
	}}
	model := newListModel(items, ListOptions{Title: "Available JDKs", Grouped: true, Footer: "↑/↓ navigate  type to filter  enter install  esc quit"})
	model.width = 77
	rows := model.buildRows()
	if got := lipgloss.Width(model.renderGroupedRow(rows[0])); got != 77 {
		t.Fatalf("heading width = %d, want 77", got)
	}
	row := model.renderGroupedRow(rows[1])
	if got := lipgloss.Width(row); got != 77 {
		t.Fatalf("row width = %d, want 77: %q", got, row)
	}
	if !strings.Contains(row, "Zulu Community™") {
		t.Fatalf("Unicode name was truncated at full width: %q", row)
	}

	model.width = 40
	if got := lipgloss.Width(model.renderGroupedRow(rows[0])); got != 40 {
		t.Fatalf("narrow heading width = %d, want 40", got)
	}
	narrowRow := model.renderGroupedRow(rows[1])
	if got := lipgloss.Width(narrowRow); got > 40 {
		t.Fatalf("narrow row width = %d: %q", got, narrowRow)
	}
	if !strings.Contains(narrowRow, "…") {
		t.Fatalf("narrow row was not truncated: %q", narrowRow)
	}
	for _, line := range strings.Split(strings.TrimSuffix(model.View(), "\n"), "\n") {
		if got := lipgloss.Width(line); got > 40 {
			t.Errorf("view line width = %d, want <= 40: %q", got, line)
		}
	}
	for _, width := range []int{5, 10, 20} {
		model.width = width
		model.input.SetValue("a very long filter value")
		for _, line := range strings.Split(strings.TrimSuffix(model.View(), "\n"), "\n") {
			if got := lipgloss.Width(line); got > width {
				t.Errorf("width %d: view line width = %d: %q", width, got, line)
			}
		}
	}
}

func TestGroupedListHighlightsCurrentItemIndependentlyOfCursor(t *testing.T) {
	items := groupedTestItems()
	items[2].Highlight = true // Eclipse Temurin moves to filtered index 1 after grouping.
	model := newListModel(items, ListOptions{Title: "Installed JDKs", Grouped: true})
	model.width = 77
	rows := model.buildRows()
	rowIndex := -1
	for index, row := range rows {
		if row.kind == rowItem && row.itemIndex == 1 {
			rowIndex = index
			break
		}
	}
	if rowIndex < 0 {
		t.Fatal("current item row not found")
	}
	rendered := model.renderGroupedRow(rows[rowIndex])
	if !strings.HasPrefix(rendered, "* ") {
		t.Fatalf("current item is not marked outside the cursor: %q", rendered)
	}
	if got := lipgloss.Width(rendered); got != 77 {
		t.Fatalf("current row width = %d, want 77", got)
	}
	model.moveCursor(1)
	rendered = model.renderGroupedRow(rows[rowIndex])
	if !strings.HasPrefix(rendered, "> ") {
		t.Fatalf("current cursor is not visible: %q", rendered)
	}
}

func TestGroupingIsOptional(t *testing.T) {
	model := newListModel(groupedTestItems(), ListOptions{Title: "Installed JDKs"})
	rows := model.buildRows()
	if len(rows) != len(model.filtered) {
		t.Fatalf("ungrouped rows = %d, want %d", len(rows), len(model.filtered))
	}
	for _, row := range rows {
		if row.kind != rowItem {
			t.Fatalf("unexpected heading in ungrouped list: %#v", row)
		}
	}
	if strings.Contains(model.View(), "─") {
		t.Fatal("ungrouped view contains a group rule")
	}
}

func assertGroupedCursorVisible(t *testing.T, model listModel) {
	t.Helper()
	rows := model.buildRows()
	cursorRow := model.cursorRow(rows)
	visible := model.visibleCount()
	if cursorRow < model.offset || cursorRow >= model.offset+visible {
		t.Fatalf("cursor row %d outside offset %d with %d visible rows", cursorRow, model.offset, visible)
	}
	if model.isFirstInGroup(model.cursor) && visible > 1 {
		headingRow := cursorRow - 1
		if headingRow < 0 || rows[headingRow].kind != rowGroup {
			t.Fatalf("first item in group has no preceding heading: %#v", rows)
		}
		if headingRow < model.offset || headingRow >= model.offset+visible {
			t.Fatalf("heading row %d outside offset %d with %d visible rows", headingRow, model.offset, visible)
		}
	}
}

func groupedTestItems() []ListItem {
	return []ListItem{
		{Label: "Oracle OpenJDK 27", SearchText: "oracle openjdk 27", GroupLabel: "JDK 27", GroupColumns: []string{"Oracle OpenJDK", "27.0.1.1", "openjdk-27"}, Value: "oracle-27"},
		{Label: "Amazon Corretto 26", SearchText: "amazon corretto 26", GroupLabel: "JDK 26", GroupColumns: []string{"Amazon Corretto", "26.0.2.1", "corretto-26"}, Value: "amazon-26"},
		{Label: "Eclipse Temurin 27", SearchText: "eclipse temurin 27", GroupLabel: "JDK 27", GroupColumns: []string{"Eclipse Temurin", "27.0.1.1", "temurin-27"}, Value: "eclipse-27"},
	}
}

func scrollingGroupedItems() []ListItem {
	groups := []struct {
		label string
		count int
	}{{label: "JDK 27", count: 3}, {label: "JDK 26", count: 2}, {label: "JDK 25", count: 2}}
	var items []ListItem
	for _, group := range groups {
		for index := 0; index < group.count; index++ {
			value := fmt.Sprintf("%s-%d", group.label, index)
			items = append(items, ListItem{
				Label:        value,
				SearchText:   value,
				GroupLabel:   group.label,
				GroupColumns: []string{value, "1.0.0", "sdk"},
				Value:        value,
			})
		}
	}
	return items
}
