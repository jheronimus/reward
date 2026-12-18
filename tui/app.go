package tui

import (
	"fmt"
	"os"
	"strings"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"github.com/charmbracelet/x/ansi"
	"golang.org/x/term"

	"reward/rom"
)

type ViewMode int

const (
	ViewTopMenu ViewMode = iota
	ViewSubmenu
)

type ModalMode int

const (
	ModalNone ModalMode = iota
	ModalSave
	ModalQuit
)

type TopMenuItem struct {
	Label       string
	ClusterIdx  int
	IsAction    bool
	Action      string // "SAVE", "EXIT"
	Description string
}

type Model struct {
	rom             *rom.ROM
	table           *rom.Table
	romPath         string
	viewMode        ViewMode
	modalMode       ModalMode
	topMenuRow      int
	topMenuCol      int
	activeTab       int
	modified        bool
	statusMsg       string
	width           int
	height          int
	initialDefaults map[*rom.Setting]uint16
	oldDefaults     map[*rom.Setting]uint16

	// WYSIWYG Submenu State
	gridCol        int
	gridRow        int
	gridTop        int
	inHiddenDrawer bool
	hiddenIdx      int
	hiddenTop      int
	isMoving       bool
	movingItem     *rom.Setting
	movingOrigX    byte
	movingOrigY    byte
}

// NewModel initializes a Bubble Tea TUI model with the given ROM and dimensions.
func NewModel(r *rom.ROM, romPath string, initialWidth, initialHeight int) Model {
	if initialWidth <= 0 {
		initialWidth = 80
	}
	if initialHeight <= 0 {
		initialHeight = 25
	}

	initDefaults := make(map[*rom.Setting]uint16)
	if r != nil && r.Table != nil {
		for _, it := range r.Items() {
			initDefaults[it] = it.SetupDefault
		}
	}

	m := Model{
		rom:             r,
		table:           r.Table,
		romPath:         romPath,
		viewMode:        ViewTopMenu,
		modalMode:       ModalNone,
		topMenuRow:      0,
		topMenuCol:      0,
		activeTab:       0,
		modified:        false,
		statusMsg:       "Enter: Select │ ↑↓→←: Navigate │ F10: Save │ Esc: Quit",
		width:           initialWidth,
		height:          initialHeight,
		initialDefaults: initDefaults,
		oldDefaults:     make(map[*rom.Setting]uint16),
	}
	m.updateDimensions()
	return m
}

// Run starts the Bubble Tea event loop for this model.
func (m Model) Run() error {
	p := tea.NewProgram(m, tea.WithAltScreen(), tea.WithMouseCellMotion())
	_, err := p.Run()
	return err
}

// Run starts the interactive TUI program for the given ROM.
func Run(r *rom.ROM, romPath string) error {
	w, h, err := term.GetSize(int(os.Stdout.Fd()))
	if err != nil || w <= 0 || h <= 0 {
		w, h = 80, 25
	}
	return NewModel(r, romPath, w, h).Run()
}

// clusters returns the list of setup menu categories present in the table.
func (m *Model) clusters() []rom.Menu {
	if m.table != nil && len(m.table.Menus) > 0 {
		return m.table.Menus
	}
	if m.table != nil && len(m.table.Items) > 0 {
		return []rom.Menu{
			{Name: "Setup Items", Items: m.table.Items},
		}
	}
	return nil
}

var clusterDescs = []struct {
	keywords []string
	desc     string
}{
	{[]string{"STANDARD", "CMOS"}, "Time, Date, Hard Disk Type, Floppy Drives..."},
	{[]string{"BIOS"}, "Virus Protection, Boot Sequence, Shadow RAM..."},
	{[]string{"CHIPSET"}, "DRAM Timing, AGP Aperture, Cache & Chipset Configuration..."},
	{[]string{"POWER"}, "Advanced Power Management, Sleep Timers, Suspend & ACPI..."},
	{[]string{"PNP", "PCI"}, "PCI Latency, IRQ & DMA Assignment, Slot Resources..."},
	{[]string{"PERIPHERAL"}, "IDE Controllers, COM, LPT Ports, Onboard Devices..."},
	{[]string{"CPU", "HARDWARE", "HEALTH", "SEEPU"}, "CPU Speed, Voltage, Fan Speed & Hardware Monitoring..."},
	{[]string{"PASSWORD"}, "Supervisor & User Security Password Settings..."},
}

// clusterDescription returns a contextual help summary string for a menu name.
func clusterDescription(name string) string {
	upper := strings.ToUpper(name)
	for _, entry := range clusterDescs {
		for _, kw := range entry.keywords {
			if strings.Contains(upper, kw) {
				return entry.desc
			}
		}
	}
	return fmt.Sprintf("Setup options and registers for %s...", name)
}

// classifyTopMenuItem routes a menu into the left or right main setup menu column.
func classifyTopMenuItem(name string) (col int, prepend bool) {
	upper := strings.ToUpper(name)
	switch {
	case strings.Contains(upper, "STANDARD") || strings.Contains(upper, "CMOS"):
		return 0, true
	case strings.Contains(upper, "PERIPHERAL"):
		return 1, true
	case upper == "PCI REGISTERS":
		return 1, false
	case strings.Contains(upper, "BIOS") || strings.Contains(upper, "CHIPSET") || strings.Contains(upper, "POWER") || strings.Contains(upper, "PNP") || strings.Contains(upper, "PCI"):
		return 0, false
	default:
		return 1, false
	}
}

