package ui

import (
	"context"
	"fmt"
	"io"
	"strconv"
	"strings"
	"text/tabwriter"

	"github.com/charmbracelet/bubbles/textinput"
	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
)

// ListItem is one selectable row. Columns are used by WriteList; GroupColumns
// and GroupLabel are used only when ListOptions.Grouped is enabled.
type ListItem struct {
	Label        string
	SearchText   string
	Columns      []string
	GroupLabel   string
	GroupColumns []string
	Highlight    bool
	Value        any
}

// ListOptions configures interactive and plain list rendering.
type ListOptions struct {
	Title         string
	Warning       string
	EmptyText     string
	Footer        string
	Columns       []string
	EnterEnabled  bool
	DeleteEnabled bool
	Grouped       bool
}

// ListSelection describes the key and item that ended an interactive list.
type ListSelection struct {
	Item   ListItem
	Action string
}

// RunList displays a filterable list and returns the item selected with Enter
// or a confirmed Del. The boolean is false when the user exits without a selection.
func RunList(ctx context.Context, input io.Reader, output io.Writer, items []ListItem, options ListOptions) (ListSelection, bool, error) {
	model := newListModel(items, options)
	program := tea.NewProgram(model, tea.WithContext(ctx), tea.WithInput(input), tea.WithOutput(output), tea.WithAltScreen())
	finalModel, err := program.Run()
	if err != nil {
		return ListSelection{}, false, err
	}
	result, ok := finalModel.(listModel)
	if !ok {
		return ListSelection{}, false, fmt.Errorf("unexpected list model %T", finalModel)
	}
	return result.selection, result.selected, nil
}

// WriteList writes a stable plain-text table without terminal escapes.
func WriteList(output io.Writer, items []ListItem, options ListOptions) error {
	if len(items) == 0 {
		_, err := fmt.Fprintln(output, options.EmptyText)
		return err
	}
	writer := tabwriter.NewWriter(output, 0, 4, 2, ' ', 0)
	if len(options.Columns) > 0 {
		fmt.Fprintln(writer, strings.Join(options.Columns, "\t"))
	}
	for _, item := range items {
		if len(item.Columns) > 0 {
			fmt.Fprintln(writer, strings.Join(item.Columns, "\t"))
		} else {
			fmt.Fprintln(writer, item.Label)
		}
	}
	return writer.Flush()
}

type listModel struct {
	items     []ListItem
	filtered  []ListItem
	input     textinput.Model
	options   ListOptions
	cursor    int
	offset    int
	width     int
	height    int
	selection ListSelection
	selected  bool
	// confirmingDelete is set while the highlighted item awaits confirmation.
	confirmingDelete bool
}

func newListModel(items []ListItem, options ListOptions) listModel {
	input := textinput.New()
	input.Prompt = "Filter: "
	input.Placeholder = "Type to filter"
	input.Focus()
	if options.EmptyText == "" {
		options.EmptyText = "No items."
	}
	filtered := append([]ListItem(nil), items...)
	if options.Grouped {
		filtered = arrangeGroupedItems(filtered)
	}
	model := listModel{
		items:    items,
		filtered: filtered,
		input:    input,
		options:  options,
		width:    100,
		height:   24,
	}
	model.normalize()
	return model
}

func (m listModel) Init() tea.Cmd {
	return m.input.Focus()
}

func (m listModel) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.input.Width = max(10, msg.Width-12)
		m.normalize()
		return m, nil
	case tea.KeyMsg:
		if m.confirmingDelete {
			return m.updateDeleteConfirmation(msg)
		}
		// Match the key type: typed text "del" has the same string form as a key name.
		if msg.Type == tea.KeyDelete && m.options.DeleteEnabled {
			if len(m.filtered) > 0 {
				m.confirmingDelete = true
				m.normalize()
			}
			return m, nil
		}
		switch msg.String() {
		case "ctrl+c", "esc":
			return m, tea.Quit
		case "up":
			m.moveCursor(-1)
			return m, nil
		case "down":
			m.moveCursor(1)
			return m, nil
		case "enter":
			if m.options.EnterEnabled && len(m.filtered) > 0 {
				m.selectCurrent("enter")
				return m, tea.Quit
			}
			return m, nil
		}
	}

	previousFilter := m.input.Value()
	var cmd tea.Cmd
	m.input, cmd = m.input.Update(msg)
	if m.input.Value() != previousFilter {
		m.applyFilter()
	}
	return m, cmd
}

