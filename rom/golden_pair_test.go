package rom

import (
	"bytes"
	"testing"
)

// TestGoldenPairBinaryParity verifies that modifying a setting in a stock ROM
// (020499.bin) and applying the changes produces a decompressed System BIOS
// module that matches an authentic vendor update (020499_2.bin) bit-for-bit.
func TestGoldenPairBinaryParity(t *testing.T) {
	romPathV1 := findROM("chipsets/2A6IL_sis_5600/roms/2A6ILF2AC/020499.bin")
	romPathV2 := findROM("chipsets/2A6IL_sis_5600/roms/2A6ILF2AC/020499_2.bin")

	if romPathV1 == "" {
		t.Skip("v1 ROM not found")
	}
	if romPathV2 == "" {
		t.Skip("v2 ROM not found")
	}

	rom1, err := Open(romPathV1)
	if err != nil {
		t.Fatalf("Open v1 failed: %v", err)
	}
	rom2, err := Open(romPathV2)
	if err != nil {
		t.Fatalf("Open v2 failed: %v", err)
	}

	sys1 := rom1.SystemBytes()
	sys2 := rom2.SystemBytes()

	initialDiffs := 0
	for i := range sys1 {
		if sys1[i] != sys2[i] {
			initialDiffs++
		}
	}
	if initialDiffs != 2 {
		t.Fatalf("Expected initial diffs between v1 and v2 to be 2 bytes, got %d", initialDiffs)
	}

	table := rom1.Table
	if table == nil {
		t.Fatalf("Table is nil")
	}

	t.Logf("Parsed %d menu items from v1 System BIOS", len(table.Items))

	item := table.FindByName("CPU Pipeline Control")
	if item == nil {
		t.Fatalf("Could not find 'CPU Pipeline Control' setting in table")
	}

	t.Logf("Found item: %q | Target: %s | Optimal Default in v1: %d", item.CleanPrompt(), item.RegisterDescription(), item.SetupDefault)
	if item.SetupDefault != 2 {
		t.Fatalf("Expected initial SetupDefault to be 2 (Enabled), got %d", item.SetupDefault)
	}

	item.SetupDefault = 0
	table.Apply(sys1)
	RecalculateFSegmentChecksum(sys1)

	if !bytes.Equal(sys1, sys2) {
		diffCount := 0
		for i := range sys1 {
			if sys1[i] != sys2[i] {
				t.Errorf("Mismatch at offset 0x%05X: got 0x%02X, want 0x%02X", i, sys1[i], sys2[i])
				diffCount++
			}
		}
		t.Fatalf("Binary parity verification failed: %d bytes still differ", diffCount)
	}

	t.Logf("SUCCESS: Decompressed System BIOS module is 100%% byte-for-byte identical to v2!")

	err = rom1.ReplaceSystemBIOS(sys1)
	if err != nil {
		t.Fatalf("ReplaceSystemBIOS failed: %v", err)
	}

	if !rom1.ValidateChecksum() {
		t.Fatalf("ROM checksum verification failed")
	}
	t.Logf("SUCCESS: Rebuilt ROM container has valid module and F-segment checksums!")
}