// topMenuItems returns the structured list of left- and right-column main menu items.
func (m *Model) topMenuItems() (left, right []TopMenuItem) {
	cls := m.clusters()
	var leftClusters []TopMenuItem
	var rightClusters []TopMenuItem

	for i, c := range cls {
		item := TopMenuItem{
			Label:       strings.ToUpper(c.Name),
			ClusterIdx:  i,
			Description: clusterDescription(c.Name),
		}
		col, prepend := classifyTopMenuItem(c.Name)
		if col == 0 {
			if prepend {
				leftClusters = append([]TopMenuItem{item}, leftClusters...)
			} else {
				leftClusters = append(leftClusters, item)
			}
		} else {
			if prepend {
				rightClusters = append([]TopMenuItem{item}, rightClusters...)
			} else {
				rightClusters = append(rightClusters, item)
			}
		}
	}

	left = leftClusters
	var actionItems []TopMenuItem
	actionItems = append(actionItems,
		TopMenuItem{
			Label:       "SAVE & EXIT SETUP",
			ClusterIdx:  -1,
			IsAction:    true,
			Action:      "SAVE",
			Description: "Save all changes to ROM file and exit utility...",
		},
		TopMenuItem{
			Label:       "EXIT WITHOUT SAVING",
			ClusterIdx:  -1,
			IsAction:    true,
			Action:      "EXIT",
			Description: "Discard all changes and exit without saving to ROM...",
		},
	)
	right = append(rightClusters, actionItems...)

	// If left is empty (unusual category names), split evenly
	if len(left) == 0 {
		all := right
		n := (len(all) + 1) / 2
		left = all[:n]
		right = all[n:]
	}

	return left, right
}

// currentTopItem returns the currently highlighted item on the top-level menu screen.
func (m *Model) currentTopItem() *TopMenuItem {
	left, right := m.topMenuItems()
	if m.topMenuCol == 0 {
		if len(left) == 0 {
			return nil
		}
		row := min(m.topMenuRow, len(left)-1)
		return &left[row]
	}
	if len(right) == 0 {
		return nil
	}
	row := min(m.topMenuRow, len(right)-1)
	return &right[row]
}

// currentItems returns all settings belonging to the active submenu tab.
func (m *Model) currentItems() []*rom.Setting {
	cls := m.clusters()
	if len(cls) == 0 {
		return nil
	}
	if m.activeTab < 0 || m.activeTab >= len(cls) {
		m.activeTab = 0
	}
	return cls[m.activeTab].Items
}

// splitCurrentItems partitions the active menu's settings into visible items and hidden drawer items.
func (m *Model) splitCurrentItems() (visible, hidden []*rom.Setting) {
	for _, it := range m.currentItems() {
		if it.IsHidden() {
			hidden = append(hidden, it)
		} else {
			visible = append(visible, it)
		}
	}
	return visible, hidden
}

// gridItemAt returns the visible setup item located at the specified screen grid coordinate.
func (m *Model) gridItemAt(col, row int) *rom.Setting {
	vis, _ := m.splitCurrentItems()
	expectedY := byte(4 + row)

	for _, it := range vis {
		itCol := 0
		if it.X >= 30 {
			itCol = 1
		}
		if itCol == col && it.Y == expectedY {
			return it
		}
	}
	return nil
}

// currentFocusedItem returns the currently active setting in either the grid or hidden drawer.
func (m *Model) currentFocusedItem() *rom.Setting {
	if m.isMoving && m.movingItem != nil {
		return m.movingItem
	}
	if m.inHiddenDrawer {
		_, hidden := m.splitCurrentItems()
		if m.hiddenIdx >= 0 && m.hiddenIdx < len(hidden) {
			return hidden[m.hiddenIdx]
		}
		return nil
	}
	return m.gridItemAt(m.gridCol, m.gridRow)
}

// enterSubmenu transitions the TUI from the main menu into a submenu category.
func (m *Model) enterSubmenu(clusterIdx int) {
	m.viewMode = ViewSubmenu
	m.switchTab(clusterIdx)
	m.snapshotOldValues()
	m.gridCol = 0
	m.gridRow = 0
	m.gridTop = 0
	m.inHiddenDrawer = false
	m.hiddenIdx = 0
	m.hiddenTop = 0
	m.isMoving = false
	m.movingItem = nil

	// Focus first visible item if (0, 0) is empty
	vis, _ := m.splitCurrentItems()
	if len(vis) > 0 && m.gridItemAt(0, 0) == nil {
		found := false
		for r := 0; r < 20; r++ {
			if it := m.gridItemAt(0, r); it != nil {
				m.gridRow = r
				found = true
				break
			}
		}
		if !found {
			for r := 0; r < 20; r++ {
				if it := m.gridItemAt(1, r); it != nil {
					m.gridCol = 1
					m.gridRow = r
					break
				}
			}
		}
	}
}

// snapshotOldValues captures the current submenu settings state for F5 restoration.
func (m *Model) snapshotOldValues() {
	if m.oldDefaults == nil {
		m.oldDefaults = make(map[*rom.Setting]uint16)
	}
	items := m.currentItems()
	for _, it := range items {
		m.oldDefaults[it] = it.SetupDefault
	}
}