func (m listModel) updateDeleteConfirmation(msg tea.KeyMsg) (tea.Model, tea.Cmd) {
	switch msg.String() {
	case "ctrl+c":
		return m, tea.Quit
	case "y", "Y":
		m.selectCurrent("delete")
		return m, tea.Quit
	case "n", "N", "esc", "enter":
		m.confirmingDelete = false
		m.normalize()
	}
	return m, nil
}

func (m listModel) deletePrompt() string {
	label := strings.Join(strings.Fields(m.filtered[m.cursor].Label), " ")
	return "Uninstall " + label + "?"
}

func (m listModel) View() string {
	if m.options.Grouped {
		return m.viewGrouped()
	}
	return m.viewUngrouped()
}

func (m listModel) viewUngrouped() string {
	titleStyle := lipgloss.NewStyle().Bold(true)
	selectedStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("42"))
	currentStyle := lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("3"))
	currentCursorStyle := currentStyle.Underline(true)
	warningStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	footerStyle := lipgloss.NewStyle().Faint(true)

	lines := []string{titleStyle.Render(m.options.Title), m.input.View()}
	if m.options.Warning != "" {
		lines = append(lines, warningStyle.Render("Warning: "+m.options.Warning))
	}
	if len(m.filtered) == 0 {
		if len(m.items) == 0 && m.input.Value() == "" {
			lines = append(lines, m.options.EmptyText)
		} else {
			lines = append(lines, "No matching JDKs.")
		}
	} else {
		visible := m.visibleCount()
		end := min(m.offset+visible, len(m.filtered))
		for index := m.offset; index < end; index++ {
			item := m.filtered[index]
			prefix := "  "
			style := lipgloss.NewStyle()
			switch {
			case item.Highlight && index == m.cursor:
				prefix = "> "
				style = currentCursorStyle
			case item.Highlight:
				prefix = "* "
				style = currentStyle
			case index == m.cursor:
				prefix = "> "
				style = selectedStyle
			}
			lines = append(lines, style.Render(prefix+truncate(item.Label, max(10, m.width-2))))
		}
	}
	footer := strings.TrimSpace(fmt.Sprintf("%d/%d JDKs  %s", len(m.filtered), len(m.items), m.options.Footer))
	if m.confirmingDelete {
		lines = append(lines, warningStyle.Render(m.deletePrompt()+"  "+deleteConfirmKeys))
	} else {
		lines = append(lines, footerStyle.Render(footer))
	}
	return strings.Join(lines, "\n") + "\n"
}

var (
	groupedMajorStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{
		Light: "#0B5CAD",
		Dark:  "#6CB6FF",
	})
	groupedMutedStyle = lipgloss.NewStyle().Foreground(lipgloss.AdaptiveColor{
		Light: "#6A707A",
		Dark:  "#8D939E",
	})
	groupedSelectedStyle = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.AdaptiveColor{
		Light: "#00704A",
		Dark:  "#3DDC97",
	})
	groupedCurrentStyle       = lipgloss.NewStyle().Bold(true).Foreground(lipgloss.Color("3"))
	groupedCurrentCursorStyle = groupedCurrentStyle.Underline(true)
)

func (m listModel) viewGrouped() string {
	width := min(max(m.width, 1), 77)
	titleStyle := lipgloss.NewStyle().Bold(true)
	warningStyle := lipgloss.NewStyle().Foreground(lipgloss.Color("3"))
	filterInput := m.input
	if width < 12 {
		filterInput.Prompt = ""
		filterInput.Width = max(1, width)
	} else {
		filterInput.Width = max(1, width-12)
	}
	filterView := lipgloss.NewStyle().MaxWidth(width).Render(filterInput.View())
	lines := []string{titleStyle.Render(truncateDisplay(m.options.Title, width)), filterView}
	if m.options.Warning != "" {
		lines = append(lines, warningStyle.Render(truncateDisplay("Warning: "+m.options.Warning, width)))
	}
	lines = append(lines, "")
	if len(m.filtered) == 0 {
		if len(m.items) == 0 && m.input.Value() == "" {
			lines = append(lines, truncateDisplay(m.options.EmptyText, width))
		} else {
			lines = append(lines, truncateDisplay("No matching JDKs.", width))
		}
	} else {
		rows := m.buildRows()
		visible := m.visibleCount()
		end := min(m.offset+visible, len(rows))
		for index := m.offset; index < end; index++ {
			lines = append(lines, m.renderGroupedRow(rows[index]))
		}
	}
	lines = append(lines, groupedMutedStyle.Render(strings.Repeat("─", width)))
	for index, line := range m.footerLines() {
		if m.confirmingDelete && index == 0 {
			lines = append(lines, warningStyle.Bold(true).Render(truncateDisplay(line, width)))
			continue
		}
		lines = append(lines, groupedMutedStyle.Render(truncateDisplay(line, width)))
	}
	return strings.Join(lines, "\n") + "\n"
}

