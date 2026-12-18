package rom

import (
	"bytes"
	"os"
	"path/filepath"
	"testing"
)

func findROM(relPath string) string {
	candidates := []string{
		relPath,
		"../../" + relPath,
		"../" + relPath,
	}
	for _, c := range candidates {
		if _, err := os.Stat(c); err == nil {
			return c
		}
	}
	return ""
}

func TestAward450DTK486(t *testing.T) {
	romPath := findROM("tests/fixtures/4siw005.bin")
	if romPath == "" {
		t.Skip("DTK 486 ROM not found")
	}

	r, err := Open(romPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	if !r.IsRaw {
		t.Errorf("Expected r.IsRaw to be true for 64KB raw 4.50 ROM")
	}
	if r.Size != 65536 {
		t.Errorf("Expected 65536 bytes, got %d", r.Size)
	}
	if r.AwardVersion != "Award Modular BIOS v4.50G" {
		t.Errorf("Expected Award Modular BIOS v4.50G, got %q", r.AwardVersion)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	t.Logf("DTK 486: parsed %d items across %d menus", len(table.Items), len(table.Menus))
	if len(table.Items) < 50 {
		t.Errorf("Expected at least 50 menu items, got %d", len(table.Items))
	}
	if len(table.Menus) < 3 {
		t.Errorf("Expected at least 3 menus, got %d", len(table.Menus))
	}

	vw := table.FindByName("Virus Warning")
	if vw == nil {
		t.Fatalf("Could not find 'Virus Warning' in parsed items")
	}

	initialHidden := 0
	for _, it := range table.Items {
		if it.IsHidden() {
			initialHidden++
		}
	}
	t.Logf("DTK 486 initial hidden items: %d", initialHidden)
	if initialHidden == 0 {
		t.Fatalf("Expected hidden items in DTK 486 ROM")
	}

	unhidden := table.UnhideAll()
	if unhidden != initialHidden {
		t.Errorf("UnhideAll unhid %d items, want %d", unhidden, initialHidden)
	}

	table.Apply(r.SystemBytes())
	err = r.ReplaceSystemBIOS(r.SystemBytes())
	if err != nil {
		t.Fatalf("ReplaceSystemBIOS failed: %v", err)
	}

	var sum byte
	for _, b := range r.RawData {
		sum += b
	}
	if sum != 0 {
		t.Fatalf("Whole-ROM checksum failed: sum=0x%02X, expected 0x00", sum)
	}

	r2, err := Parse(r.RawData)
	if err != nil {
		t.Fatalf("Re-parsing modified ROM failed: %v", err)
	}
	for _, it := range r2.Items() {
		if it.IsHidden() {
			t.Errorf("Item %q is still hidden after UnhideAll and Apply", it.CleanPrompt())
		}
	}
}

func TestAward450HOT543(t *testing.T) {
	romPath := findROM("chipsets/2A5UI_opti_82c822_596_597/roms/2A5UIH22/032895.bin")
	if romPath == "" {
		t.Skip("Shuttle HOT-543 ROM not found")
	}

	r, err := Open(romPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	if !r.IsRaw {
		t.Errorf("Expected r.IsRaw to be true for 128KB raw 4.50 ROM")
	}
	if r.Size != 131072 {
		t.Errorf("Expected 131072 bytes, got %d", r.Size)
	}
	if r.AwardVersion != "Award Modular BIOS v4.50G" {
		t.Errorf("Expected Award Modular BIOS v4.50G, got %q", r.AwardVersion)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	t.Logf("HOT-543: parsed %d items across %d menus", len(table.Items), len(table.Menus))
	if len(table.Items) < 50 {
		t.Errorf("Expected at least 50 menu items, got %d", len(table.Items))
	}

	autoCfg := table.FindByName("Auto Configuration")
	if autoCfg == nil {
		t.Fatalf("Could not find 'Auto Configuration' in HOT-543 items")
	}

	ncrMod := r.GetModule("ncr306.16k")
	if ncrMod == nil {
		t.Fatalf("Expected LHA module 'ncr306.16k' in lower 64KB")
	}
	lowerCopy := make([]byte, 0x10000)
	copy(lowerCopy, r.RawData[:0x10000])

	table.UnhideAll()
	table.Apply(r.SystemBytes())
	err = r.ReplaceSystemBIOS(r.SystemBytes())
	if err != nil {
		t.Fatalf("ReplaceSystemBIOS failed: %v", err)
	}

	var upperSum byte
	for _, b := range r.RawData[0x10000:] {
		upperSum += b
	}
	if upperSum != 0 {
		t.Fatalf("Upper 64KB checksum failed: sum=0x%02X, expected 0x00", upperSum)
	}

	if !bytes.Equal(lowerCopy, r.RawData[:0x10000]) {
		t.Fatalf("Lower 64KB LHA modules were modified during F000 update!")
	}
}

func TestAward451TrimmedSystemModule(t *testing.T) {
	romPath := findROM("chipsets/2A69K_intel_440bx_zx_gx/roms/2A69KA1JC/120699.bin")
	if romPath == "" {
		t.Skip("ROM 120699.bin not found")
	}

	r, err := Open(romPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	if len(table.Items) < 100 {
		t.Errorf("Expected >= 100 menu items from 120699.bin, got %d", len(table.Items))
	}

	origCount := len(table.Items)
	table.UnhideAll()
	if err := r.ApplySettings(); err != nil {
		t.Fatalf("ApplySettings failed: %v", err)
	}

	reloaded, err := Parse(r.RawData)
	if err != nil {
		t.Fatalf("Parse rebuilt failed: %v", err)
	}

	if len(reloaded.Items()) != origCount {
		t.Errorf("Item count drift after rebuild: original %d, rebuilt %d", origCount, len(reloaded.Items()))
	}
}

func TestAward450RawROMSave(t *testing.T) {
	romPath := findROM("chipsets/2A5UM_opti_82c546_547/roms/2A5UMB01/112394.bin")
	if romPath == "" {
		t.Skip("Opti 546 ROM 112394.bin not found")
	}

	r, err := Open(romPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	if !r.IsRaw {
		t.Fatalf("Expected r.IsRaw to be true for raw 128KB ROM")
	}

	origLower := make([]byte, 0x10000)
	copy(origLower, r.RawData[:0x10000])

	origItemCount := len(r.Items())
	if origItemCount == 0 {
		t.Fatalf("Expected settings in original ROM")
	}

	r.Table.UnhideAll()

	outPath := filepath.Join(t.TempDir(), "saved.bin")
	if err := r.Save(outPath); err != nil {
		t.Fatalf("Save failed: %v", err)
	}

	r2, err := Open(outPath)
	if err != nil {
		t.Fatalf("Reopening saved raw ROM failed: %v", err)
	}

	if r2.Table == nil {
		t.Fatalf("Reopened raw ROM has nil Table (setup table was wiped)")
	}
	if len(r2.Items()) != origItemCount {
		t.Errorf("Expected %d settings after save/reopen, got %d", origItemCount, len(r2.Items()))
	}
	if len(r2.Menus()) == 0 {
		t.Errorf("Expected menus in reopened raw ROM, got 0")
	}

	if !bytes.Equal(origLower, r2.RawData[:0x10000]) {
		t.Errorf("Lower 64KB expansion ROM was corrupted during Save!")
	}
}

func TestAward450SparseIRQChoices(t *testing.T) {
	romPath := findROM("chipsets/2A5UM_opti_82c546_547/roms/2A5UMD49/080195.bin")
	if romPath == "" {
		t.Skip("Opti 546A ROM 080195.bin not found")
	}

	r, err := Open(romPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	expected := map[string]string{
		"1st Available IRQ": "9",
		"2nd Available IRQ": "10",
		"3rd Available IRQ": "11",
		"4th Available IRQ": "5",
	}

	for name, want := range expected {
		it := r.Table.FindByName(name)
		if it == nil {
			t.Fatalf("Could not find setting %q", name)
		}
		if got := it.OptimalString(); got != want {
			t.Errorf("%s: got %q, want %q", name, got, want)
		}
	}

	// Test cycling forward on 4th Available IRQ (currently "5")
	it4 := r.Table.FindByName("4th Available IRQ")
	it4.CycleChoice(true)
	if got := it4.OptimalString(); got != "9" {
		t.Errorf("4th Available IRQ after cycle: got %q, want %q", got, "9")
	}

	// Test cycling forward on 1st Available IRQ (currently "9", masked upper nibble 0xF0)
	it1 := r.Table.FindByName("1st Available IRQ")
	it1.CycleChoice(true)
	if got := it1.OptimalString(); got != "10" {
		t.Errorf("1st Available IRQ after cycle: got %q, want %q", got, "10")
	}
	if it1.SetupDefault != 0xA0 {
		t.Errorf("1st Available IRQ shifted value: got 0x%X, want 0xA0", it1.SetupDefault)
	}
}