// switchTab changes the active submenu tab index with wrapping bounds.
func (m *Model) switchTab(newTab int) {
	cls := m.clusters()
	if len(cls) == 0 {
		return
	}
	if newTab < 0 {
		newTab = len(cls) - 1
	} else if newTab >= len(cls) {
		newTab = 0
	}
	m.activeTab = newTab
	m.updateDimensions()
}

// updateDimensions guarantees minimum terminal width and height bounds.
func (m *Model) updateDimensions() {
	if m.width <= 0 {
		m.width = 80
	}
	if m.height <= 0 {
		m.height = 25
	}
}

// saveROM updates BIOS structures and writes the ROM to disk.
func (m *Model) saveROM() error {
	if err := m.rom.Save(m.romPath); err != nil {
		return err
	}
	m.modified = false
	return nil
}

// modifyCurrentItem cycles the choices of the focused setting forward or backward.
func (m *Model) modifyCurrentItem(forward bool) {
	it := m.currentFocusedItem()
	if it == nil {
		return
	}
	if it.CycleChoice(forward) {
		m.modified = true
		m.statusMsg = fmt.Sprintf("%s -> %s", it.CleanPrompt(), it.OptimalString())
	}
}

// confirmMove finalizes moving or swapping the selected setting at the target slot.
func (m *Model) confirmMove() {
	if !m.isMoving || m.movingItem == nil {
		return
	}
	targetX := byte(2)
	if m.gridCol == 1 {
		targetX = 42
	}
	targetY := byte(4 + m.gridRow)
	swapped := m.table.MoveItem(m.movingItem, targetX, targetY)
	m.modified = true
	if swapped != nil {
		m.statusMsg = fmt.Sprintf("Swapped %q and %q!", m.movingItem.CleanPrompt(), swapped.CleanPrompt())
	} else {
		m.statusMsg = fmt.Sprintf("Placed %q at slot (X=%d, Y=%d)!", m.movingItem.CleanPrompt(), targetX, targetY)
	}
	m.isMoving = false
	m.movingItem = nil
}

// Init implements the Bubble Tea tea.Model initialization hook.
func (m Model) Init() tea.Cmd {
	return nil
}

// Update handles incoming Bubble Tea events, messages, and keyboard inputs.
func (m Model) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch msg := msg.(type) {
	case tea.WindowSizeMsg:
		m.width = msg.Width
		m.height = msg.Height
		m.updateDimensions()
		return m, nil

	case tea.MouseMsg:
		return m.handleMouse(msg), nil

	case tea.KeyMsg:
		key := msg.String()
		if key == "ctrl+c" {
			return m, tea.Quit
		}

		if updated, cmd, handled := m.handleModalKey(key); handled {
			return updated, cmd
		}

		if m.viewMode == ViewTopMenu {
			return m.handleTopMenuKey(key)
		}
		return m.handleSubmenuKey(key)
	}

	return m, nil
}

// handleMouse translates mouse wheel events into submenu navigation.
func (m Model) handleMouse(msg tea.MouseMsg) Model {
	if m.viewMode != ViewSubmenu || m.modalMode != ModalNone {
		return m
	}
	switch msg.Button {
	case tea.MouseButtonWheelUp:
		res, _ := m.handleSubmenuKey("up")
		return res
	case tea.MouseButtonWheelDown:
		res, _ := m.handleSubmenuKey("down")
		return res
	}
	return m
}

// handleModalKey processes keypresses targeted at active modal dialogs.
func (m Model) handleModalKey(key string) (Model, tea.Cmd, bool) {
	switch m.modalMode {
	case ModalSave:
		switch key {
		case "y", "Y", "enter":
			if err := m.saveROM(); err != nil {
				m.modalMode = ModalNone
				m.statusMsg = fmt.Sprintf("Error saving ROM: %v", err)
				return m, nil, true
			}
			return m, tea.Quit, true
		case "n", "N", "esc":
			m.modalMode = ModalNone
			return m, nil, true
		}
	case ModalQuit:
		switch key {
		case "y", "Y":
			return m, tea.Quit, true
		case "n", "N", "enter", "esc":
			m.modalMode = ModalNone
			return m, nil, true
		}
	}
	return m, nil, false
}

// handleTopMenuKey handles navigation and activation inputs on the top-level menu.
func (m Model) handleTopMenuKey(key string) (Model, tea.Cmd) {
	switch key {
	case "esc", "q":
		m.modalMode = ModalQuit
	case "f10":
		m.modalMode = ModalSave
	case "up", "k":
		m.navigateTopMenuVertical(-1)
	case "down", "j":
		m.navigateTopMenuVertical(1)
	case "left", "h":
		m.topMenuCol = 0
		left, _ := m.topMenuItems()
		if m.topMenuRow >= len(left) {
			m.topMenuRow = max(0, len(left)-1)
		}
	case "right", "l":
		m.topMenuCol = 1
		_, right := m.topMenuItems()
		if m.topMenuRow >= len(right) {
			m.topMenuRow = max(0, len(right)-1)
		}
	case "enter":
		m.activateTopMenuItem()
	}
	return m, nil
}