type listRowKind uint8

const (
	rowItem listRowKind = iota
	rowGroup
)

type listRow struct {
	kind       listRowKind
	itemIndex  int
	groupLabel string
	groupCount int
}

func (m listModel) buildRows() []listRow {
	rows := make([]listRow, 0, len(m.filtered)*2)
	if !m.options.Grouped {
		for index := range m.filtered {
			rows = append(rows, listRow{kind: rowItem, itemIndex: index})
		}
		return rows
	}
	counts := make(map[string]int)
	for _, item := range m.filtered {
		counts[item.GroupLabel]++
	}
	for index, item := range m.filtered {
		if index == 0 || item.GroupLabel != m.filtered[index-1].GroupLabel {
			rows = append(rows, listRow{
				kind:       rowGroup,
				itemIndex:  -1,
				groupLabel: item.GroupLabel,
				groupCount: counts[item.GroupLabel],
			})
		}
		rows = append(rows, listRow{kind: rowItem, itemIndex: index})
	}
	return rows
}

func arrangeGroupedItems(items []ListItem) []ListItem {
	order := make([]string, 0)
	groups := make(map[string][]ListItem)
	for _, item := range items {
		label := item.GroupLabel
		if _, exists := groups[label]; !exists {
			order = append(order, label)
		}
		groups[label] = append(groups[label], item)
	}
	arranged := make([]ListItem, 0, len(items))
	for _, label := range order {
		arranged = append(arranged, groups[label]...)
	}
	return arranged
}

func (m listModel) renderGroupedRow(row listRow) string {
	width := min(max(m.width, 1), 77)
	if row.kind == rowGroup {
		return renderGroupHeading(row, width)
	}
	item := m.filtered[row.itemIndex]
	name, version, sdkName := groupedCellValues(item)
	nameWidth, versionWidth, sdkWidth := groupedColumnWidths(width)
	prefix := "  "
	selected := row.itemIndex == m.cursor
	switch {
	case item.Highlight && selected:
		prefix = "> "
	case item.Highlight:
		prefix = "* "
	case selected:
		prefix = "> "
	}
	if width < 2 {
		raw := truncateDisplay(prefix+name+version+sdkName, width)
		switch {
		case item.Highlight && selected:
			return groupedCurrentCursorStyle.Render(raw)
		case item.Highlight:
			return groupedCurrentStyle.Render(raw)
		case selected:
			return groupedSelectedStyle.Render(raw)
		default:
			return raw
		}
	}
	nameCell := fitCell(name, nameWidth)
	versionCell := fitCell(version, versionWidth)
	sdkCell := fitCell(sdkName, sdkWidth)
	raw := prefix + nameCell + versionCell + sdkCell
	switch {
	case item.Highlight && selected:
		return groupedCurrentCursorStyle.Render(raw)
	case item.Highlight:
		return groupedCurrentStyle.Render(raw)
	case selected:
		return groupedSelectedStyle.Render(raw)
	default:
		return prefix + nameCell + groupedMutedStyle.Render(versionCell) + groupedMutedStyle.Render(sdkCell)
	}
}

func groupedCellValues(item ListItem) (string, string, string) {
	if len(item.GroupColumns) >= 3 {
		return item.GroupColumns[0], item.GroupColumns[1], item.GroupColumns[2]
	}
	return item.Label, "", ""
}

func groupedColumnWidths(width int) (int, int, int) {
	content := max(0, width-2)
	if content == 0 {
		return 0, 0, 0
	}
	nameWidth := content * 38 / 75
	versionWidth := content * 21 / 75
	sdkWidth := content - nameWidth - versionWidth
	return nameWidth, versionWidth, sdkWidth
}

func renderGroupHeading(row listRow, width int) string {
	label := row.groupLabel
	suffix := " " + strconv.Itoa(row.groupCount)
	prefix := label + " "
	ruleWidth := width - lipgloss.Width(prefix) - lipgloss.Width(suffix)
	if ruleWidth < 1 {
		labelWidth := width - lipgloss.Width(suffix)
		if labelWidth > 0 {
			return groupedMajorStyle.Render(truncateDisplay(label, labelWidth)) + groupedMutedStyle.Render(suffix)
		}
		return groupedMutedStyle.Render(truncateDisplay(suffix, width))
	}
	rule := strings.Repeat("─", ruleWidth)
	return groupedMajorStyle.Render(label) + groupedMutedStyle.Render(" "+rule+suffix)
}

