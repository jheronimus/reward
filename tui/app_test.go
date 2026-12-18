package tui

import (
	"strings"
	"testing"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"
	"reward/rom"
)

func TestAppDimensions(t *testing.T) {
	r, err := rom.Open("../../tests/boards/ct6ssa2/stock.bin")
	if err != nil {
		t.Skipf("ROM not found: %v", err)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	sizes := []struct {
		width  int
		height int
	}{
		{width: 80, height: 24},
		{width: 80, height: 25},
		{width: 100, height: 30},
		{width: 120, height: 40},
		{width: 160, height: 50},
	}

	for _, sz := range sizes {
		// 1. Test Top Level Menu Dimensions
		m := NewModel(r, "test.bin", sz.width, sz.height)
		view := m.View()
		w := lipgloss.Width(view)
		h := lipgloss.Height(view)
		lines := strings.Split(view, "\n")

		t.Logf("Testing TopMenu %dx%d -> rendered %dx%d (split lines: %d)", sz.width, sz.height, w, h, len(lines))

		if h >= sz.height {
			t.Errorf("TopMenu at %dx%d: rendered height %d must be <= %d to prevent terminal auto-scroll!", sz.width, sz.height, h, sz.height-1)
		}
		if w > sz.width {
			t.Errorf("TopMenu at %dx%d: rendered width %d exceeds window width!", sz.width, sz.height, w)
		}
		for lineIdx, line := range lines {
			lineW := lipgloss.Width(line)
			if lineW > sz.width {
				t.Errorf("TopMenu at %dx%d line %d: width %d > window %d (%q)", sz.width, sz.height, lineIdx, lineW, sz.width, line)
			}
		}

		// 2. Test Submenu Dimensions
		m.enterSubmenu(0)
		subView := m.View()
		sw := lipgloss.Width(subView)
		sh := lipgloss.Height(subView)
		subLines := strings.Split(subView, "\n")

		t.Logf("Testing Submenu %dx%d -> rendered %dx%d (split lines: %d)", sz.width, sz.height, sw, sh, len(subLines))

		if sh >= sz.height {
			t.Errorf("Submenu at %dx%d: rendered height %d must be <= %d to prevent terminal auto-scroll!", sz.width, sz.height, sh, sz.height-1)
		}
		if sw > sz.width {
			t.Errorf("Submenu at %dx%d: rendered width %d exceeds window width!", sz.width, sz.height, sw)
		}
		for lineIdx, line := range subLines {
			lineW := lipgloss.Width(line)
			if lineW > sz.width {
				t.Errorf("Submenu at %dx%d line %d: width %d > window %d (%q)", sz.width, sz.height, lineIdx, lineW, sz.width, line)
			}
		}

		// 3. Test Modal Dialog Overlay Dimensions
		m.modalMode = ModalSave
		modalView := m.View()
		mw := lipgloss.Width(modalView)
		mh := lipgloss.Height(modalView)
		modalLines := strings.Split(modalView, "\n")

		if mh >= sz.height {
			t.Errorf("Modal at %dx%d: rendered height %d must be <= %d!", sz.width, sz.height, mh, sz.height-1)
		}
		if mw > sz.width {
			t.Errorf("Modal at %dx%d: rendered width %d exceeds window width!", sz.width, sz.height, mw)
		}
		for lineIdx, line := range modalLines {
			lineW := lipgloss.Width(line)
			if lineW > sz.width {
				t.Errorf("Modal at %dx%d line %d: width %d > window %d (%q)", sz.width, sz.height, lineIdx, lineW, sz.width, line)
			}
		}
	}
}

func TestAppTopMenuNavigation(t *testing.T) {
	r, err := rom.Open("../../tests/boards/ct6ssa2/stock.bin")
	if err != nil {
		t.Skipf("ROM not found: %v", err)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	m := NewModel(r, "test.bin", 80, 25)
	if m.viewMode != ViewTopMenu {
		t.Fatalf("Expected initial view to be ViewTopMenu, got %v", m.viewMode)
	}

	left, right := m.topMenuItems()
	if len(left) == 0 || len(right) == 0 {
		t.Fatalf("Expected non-empty menu columns, got left=%d, right=%d", len(left), len(right))
	}

	// 1. Navigate Down
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.topMenuRow != 1 || m.topMenuCol != 0 {
		t.Errorf("After Down, expected row=1 col=0, got row=%d col=%d", m.topMenuRow, m.topMenuCol)
	}

	// 2. Navigate Right
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(Model)
	if m.topMenuCol != 1 {
		t.Errorf("After Right, expected col=1, got col=%d", m.topMenuCol)
	}

	// 3. Navigate Left
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = updated.(Model)
	if m.topMenuCol != 0 {
		t.Errorf("After Left, expected col=0, got col=%d", m.topMenuCol)
	}

	// 4. Enter Submenu via Enter
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.viewMode != ViewSubmenu {
		t.Fatalf("After Enter on cluster item, expected ViewSubmenu, got %v", m.viewMode)
	}

	// 5. Return to TopMenu via Esc
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.viewMode != ViewTopMenu {
		t.Fatalf("After Esc in Submenu, expected ViewTopMenu, got %v", m.viewMode)
	}

	// 6. Test Esc in TopMenu triggers ModalQuit
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.modalMode != ModalQuit {
		t.Fatalf("After Esc in TopMenu, expected ModalQuit, got %v", m.modalMode)
	}

	// Cancel ModalQuit via N
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'n'}})
	m = updated.(Model)
	if m.modalMode != ModalNone {
		t.Fatalf("After 'n', expected ModalNone, got %v", m.modalMode)
	}

	// 7. Test F10 triggers ModalSave
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyF10})
	m = updated.(Model)
	if m.modalMode != ModalSave {
		t.Fatalf("After F10, expected ModalSave, got %v", m.modalMode)
	}

	// Cancel ModalSave via Esc
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	m = updated.(Model)
	if m.modalMode != ModalNone {
		t.Fatalf("After Esc in modal, expected ModalNone, got %v", m.modalMode)
	}
}