// navigateTopMenuVertical adjusts the top menu selected row index with wrapping.
func (m *Model) navigateTopMenuVertical(delta int) {
	left, right := m.topMenuItems()
	limit := len(left)
	if m.topMenuCol == 1 {
		limit = len(right)
	}
	if limit > 0 {
		m.topMenuRow = (m.topMenuRow + delta + limit) % limit
	}
}

// activateTopMenuItem executes the action or opens the submenu for the selected top-level item.
func (m *Model) activateTopMenuItem() {
	cur := m.currentTopItem()
	if cur == nil {
		return
	}
	if !cur.IsAction {
		if cur.ClusterIdx >= 0 {
			m.enterSubmenu(cur.ClusterIdx)
		}
		return
	}
	switch cur.Action {
	case "SAVE":
		m.modalMode = ModalSave
	case "EXIT":
		m.modalMode = ModalQuit
	}
}

// handleSubmenuKey processes keyboard navigation and manipulation keys in submenu views.
func (m Model) handleSubmenuKey(key string) (Model, tea.Cmd) {
	switch key {
	// Mode / Window
	case "esc":
		if m.isMoving {
			m.movingItem.X = m.movingOrigX
			m.movingItem.Y = m.movingOrigY
			m.isMoving = false
			m.movingItem = nil
			m.statusMsg = "Move cancelled."
		} else {
			m.viewMode = ViewTopMenu
		}
	case "f10", "s", "S":
		m.modalMode = ModalSave

	// Navigation: Up
	case "up", "k":
		if m.inHiddenDrawer {
			if m.hiddenIdx > 0 {
				m.hiddenIdx--
				if m.hiddenIdx < m.hiddenTop {
					m.hiddenTop = m.hiddenIdx
				}
			} else {
				m.inHiddenDrawer = false
				m.gridRow = 16
			}
		} else if m.gridRow > 0 {
			m.gridRow--
			if m.gridRow < m.gridTop {
				m.gridTop = m.gridRow
			}
		}

	// Navigation: Down
	case "down", "j":
		if m.inHiddenDrawer {
			_, hidden := m.splitCurrentItems()
			if m.hiddenIdx < len(hidden)-1 {
				m.hiddenIdx++
			}
		} else if m.gridRow < 19 {
			m.gridRow++
		} else {
			_, hidden := m.splitCurrentItems()
			if len(hidden) > 0 && !m.isMoving {
				m.inHiddenDrawer = true
				m.hiddenIdx = 0
				m.hiddenTop = 0
			}
		}

	// Navigation: Horizontal / Home / End
	case "left", "h":
		if !m.inHiddenDrawer {
			m.gridCol = 0
		}
	case "right", "l":
		if !m.inHiddenDrawer {
			m.gridCol = 1
		}
	case "home":
		m.inHiddenDrawer = false
		m.gridRow = 0
		m.gridCol = 0
		m.gridTop = 0
	case "end":
		_, hidden := m.splitCurrentItems()
		if len(hidden) > 0 {
			m.inHiddenDrawer = true
			m.hiddenIdx = len(hidden) - 1
		} else {
			m.gridRow = 19
		}

	// Value Modification & Placement
	case "enter":
		if m.isMoving {
			m.confirmMove()
		} else {
			m.modifyCurrentItem(true)
		}
	case "pgup", "+", "space":
		m.modifyCurrentItem(true)
	case "pgdown", "-":
		m.modifyCurrentItem(false)

	// Item Operations
	case "m", "M":
		m.handleMoveKey()
	case "u":
		m.handleVisibilityKey()

	// Presets & Defaults
	case "f5":
		m.restoreDefaults(m.oldDefaults, "Restored previous values for current menu")
	case "f6":
		for _, it := range m.currentItems() {
			it.SetupDefault = it.RomDefault
		}
		m.modified = true
		m.statusMsg = "Loaded Fail-Safe defaults for current menu"
	case "f7":
		m.restoreDefaults(m.initialDefaults, "Loaded Setup / Optimal defaults for current menu")
	}
	return m, nil
}

// restoreDefaults applies a map of preset values to current menu settings.
func (m *Model) restoreDefaults(defMap map[*rom.Setting]uint16, status string) {
	for _, it := range m.currentItems() {
		if val, ok := defMap[it]; ok {
			it.SetupDefault = val
		}
	}
	m.modified = true
	m.statusMsg = status
}

// handleMoveKey initiates or confirms a slot move operation for the focused setting.
func (m *Model) handleMoveKey() {
	if m.inHiddenDrawer {
		m.statusMsg = "Cannot move items inside hidden drawer. Press 'u' to unhide first."
		return
	}
	if m.isMoving {
		m.confirmMove()
		return
	}
	it := m.gridItemAt(m.gridCol, m.gridRow)
	if it == nil {
		m.statusMsg = "No item at current slot to move."
		return
	}
	m.isMoving = true
	m.movingItem = it
	m.movingOrigX = it.X
	m.movingOrigY = it.Y
	m.statusMsg = fmt.Sprintf("Moving %q: use arrow keys, Enter/M to place, Esc to cancel", it.CleanPrompt())
}