func fitCell(value string, width int) string {
	if width <= 0 {
		return ""
	}
	value = strings.ReplaceAll(value, "\n", " ")
	value = strings.ReplaceAll(value, "\r", " ")
	contentWidth := width
	if width > 2 {
		contentWidth = width - 2
	}
	truncated := truncateDisplay(value, contentWidth)
	padding := max(0, width-lipgloss.Width(truncated))
	return truncated + strings.Repeat(" ", padding)
}

func truncateDisplay(value string, width int) string {
	if width <= 0 {
		return ""
	}
	if lipgloss.Width(value) <= width {
		return value
	}
	if width == 1 {
		return "…"
	}
	var builder strings.Builder
	used := 0
	for _, r := range value {
		runeWidth := lipgloss.Width(string(r))
		if used+runeWidth > width-1 {
			break
		}
		builder.WriteRune(r)
		used += runeWidth
	}
	return builder.String() + "…"
}

func (m *listModel) selectCurrent(action string) {
	m.selection = ListSelection{Item: m.filtered[m.cursor], Action: action}
	m.selected = true
}

func (m *listModel) applyFilter() {
	filter := strings.ToLower(strings.TrimSpace(m.input.Value()))
	m.filtered = m.filtered[:0]
	for _, item := range m.items {
		if filter == "" || strings.Contains(strings.ToLower(item.SearchText), filter) {
			m.filtered = append(m.filtered, item)
		}
	}
	if m.options.Grouped {
		m.filtered = arrangeGroupedItems(m.filtered)
	}
	m.cursor = 0
	m.offset = 0
	m.normalize()
}

func (m *listModel) moveCursor(delta int) {
	if len(m.filtered) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	m.cursor = max(0, min(m.cursor+delta, len(m.filtered)-1))
	m.normalize()
}

func (m *listModel) normalize() {
	if len(m.filtered) == 0 {
		m.cursor = 0
		m.offset = 0
		return
	}
	if m.cursor >= len(m.filtered) {
		m.cursor = len(m.filtered) - 1
	}
	rows := m.buildRows()
	visible := m.visibleCount()
	cursorRow := m.cursorRow(rows)
	if cursorRow < m.offset {
		m.offset = cursorRow
	}
	if cursorRow >= m.offset+visible {
		m.offset = cursorRow - visible + 1
	}
	if m.options.Grouped && visible > 1 && m.isFirstInGroup(m.cursor) && cursorRow > 0 && rows[cursorRow-1].kind == rowGroup && cursorRow-1 < m.offset {
		m.offset = cursorRow - 1
	}
	maxOffset := max(0, len(rows)-visible)
	m.offset = max(0, min(m.offset, maxOffset))
}

func (m listModel) cursorRow(rows []listRow) int {
	for index, row := range rows {
		if row.kind == rowItem && row.itemIndex == m.cursor {
			return index
		}
	}
	return 0
}

func (m listModel) isFirstInGroup(itemIndex int) bool {
	if !m.options.Grouped || itemIndex < 0 || itemIndex >= len(m.filtered) {
		return false
	}
	return itemIndex == 0 || m.filtered[itemIndex-1].GroupLabel != m.filtered[itemIndex].GroupLabel
}

const deleteConfirmKeys = "y uninstall  n cancel"

func (m listModel) footerLines() []string {
	first, footer := fmt.Sprintf("%d/%d JDKs", len(m.filtered), len(m.items)), m.options.Footer
	if m.confirmingDelete {
		first, footer = m.deletePrompt(), deleteConfirmKeys
	}
	lines := []string{first}
	for _, part := range strings.Split(footer, "  ") {
		instruction := strings.TrimSpace(part)
		if instruction != "" {
			lines = append(lines, instruction)
		}
	}
	return lines
}

func (m listModel) visibleCount() int {
	reserved := 5
	if m.options.Grouped {
		reserved = 4 + len(m.footerLines())
	}
	if m.options.Warning != "" {
		reserved++
	}
	return max(1, m.height-reserved)
}

func truncate(value string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(value)
	if len(runes) <= width {
		return value
	}
	if width == 1 {
		return "…"
	}
	return string(runes[:width-1]) + "…"
}