func TestAppSubmenuScrollingAndModify(t *testing.T) {
	r, err := rom.Open("../../tests/boards/ct6ssa2/stock.bin")
	if err != nil {
		t.Skipf("ROM not found: %v", err)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	m := NewModel(r, "test.bin", 80, 25)
	// Enter submenu
	m.enterSubmenu(0)
	if m.gridRow != 0 || m.gridCol != 0 {
		t.Fatalf("Initial state: gridRow=%d, gridCol=%d", m.gridRow, m.gridCol)
	}

	tab0Items := len(m.currentItems())
	if tab0Items == 0 {
		t.Fatalf("Cluster 0 has 0 items")
	}

	// 1. Test Grid Navigation (Down, Right, Left, Up)
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	if m.gridRow != 1 {
		t.Errorf("After KeyDown, expected gridRow=1, got %d", m.gridRow)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRight})
	m = updated.(Model)
	if m.gridCol != 1 {
		t.Errorf("After KeyRight, expected gridCol=1, got %d", m.gridCol)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyLeft})
	m = updated.(Model)
	if m.gridCol != 0 {
		t.Errorf("After KeyLeft, expected gridCol=0, got %d", m.gridCol)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyUp})
	m = updated.(Model)
	if m.gridRow != 0 {
		t.Errorf("After KeyUp, expected gridRow=0, got %d", m.gridRow)
	}

	// 2. Test Home & End
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnd})
	m = updated.(Model)
	if !m.inHiddenDrawer && m.gridRow <= 0 {
		t.Errorf("After KeyEnd, expected navigation forward (gridRow > 0 or inHiddenDrawer), got drawer=%v row=%d", m.inHiddenDrawer, m.gridRow)
	}

	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyHome})
	m = updated.(Model)
	if m.gridRow != 0 || m.gridCol != 0 || m.inHiddenDrawer {
		t.Errorf("After KeyHome, expected gridRow=0, gridCol=0, inHiddenDrawer=false, got (%d, %d, %v)", m.gridRow, m.gridCol, m.inHiddenDrawer)
	}

	// 3. Test Value Modification (+, -)
	curItem := m.currentFocusedItem()
	if curItem == nil {
		t.Fatalf("Expected focused item at (0, 0)")
	}
	origVal := curItem.SetupDefault

	// Press '+'
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'+'}})
	m = updated.(Model)
	if len(curItem.Choices) > 1 && curItem.SetupDefault == origVal {
		t.Errorf("Expected value to change after '+', stayed %d", origVal)
	}
	if !m.modified {
		t.Errorf("Expected model.modified to be true after modifying value")
	}

	// 4. Test F5 (Old Values) restores origVal
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyF5})
	m = updated.(Model)
	if curItem.SetupDefault != origVal {
		t.Errorf("Expected F5 to restore old value %d, got %d", origVal, curItem.SetupDefault)
	}

	// 5. Test F6 (Fail-Safe Defaults)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyF6})
	m = updated.(Model)
	if curItem.SetupDefault != curItem.RomDefault {
		t.Errorf("Expected F6 to load RomDefault %d, got %d", curItem.RomDefault, curItem.SetupDefault)
	}

	// 6. Test F7 (Setup Defaults)
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyF7})
	m = updated.(Model)
	if curItem.SetupDefault != origVal {
		t.Errorf("Expected F7 to load original setup default %d, got %d", origVal, curItem.SetupDefault)
	}

	// 7. Test Move Mode ('m' -> navigate -> 'enter' to place)
	origX, origY := curItem.X, curItem.Y
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = updated.(Model)
	if !m.isMoving || m.movingItem != curItem {
		t.Fatalf("Expected isMoving=true with movingItem=%v", curItem.CleanPrompt())
	}
	// Navigate down to row 1
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)
	// Press Enter to swap or place
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	m = updated.(Model)
	if m.isMoving {
		t.Fatalf("Expected isMoving=false after pressing Enter")
	}
	if curItem.Y == origY && curItem.X == origX {
		t.Errorf("Expected item position to change after moving, stayed (%d, %d)", origX, origY)
	}

	// 8. Test Visibility Toggle ('u')
	// Hide the current item
	targetToHide := m.currentFocusedItem()
	if targetToHide != nil {
		updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'u'}})
		m = updated.(Model)
		if !targetToHide.IsHidden() {
			t.Errorf("Expected item %q to be hidden after pressing 'u'", targetToHide.CleanPrompt())
		}
	}
}