// handleVisibilityKey toggles vendor visibility between grid slots and the hidden drawer.
func (m *Model) handleVisibilityKey() {
	if m.isMoving {
		m.statusMsg = "Cancel move (Esc) before changing visibility."
		return
	}
	if m.inHiddenDrawer {
		m.unhideCurrentDrawerItem()
		return
	}
	it := m.gridItemAt(m.gridCol, m.gridRow)
	if it != nil {
		it.SetHidden(true)
		m.modified = true
		m.statusMsg = fmt.Sprintf("Hid %q (moved to hidden drawer)!", it.CleanPrompt())
	} else {
		m.statusMsg = "Current slot is empty (nothing to hide)."
	}
}

// unhideCurrentDrawerItem places a hidden drawer setting onto the nearest empty grid slot.
func (m *Model) unhideCurrentDrawerItem() {
	_, hidden := m.splitCurrentItems()
	if len(hidden) == 0 || m.hiddenIdx >= len(hidden) {
		return
	}
	it := hidden[m.hiddenIdx]
	newX, newY, ok := rom.FindNearestEmptySlot(it, m.currentItems())
	if !ok {
		m.statusMsg = fmt.Sprintf("Cannot unhide %q: screen grid is full (34/34 slots occupied)", it.CleanPrompt())
		return
	}
	it.X = newX
	it.Y = newY
	it.SetHidden(false)
	m.modified = true
	m.statusMsg = fmt.Sprintf("Unhid %q at slot (X=%d, Y=%d)!", it.CleanPrompt(), newX, newY)
	if m.hiddenIdx >= len(hidden)-1 {
		m.hiddenIdx = max(0, len(hidden)-2)
	}
	if len(hidden)-1 == 0 {
		m.inHiddenDrawer = false
	}
}

// FitString truncates or pads string s to width runes.
func FitString(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) > width {
		if width > 3 {
			return string(runes[:width-3]) + "..."
		}
		return string(runes[:width])
	}
	return s + strings.Repeat(" ", width-len(runes))
}

var fitString = FitString

// centerString pads a string with spaces on both sides to center it within the given width.
func centerString(s string, width int) string {
	if width <= 0 {
		return ""
	}
	runes := []rune(s)
	if len(runes) >= width {
		return fitString(s, width)
	}
	padLeft := (width - len(runes)) / 2
	padRight := width - len(runes) - padLeft
	return strings.Repeat(" ", padLeft) + s + strings.Repeat(" ", padRight)
}

// renderHeader formats the authentic Award BIOS 3-line centered blue header banner.
func (m Model) renderHeader(subtitle string) string {
	W := max(60, m.width)
	idStr := m.rom.AwardID
	if idStr == "" {
		idStr = "2A6ILC3A"
	}
	line1 := fmt.Sprintf("ROM PCI/ISA BIOS (%s)", idStr)
	line2 := subtitle
	line3 := "AWARD SOFTWARE, INC."

	c1 := centerString(line1, W)
	c2 := centerString(line2, W)
	c3 := centerString(line3, W)

	hdrText := fmt.Sprintf("%s\n%s\n%s", c1, c2, c3)
	return lipgloss.NewStyle().
		Width(W).
		Background(colorAwardBlue).
		Foreground(colorAwardYellow).
		Bold(true).
		Render(hdrText)
}

// renderTopMenuCell styles a single cell in the main menu columns.
func renderTopMenuCell(item *TopMenuItem, selected bool, width int) string {
	if item == nil {
		return styleApp.Render(strings.Repeat(" ", width))
	}

	label := item.Label
	indent := "    "
	labelPadded := " " + label + " "
	labelRunes := len([]rune(labelPadded))
	indentRunes := len([]rune(indent))

	var middle string
	if selected {
		middle = styleSelectedMenuItem.Render(labelPadded)
	} else {
		middle = styleNormalMenuItem.Render(labelPadded)
	}

	used := indentRunes + labelRunes
	padLen := max(0, width-used)
	return styleApp.Render(indent) + middle + styleApp.Render(strings.Repeat(" ", padLen))
}

// renderTopShortcutRow formats a two-column shortcut key legend row.
func renderTopShortcutRow(leftKey, leftDesc, rightKey, rightDesc string, colW, rightColW int) string {
	var leftCell string
	if leftKey != "" {
		k1 := styleMenuKeyLabel.Render("  " + leftKey)
		d1 := styleMenuKeyDesc.Render(" : " + leftDesc)
		used1 := 2 + len([]rune(leftKey)) + 3 + len([]rune(leftDesc))
		pad1 := styleApp.Render(strings.Repeat(" ", max(0, colW-used1)))
		leftCell = k1 + d1 + pad1
	} else {
		leftCell = styleApp.Render(strings.Repeat(" ", colW))
	}

	var rightCell string
	if rightKey != "" {
		k2 := styleMenuKeyLabel.Render("  " + rightKey)
		d2 := styleMenuKeyDesc.Render(" : " + rightDesc)
		used2 := 2 + len([]rune(rightKey)) + 3 + len([]rune(rightDesc))
		pad2 := styleApp.Render(strings.Repeat(" ", max(0, rightColW-used2)))
		rightCell = k2 + d2 + pad2
	} else {
		rightCell = styleApp.Render(strings.Repeat(" ", rightColW))
	}

	vSep := styleMenuSep.Render("│")
	return leftCell + vSep + rightCell
}

