package rom

import (
	"strings"
	"testing"
)

func TestChaintechUnhideAll(t *testing.T) {
	romPath := findROM("tests/boards/ct6ssa2/stock.bin")
	if romPath == "" {
		t.Skip("Chaintech stock ROM not found")
	}

	r, err := Open(romPath)
	if err != nil {
		t.Fatalf("Open failed: %v", err)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	initialHidden := 0
	for _, it := range table.Items {
		if it.IsHidden() {
			initialHidden++
		}
	}
	t.Logf("Chaintech CT-6SSA2 total items: %d, hidden items: %d", len(table.Items), initialHidden)
	if initialHidden == 0 {
		t.Fatalf("Expected hidden items in Chaintech ROM, got 0")
	}

	postWrite := table.FindByName("CPU to PCI Post Write")
	if postWrite == nil || !postWrite.IsHidden() {
		t.Fatalf("Expected 'CPU to PCI Post Write' to be hidden in Chaintech stock ROM")
	}

	rasPrecharge := table.FindByName("RAS Precharge Time")
	if rasPrecharge == nil || !rasPrecharge.IsHidden() {
		t.Fatalf("Expected 'RAS Precharge Time' to be hidden in Chaintech stock ROM")
	}

	unhiddenCount := table.UnhideAll()
	t.Logf("Unhid %d vendor-hidden items", unhiddenCount)

	if unhiddenCount != initialHidden {
		t.Fatalf("Expected to unhide %d items, unhid %d", initialHidden, unhiddenCount)
	}

	if postWrite.IsHidden() || rasPrecharge.IsHidden() {
		t.Fatalf("Items still hidden after UnhideAll")
	}

	err = r.ApplySettings()
	if err != nil {
		t.Fatalf("ApplySettings failed: %v", err)
	}

	if !r.ValidateChecksum() {
		t.Fatalf("ROM checksum invalid after rebuilding")
	}
	if r.SystemModule.Offset != 0x20000 {
		t.Fatalf("Expected SystemModule to retain 0x20000 offset, got 0x%X", r.SystemModule.Offset)
	}
	t.Logf("SUCCESS: Rebuilt Chaintech ROM with all 17 chipset settings unhidden and valid checksum!")
}

func TestViaApollo6ASA4(t *testing.T) {
	romPath := findROM("tests/boards/6asa4/stock.bin")
	if romPath == "" {
		t.Skip("6ASA4 stock ROM not found")
	}

	r, err := Open(romPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	nb, sb := r.Chipset()
	t.Logf("Detected Chipset: NB=%q, SB=%q", nb, sb)
	if nb != "VIA Apollo Pro 133A Northbridge" {
		t.Errorf("expected NB 'VIA Apollo Pro 133A Northbridge', got %q", nb)
	}
	if sb != "VIA VT82C686A Southbridge" {
		t.Errorf("expected SB 'VIA VT82C686A Southbridge', got %q", sb)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	t.Logf("Successfully parsed %d setup items across %d menus from 6ASA4 stock ROM", len(table.Items), len(table.Menus))
	if len(table.Items) < 50 {
		t.Errorf("expected at least 50 items across all menus, got %d", len(table.Items))
	}

	fastRW := table.FindByName("Fast R-W Turn Around")
	if fastRW == nil {
		t.Fatalf("could not find 'Fast R-W Turn Around'")
	}
	t.Logf("Found %q: %s (menu: %s)", fastRW.CleanPrompt(), fastRW.RegisterDescription(), fastRW.MenuName)
	if fastRW.RegisterDescription() != "VIA Apollo Pro 133A Northbridge Reg 0x6B [5] (mask 0x20)" {
		t.Errorf("unexpected register description: %q", fastRW.RegisterDescription())
	}
}

func TestAliAladdin5RSA2(t *testing.T) {
	romPath := findROM("tests/boards/5rsa2/stock.bin")
	if romPath == "" {
		t.Skip("5RSA2 stock ROM not found")
	}

	r, err := Open(romPath)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}

	nb, sb := r.Chipset()
	t.Logf("Detected Chipset: NB=%q, SB=%q", nb, sb)
	if nb != "ALi Aladdin V Northbridge" {
		t.Errorf("expected NB 'ALi Aladdin V Northbridge', got %q", nb)
	}
	if sb != "ALi M1543 Southbridge" {
		t.Errorf("expected SB 'ALi M1543 Southbridge', got %q", sb)
	}

	table := r.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	t.Logf("Parsed %d items across %d menus in 5RSA2", len(table.Items), len(table.Menus))

	for _, it := range table.Items {
		for _, c := range it.Choices {
			if strings.HasSuffix(strings.TrimSpace(c), ":") {
				t.Errorf("Item %q has bogus prompt-like choice %q", it.CleanPrompt(), c)
			}
		}
		if it.CleanPrompt() == "VGA Frame Buffer" {
			if len(it.Choices) != 2 || it.Choices[0] != "Disabled" || it.Choices[1] != "Enabled" {
				t.Errorf("VGA Frame Buffer choices unexpected: %#v", it.Choices)
			}
			if it.OptimalString() != "Enabled" {
				t.Errorf("VGA Frame Buffer optimal string expected 'Enabled', got %q", it.OptimalString())
			}
		}
		if it.CleanPrompt() == "(hh:mm:ss)" {
			t.Fatalf("Found bogus table overrun item: %q", it.Prompt)
		}
	}

	unhidden := table.UnhideAll()
	t.Logf("Unhid %d hidden settings across all menus in 5RSA2", unhidden)
	if unhidden == 0 {
		t.Errorf("Expected hidden settings in other menus to be unhidden, got 0")
	}
}
