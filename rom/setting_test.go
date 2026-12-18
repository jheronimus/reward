package rom

import (
	"testing"
)

func TestSettingDeviceNaming(t *testing.T) {
	nbItem := &Setting{
		CtReg:     0x0050,
		CtRegMask: 0x0002,
		NBName:    "SiS 5600 Northbridge",
		SBName:    "SiS 5595 Southbridge",
	}
	nbItem.SyncAddress()

	sbItem := &Setting{
		CtReg:     0x0840,
		CtRegMask: 0x0020,
		NBName:    "SiS 5600 Northbridge",
		SBName:    "SiS 5595 Southbridge",
	}
	sbItem.SyncAddress()

	cmosItem := &Setting{
		CtReg: 0xFFFF,
	}
	cmosItem.SyncAddress()

	if nbItem.DeviceName() != "SiS 5600 Northbridge" {
		t.Errorf("expected NB name 'SiS 5600 Northbridge', got %q", nbItem.DeviceName())
	}
	if sbItem.DeviceName() != "SiS 5595 Southbridge" {
		t.Errorf("expected SB name 'SiS 5595 Southbridge', got %q", sbItem.DeviceName())
	}
	if cmosItem.DeviceName() != "" {
		t.Errorf("expected empty CMOS device name, got %q", cmosItem.DeviceName())
	}

	if desc := nbItem.RegisterDescription(); desc != "SiS 5600 Northbridge Reg 0x50 [1] (mask 0x02)" {
		t.Errorf("unexpected NB RegisterDescription: %q", desc)
	}
	if desc := sbItem.RegisterDescription(); desc != "SiS 5595 Southbridge Reg 0x40 [5] (mask 0x20)" {
		t.Errorf("unexpected SB RegisterDescription: %q", desc)
	}
	if desc := cmosItem.RegisterDescription(); desc != "CMOS only" {
		t.Errorf("unexpected CMOS RegisterDescription: %q", desc)
	}

	// Test fallback when names are not explicitly set
	unnamedNB := &Setting{CtReg: 0x0050, CtRegMask: 0x0001}
	unnamedNB.SyncAddress()
	unnamedSB := &Setting{CtReg: 0x0850, CtRegMask: 0x0001}
	unnamedSB.SyncAddress()

	if unnamedNB.DeviceName() != "Northbridge (Dev 0)" {
		t.Errorf("expected fallback NB 'Northbridge (Dev 0)', got %q", unnamedNB.DeviceName())
	}
	if unnamedSB.DeviceName() != "Southbridge (Dev 1)" {
		t.Errorf("expected fallback SB 'Southbridge (Dev 1)', got %q", unnamedSB.DeviceName())
	}

	// Test ShortAddress
	if addr := nbItem.ShortAddress(); addr != "NB 50h [1]" {
		t.Errorf("expected 'NB 50h [1]', got %q", addr)
	}
	if addr := cmosItem.ShortAddress(); addr != "CMOS" {
		t.Errorf("expected 'CMOS', got %q", addr)
	}
	cmosWithLoc := &Setting{CmosLoc: 0x1A}
	cmosWithLoc.SyncAddress()
	if addr := cmosWithLoc.ShortAddress(); addr != "CMOS 0x1A" {
		t.Errorf("expected 'CMOS 0x1A', got %q", addr)
	}

	// Test IsReadOnly and FailSafeString
	if nbItem.IsReadOnly() {
		t.Errorf("expected nbItem to not be read-only")
	}
	roItem := &Setting{ItemStat: FlagShowOnly}
	if !roItem.IsReadOnly() {
		t.Errorf("expected roItem to be read-only")
	}

	choiceItem := &Setting{Choices: []string{"Disabled", "Enabled"}, RomDefault: 1}
	if fs := choiceItem.FailSafeString(); fs != "Enabled" {
		t.Errorf("expected FailSafeString 'Enabled', got %q", fs)
	}
}

func TestTableSetChipsetNames(t *testing.T) {
	table := &Table{
		Items: []*Setting{
			{CtReg: 0x0050},
			{CtReg: 0x0840},
			{CtReg: 0xFFFF},
		},
	}

	table.SetChipsetNames("Intel 440BX Northbridge", "Intel PIIX4E Southbridge")

	if table.NBName != "Intel 440BX Northbridge" || table.SBName != "Intel PIIX4E Southbridge" {
		t.Errorf("table chipset names not set properly")
	}

	if table.Items[0].NBName != "Intel 440BX Northbridge" {
		t.Errorf("item 0 NBName not updated")
	}
	if table.Items[1].SBName != "Intel PIIX4E Southbridge" {
		t.Errorf("item 1 SBName not updated")
	}
}

func TestCleanPromptStripsBell(t *testing.T) {
	it := &Setting{
		Prompt: "\f\a\x12** PM Events ** : ",
	}
	cleaned := it.CleanPrompt()
	if cleaned != "** PM Events **" {
		t.Errorf("expected clean prompt without bell/formatting bytes, got %q", cleaned)
	}
}