// viewTopMenu renders the top-level Award BIOS setup main menu.
func (m Model) viewTopMenu() string {
	W := max(60, m.width)
	innerW := W - 2

	header := m.renderHeader("CMOS SETUP UTILITY")

	left, right := m.topMenuItems()
	colW := (innerW - 1) / 2
	rightColW := innerW - 1 - colW

	// Calculate vertical budget for main menu box
	// Total allowed lines = m.height - 1
	// Header = 3 lines
	// Box borders (top/bottom) = 2 lines
	// Dividers = 2 lines (middle separator, description separator)
	// Shortcuts = 2 lines
	// Description = 1 line
	fixedLines := 3 + 2 + 2 + 2 + 1
	availableGridRows := max(len(left), (m.height-1)-fixedLines)
	if m.height >= 25 && availableGridRows < 12 {
		availableGridRows = 12
	}

	maxItems := max(len(left), len(right))
	doubleSpace := (maxItems*2 <= availableGridRows)

	var boxLines []string

	for r := 0; r < availableGridRows; r++ {
		var leftCell, rightCell string

		if doubleSpace {
			itemIdx := r / 2
			isItemRow := (r%2 == 0)

			if isItemRow && itemIdx < len(left) {
				leftCell = renderTopMenuCell(&left[itemIdx], m.topMenuCol == 0 && m.topMenuRow == itemIdx, colW)
			} else {
				leftCell = styleApp.Render(strings.Repeat(" ", colW))
			}

			if isItemRow && itemIdx < len(right) {
				rightCell = renderTopMenuCell(&right[itemIdx], m.topMenuCol == 1 && m.topMenuRow == itemIdx, rightColW)
			} else {
				rightCell = styleApp.Render(strings.Repeat(" ", rightColW))
			}
		} else {
			if r < len(left) {
				leftCell = renderTopMenuCell(&left[r], m.topMenuCol == 0 && m.topMenuRow == r, colW)
			} else {
				leftCell = styleApp.Render(strings.Repeat(" ", colW))
			}

			if r < len(right) {
				rightCell = renderTopMenuCell(&right[r], m.topMenuCol == 1 && m.topMenuRow == r, rightColW)
			} else {
				rightCell = styleApp.Render(strings.Repeat(" ", rightColW))
			}
		}

		vSep := styleMenuSep.Render("│")
		boxLines = append(boxLines, leftCell+vSep+rightCell)
	}

	// Divider
	boxLines = append(boxLines, styleMenuSep.Render(strings.Repeat("─", innerW)))

	// Shortcuts (authentic Award 2-column layout)
	boxLines = append(boxLines, renderTopShortcutRow("Esc", "Quit", "↑ ↓ → ←", "Select Item", colW, rightColW))
	boxLines = append(boxLines, renderTopShortcutRow("F10", "Save & Exit Setup", "Enter", "Enter Submenu", colW, rightColW))

	// Divider
	boxLines = append(boxLines, styleMenuSep.Render(strings.Repeat("─", innerW)))

	// Bottom category description hint
	descText := ""
	cur := m.currentTopItem()
	if cur != nil {
		descText = cur.Description
	}
	descLine := centerString(descText, innerW)
	boxLines = append(boxLines, styleMenuDesc.Render(descLine))

	mainBox := styleMainMenuBox.Width(innerW).Render(strings.Join(boxLines, "\n"))
	return styleApp.Render(lipgloss.JoinVertical(lipgloss.Left, header, mainBox))
}

// colToX maps a grid column index (0 or 1) to an authentic Award screen X coordinate.
func colToX(col int) byte {
	if col == 1 {
		return 42
	}
	return 2
}

// renderGridCell formats a single setting row or empty slot within a submenu column.
func (m Model) renderGridCell(it *rom.Setting, col, row, colWidth int) string {
	isFocused := (!m.inHiddenDrawer && m.gridCol == col && m.gridRow == row)
	isMovingThis := (m.isMoving && it != nil && it == m.movingItem)

	if it == nil {
		if isFocused {
			if m.isMoving {
				return styleSelectedMenuItem.Render(fitString("  ► [DROP HERE] ◄", colWidth))
			}
			return styleSelectedRow.Render(fitString("  · (empty slot)", colWidth))
		}
		return styleApp.Render(strings.Repeat(" ", colWidth))
	}

	val := it.OptimalString()
	valW := min(12, max(6, colWidth/3))
	pW := max(10, colWidth-5-valW)
	promptStr := fitString(it.CleanPrompt(), pW)
	valStr := fitString(val, valW)
	usedLen := len([]rune(promptStr)) + 3 + len([]rune(valStr)) + 2
	gap := max(0, colWidth-usedLen)
	rowText := fmt.Sprintf("  %s%s : %s", promptStr, strings.Repeat(" ", gap), valStr)
	rowText = fitString(rowText, colWidth)

	if isFocused {
		if m.isMoving {
			if it == m.movingItem {
				return styleSelectedMenuItem.Render(fitString("  ► [MOVE] "+it.CleanPrompt(), colWidth))
			}
			return styleSelectedMenuItem.Render(fitString("  ⇄ [SWAP] "+it.CleanPrompt(), colWidth))
		}
		return styleSelectedRow.Render(rowText)
	}

	if isMovingThis {
		return styleApp.Render(fitString("  [MOVING] "+it.CleanPrompt(), colWidth))
	}

	pText := styleNormalRow.Render(fmt.Sprintf("  %s%s", promptStr, strings.Repeat(" ", gap)))
	sepText := styleMenuSep.Render(" : ")
	vText := styleTableHeader.Render(valStr)
	trailing := colWidth - (2 + len([]rune(promptStr)) + gap + 3 + len([]rune(valStr)))
	pad := ""
	if trailing > 0 {
		pad = styleApp.Render(strings.Repeat(" ", trailing))
	}
	return pText + sepText + vText + pad
}