func TestMoveConfirmWithMKey(t *testing.T) {
	r, err := rom.Open("../../tests/boards/ct6ssa2/stock.bin")
	if err != nil {
		t.Skip(err)
	}
	m := NewModel(r, "test.bin", 80, 25)
	m.enterSubmenu(0)

	curItem := m.currentFocusedItem()
	if curItem == nil {
		t.Fatalf("expected focused item")
	}

	origX, origY := curItem.X, curItem.Y
	// Press 'm' to start moving
	updated, _ := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = updated.(Model)
	if !m.isMoving || m.movingItem != curItem {
		t.Fatalf("Expected isMoving=true with movingItem=%v", curItem.CleanPrompt())
	}

	// Navigate down
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyDown})
	m = updated.(Model)

	// Press 'm' again to confirm placement
	updated, _ = m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune{'m'}})
	m = updated.(Model)
	if m.isMoving {
		t.Fatalf("Expected isMoving=false after pressing 'm' to confirm move")
	}
	if curItem.Y == origY && curItem.X == origX {
		t.Errorf("Expected item position to change after confirming move with 'm', stayed (%d, %d)", origX, origY)
	}
}

func TestModalDialogBorderPreservation(t *testing.T) {
	r, err := rom.Open("../../tests/boards/ct6ssa2/stock.bin")
	if err != nil {
		t.Skip(err)
	}
	m := NewModel(r, "test.bin", 80, 25)

	// Test in top menu with ModalSave
	m.modalMode = ModalSave
	view := m.View()

	// Verify the save modal renders with prompt and double-line box borders
	if !strings.Contains(view, "SAVE to ROM and EXIT") {
		t.Fatalf("Modal view missing save prompt: %q", view)
	}

	hasTopBorder := strings.Contains(view, "╔") && strings.Contains(view, "╗")
	hasBottomBorder := strings.Contains(view, "╚") && strings.Contains(view, "╝")
	hasSideBorder := strings.Contains(view, "║")

	if !hasTopBorder || !hasBottomBorder || !hasSideBorder {
		t.Errorf("Modal dialog lost border characters: top=%v, bottom=%v, sides=%v",
			hasTopBorder, hasBottomBorder, hasSideBorder)
	}
}