func TestSettingCycleChoice(t *testing.T) {
	it := &Setting{
		Choices:      []string{"Disabled", "Auto", "Manual"},
		SetupDefault: 0,
	}

	// Forward: 0 -> 1 -> 2 -> 0
	it.CycleChoice(true)
	if it.SetupDefault != 1 {
		t.Errorf("expected 1, got %d", it.SetupDefault)
	}
	it.CycleChoice(true)
	if it.SetupDefault != 2 {
		t.Errorf("expected 2, got %d", it.SetupDefault)
	}
	it.CycleChoice(true)
	if it.SetupDefault != 0 {
		t.Errorf("expected wrap to 0, got %d", it.SetupDefault)
	}

	// Backward: 0 -> 2 -> 1
	it.CycleChoice(false)
	if it.SetupDefault != 2 {
		t.Errorf("expected wrap to 2, got %d", it.SetupDefault)
	}
	it.CycleChoice(false)
	if it.SetupDefault != 1 {
		t.Errorf("expected 1, got %d", it.SetupDefault)
	}

	// Range-based without choices
	rangeItem := &Setting{
		ItemMin:      1,
		ItemMax:      4,
		SetupDefault: 1,
	}
	rangeItem.CycleChoice(true)
	if rangeItem.SetupDefault != 2 {
		t.Errorf("expected 2, got %d", rangeItem.SetupDefault)
	}
	rangeItem.SetupDefault = 4
	rangeItem.CycleChoice(true)
	if rangeItem.SetupDefault != 1 {
		t.Errorf("expected wrap to 1, got %d", rangeItem.SetupDefault)
	}
	rangeItem.CycleChoice(false)
	if rangeItem.SetupDefault != 4 {
		t.Errorf("expected wrap to 4, got %d", rangeItem.SetupDefault)
	}
}

func TestSettingSetValue(t *testing.T) {
	it := &Setting{
		Choices:      []string{"Disabled", "Enabled", "Auto"},
		ItemMin:      0,
		ItemMax:      2,
		SetupDefault: 0,
	}

	if err := it.SetValue("Enabled"); err != nil || it.SetupDefault != 1 {
		t.Errorf("SetValue('Enabled') failed: %v, default=%d", err, it.SetupDefault)
	}
	if err := it.SetValue("auto"); err != nil || it.SetupDefault != 2 {
		t.Errorf("SetValue('auto') case-insensitive failed: %v, default=%d", err, it.SetupDefault)
	}
	if err := it.SetValue("0"); err != nil || it.SetupDefault != 0 {
		t.Errorf("SetValue('0') numeric failed: %v, default=%d", err, it.SetupDefault)
	}
	if err := it.SetValue("Nonexistent"); err == nil {
		t.Errorf("expected error for invalid choice")
	}
}

func TestFindNearestEmptySlot(t *testing.T) {
	item1 := &Setting{X: 2, Y: 4, Prompt: "Item 1"}
	item2 := &Setting{X: 2, Y: 5, Prompt: "Item 2"}
	item3 := &Setting{X: 2, Y: 6, Prompt: "Item 3"}

	hiddenTarget := &Setting{X: 2, Y: 4, Prompt: "Target Item", ItemStat: FlagItemDisable}

	items := []*Setting{item1, item2, item3, hiddenTarget}

	newX, newY, ok := FindNearestEmptySlot(hiddenTarget, items)
	if !ok {
		t.Fatalf("expected empty slot found, got none")
	}
	if newX != 2 || newY != 7 {
		t.Errorf("expected slot (2, 7), got (%d, %d)", newX, newY)
	}

	item1.SetHidden(true)
	newX, newY, ok = FindNearestEmptySlot(hiddenTarget, items)
	if !ok || newX != 2 || newY != 4 {
		t.Errorf("expected original slot (2, 4) when free, got (%d, %d)", newX, newY)
	}
}

func TestParseSlot(t *testing.T) {
	cases := []struct {
		input string
		wantX byte
		wantY byte
		wantOK bool
	}{
		{"2,4", 2, 4, true},
		{"(2,4)", 2, 4, true},
		{"42, 10", 42, 10, true},
		{"(42, 10)", 42, 10, true},
		{"invalid", 0, 0, false},
		{"2", 0, 0, false},
		{"2,4,6", 0, 0, false},
	}

	for _, tc := range cases {
		x, y, ok := ParseSlot(tc.input)
		if ok != tc.wantOK || (ok && (x != tc.wantX || y != tc.wantY)) {
			t.Errorf("ParseSlot(%q) = (%d, %d, %v), want (%d, %d, %v)", tc.input, x, y, ok, tc.wantX, tc.wantY, tc.wantOK)
		}
	}
}

func TestTableMoveItem(t *testing.T) {
	itA := &Setting{Prompt: "Item A", MenuName: "Menu 1", X: 2, Y: 4}
	itB := &Setting{Prompt: "Item B", MenuName: "Menu 1", X: 42, Y: 4}
	table := &Table{Items: []*Setting{itA, itB}}

	// Move into vacant slot
	swapped := table.MoveItem(itA, 2, 10)
	if swapped != nil {
		t.Errorf("expected no swap into vacant slot, got %v", swapped)
	}
	if itA.X != 2 || itA.Y != 10 {
		t.Errorf("expected itA at (2, 10), got (%d, %d)", itA.X, itA.Y)
	}

	// Move into occupied slot (should swap)
	swapped = table.MoveItem(itA, 42, 4)
	if swapped != itB {
		t.Errorf("expected swap with itB, got %v", swapped)
	}
	if itA.X != 42 || itA.Y != 4 {
		t.Errorf("expected itA at (42, 4), got (%d, %d)", itA.X, itA.Y)
	}
	if itB.X != 2 || itB.Y != 10 {
		t.Errorf("expected itB at (2, 10), got (%d, %d)", itB.X, itB.Y)
	}
}