// viewSubmenu renders the two-column setting grid, hidden drawer, and footer shortcuts.
func (m Model) viewSubmenu() string {
	W := max(60, m.width)
	innerW := W - 2

	cls := m.clusters()
	categoryTitle := "SETUP"
	if len(cls) > 0 && m.activeTab < len(cls) {
		categoryTitle = strings.ToUpper(cls[m.activeTab].Name)
	}
	header := m.renderHeader(categoryTitle)

	colW := (innerW - 1) / 2
	rightColW := innerW - 1 - colW

	// Calculate vertical budget
	// Total allowed lines = m.height - 1
	// Header = 3 lines
	// Box borders (top/bottom) = 2 lines
	// Footer = 6 lines (div, info1, info2, div, shortcut1, shortcut2)
	fixedLines := 3 + 2 + 6
	availableContentRows := max(6, (m.height-1)-fixedLines)

	_, hidden := m.splitCurrentItems()
	hasHidden := len(hidden) > 0

	drawerRows := 0
	if hasHidden {
		drawerRows = min(3, len(hidden))
		if availableContentRows >= 16 {
			drawerRows = min(4, len(hidden))
		} else if availableContentRows <= 10 {
			drawerRows = 1
		}
	}

	gridVisibleRows := availableContentRows
	if hasHidden {
		gridVisibleRows = availableContentRows - 1 - drawerRows
	}
	if gridVisibleRows < 3 {
		gridVisibleRows = 3
	}

	totalGridRows := 20
	// Adjust grid viewport scroll
	gridTop := m.gridTop
	if m.gridRow < gridTop {
		gridTop = m.gridRow
	}
	if m.gridRow >= gridTop+gridVisibleRows {
		gridTop = m.gridRow - gridVisibleRows + 1
	}
	maxGridTop := max(0, totalGridRows-gridVisibleRows)
	if gridTop > maxGridTop {
		gridTop = maxGridTop
	}
	if gridTop < 0 {
		gridTop = 0
	}

	// Adjust hidden drawer viewport scroll
	hiddenTop := m.hiddenTop
	if hasHidden && drawerRows > 0 {
		if m.hiddenIdx < hiddenTop {
			hiddenTop = m.hiddenIdx
		}
		if m.hiddenIdx >= hiddenTop+drawerRows {
			hiddenTop = m.hiddenIdx - drawerRows + 1
		}
		maxHiddenTop := max(0, len(hidden)-drawerRows)
		if hiddenTop > maxHiddenTop {
			hiddenTop = maxHiddenTop
		}
		if hiddenTop < 0 {
			hiddenTop = 0
		}
	}

	var boxLines []string

	// 1. Render 2-Column Screen Grid Rows
	vSep := styleMenuSep.Render("│")
	for r := 0; r < gridVisibleRows; r++ {
		rowIdx := gridTop + r
		leftIt := m.gridItemAt(0, rowIdx)
		rightIt := m.gridItemAt(1, rowIdx)

		leftCell := m.renderGridCell(leftIt, 0, rowIdx, colW)
		rightCell := m.renderGridCell(rightIt, 1, rowIdx, rightColW)

		boxLines = append(boxLines, leftCell+vSep+rightCell)
	}

	// 2. Render Hidden Drawer (if hidden items exist)
	if hasHidden && drawerRows > 0 {
		plural := ""
		if len(hidden) > 1 {
			plural = "S"
		}
		drawerTitle := fmt.Sprintf(" ▼ %d HIDDEN OPTION%s (scroll down / press 'u' to unhide) ▼ ", len(hidden), plural)
		drawerDiv := styleMenuSep.Render(centerString(drawerTitle, innerW))
		boxLines = append(boxLines, drawerDiv)

		for i := 0; i < drawerRows; i++ {
			hIdx := hiddenTop + i
			if hIdx < len(hidden) {
				hItem := hidden[hIdx]
				isHFocused := (m.inHiddenDrawer && m.hiddenIdx == hIdx)

				hPrompt := fitString(hItem.CleanPrompt(), innerW-32)
				hVal := fitString(hItem.OptimalString(), 14)
				hText := fmt.Sprintf("   [HIDDEN] %s : %s", hPrompt, hVal)
				hText = fitString(hText, innerW)

				if isHFocused {
					boxLines = append(boxLines, styleSelectedRow.Render(fitString(" ► "+hText[2:], innerW)))
				} else {
					badge := styleHiddenBadge.Render("   [HIDDEN]")
					rest := styleNormalRow.Render(fmt.Sprintf(" %s : %s", hPrompt, hVal))
					padLen := max(0, innerW-len([]rune(hText)))
					pad := styleApp.Render(strings.Repeat(" ", padLen))
					boxLines = append(boxLines, badge+rest+pad)
				}
			} else {
				boxLines = append(boxLines, styleApp.Render(strings.Repeat(" ", innerW)))
			}
		}
	}

	// 3. Divider before footer
	boxLines = append(boxLines, styleMenuSep.Render(strings.Repeat("─", innerW)))

	// 4. Footer Info Line 1 & Line 2
	cur := m.currentFocusedItem()
	var line1 string
	if cur != nil {
		regInfo := cur.RegisterDescription()
		cmosInfo := fmt.Sprintf("CMOS: 0x%02X (mask 0x%04X)", cur.CmosLoc, cur.CmosMask)
		choices := strings.Join(cur.Choices, ", ")
		line1 = fmt.Sprintf(" Target: %s │ %s │ Choices: [%s]", fitString(regInfo, 18), cmosInfo, choices)
	} else {
		line1 = fmt.Sprintf(" Slot (X=%d, Y=%d) : Vacant (Press 'M' then 'Enter' to place an item here)",
			colToX(m.gridCol), 4+m.gridRow)
	}
	infoLine1 := styleMenuDesc.Render(fitString(line1, innerW))
	boxLines = append(boxLines, infoLine1)

	status := m.statusMsg
	if m.modified {
		status = "[MODIFIED *] " + status
	}
	infoLine2 := styleMenuDesc.Render(fitString(" Status: "+status, innerW))
	boxLines = append(boxLines, infoLine2)

	// 5. Divider before shortcuts
	boxLines = append(boxLines, styleMenuSep.Render(strings.Repeat("─", innerW)))

	// 6. Shortcuts Rows
	var s1, s2 string
	if m.inHiddenDrawer {
		s1 = renderTopShortcutRow("Esc", "Back to Menu", "↑ ↓", "Navigate Drawer", colW, rightColW)
		s2 = renderTopShortcutRow("u", "Unhide to Empty Slot", "PU/PD/+/-", "Modify Default", colW, rightColW)
	} else if m.isMoving {
		s1 = renderTopShortcutRow("Esc", "Cancel Move", "↑ ↓ → ←", "Target Slot", colW, rightColW)
		s2 = renderTopShortcutRow("Enter/M", "Place / Swap Item", "", "", colW, rightColW)
	} else {
		s1 = renderTopShortcutRow("Esc", "Quit/Back", "↑ ↓ → ←", "Select Item", colW, rightColW)
		s2 = renderTopShortcutRow("M", "Move Slot", "u:Hide │ F10:Save", "PU/PD:Change", colW, rightColW)
	}
	boxLines = append(boxLines, s1)
	boxLines = append(boxLines, s2)

	mainBox := styleMainMenuBox.Width(innerW).Render(strings.Join(boxLines, "\n"))
	return styleApp.Render(lipgloss.JoinVertical(lipgloss.Left, header, mainBox))
}

// overlayModal composites a centered confirmation dialog box over the base view.
func (m Model) overlayModal(baseView string) string {
	if m.modalMode == ModalNone {
		return baseView
	}

	var prompt string
	switch m.modalMode {
	case ModalSave:
		prompt = "SAVE to ROM and EXIT (Y/N)? Y"
	case ModalQuit:
		prompt = "Quit Without Saving (Y/N)? N"
	}

	pLines := strings.Split(prompt, "\n")
	maxLineLen := 0
	for _, l := range pLines {
		if w := len([]rune(l)); w > maxLineLen {
			maxLineLen = w
		}
	}
	modalInnerW := max(34, maxLineLen+6)
	modalBox := styleModalBox.Width(modalInnerW).Render(prompt)
	modalLines := strings.Split(modalBox, "\n")
	modalH := len(modalLines)
	modalW := ansi.StringWidth(modalLines[0])

	lines := strings.Split(baseView, "\n")
	if len(lines) < modalH {
		return modalBox
	}

	startRow := (len(lines) - modalH) / 2
	startCol := max(0, (m.width-modalW)/2)
	endCol := startCol + modalW

	for i := 0; i < modalH; i++ {
		rowIdx := startRow + i
		if rowIdx >= len(lines) {
			break
		}
		origLine := lines[rowIdx]
		origW := ansi.StringWidth(origLine)
		mLine := modalLines[i]

		var left, right string
		if origW <= startCol {
			left = origLine + styleApp.Render(strings.Repeat(" ", startCol-origW))
		} else {
			left = ansi.Cut(origLine, 0, startCol)
		}

		if origW >= endCol {
			right = ansi.Cut(origLine, endCol, origW)
		}

		curW := ansi.StringWidth(left) + ansi.StringWidth(mLine) + ansi.StringWidth(right)
		if curW < m.width {
			right += styleApp.Render(strings.Repeat(" ", m.width-curW))
		}

		lines[rowIdx] = left + mLine + right
	}

	return strings.Join(lines, "\n")
}

// View renders the complete terminal UI string according to the active mode.
func (m Model) View() string {
	var content string
	if m.viewMode == ViewTopMenu {
		content = m.viewTopMenu()
	} else {
		content = m.viewSubmenu()
	}

	if m.modalMode != ModalNone {
		content = m.overlayModal(content)
	}

	return content
}
