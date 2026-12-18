package lha

import (
	"bytes"
	"encoding/binary"
	"os"
	"testing"
)

func TestCompressDecompressLH5(t *testing.T) {
	original := []byte("Award Software, Inc. Award Modular BIOS v4.51PG. Testing in-memory LH5 compression & decompression!")
	// Duplicate to make it compressible
	for i := 0; i < 5; i++ {
		original = append(original, original...)
	}

	compressed, crc1, err := CompressLH5(original)
	if err != nil {
		t.Fatalf("CompressLH5 error: %v", err)
	}
	if len(compressed) == 0 || len(compressed) >= len(original) {
		t.Fatalf("CompressLH5 unexpected size: orig=%d, comp=%d", len(original), len(compressed))
	}

	decompressed, crc2, err := DecompressLH5(compressed, len(original))
	if err != nil {
		t.Fatalf("DecompressLH5 error: %v", err)
	}

	if !bytes.Equal(original, decompressed) {
		t.Fatalf("Decompressed data mismatch: got %q, want %q", decompressed, original)
	}
	if crc1 != crc2 {
		t.Fatalf("CRC mismatch: comp_crc=%04X, decomp_crc=%04X", crc1, crc2)
	}
}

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

func TestSiS5600Roundtrip(t *testing.T) {
	romPath := findROM("chipsets/2A6IL_sis_5600/roms/2A6ILF2AC/020499.bin")
	if romPath == "" {
		t.Skip("SiS5600 020499.bin ROM fixture not found")
	}

	romData, err := os.ReadFile(romPath)
	if err != nil {
		t.Fatalf("reading ROM fixture: %v", err)
	}

	// Dynamically locate the 128KB System BIOS module by scanning LHA headers
	var compData []byte
	var origSize int
	pos := 0
	for pos+27 <= len(romData) {
		idx := bytes.Index(romData[pos:], []byte("-lh5-"))
		if idx == -1 {
			break
		}
		hdrStart := pos + idx - 2
		if hdrStart < 0 || hdrStart+27 > len(romData) {
			pos = pos + idx + 1
			continue
		}
		hdrLen := int(romData[hdrStart]) + 2
		compLen := int(binary.LittleEndian.Uint32(romData[hdrStart+7 : hdrStart+11]))
		origLen := int(binary.LittleEndian.Uint32(romData[hdrStart+11 : hdrStart+15]))

		if origLen == 131072 && hdrStart+hdrLen+compLen <= len(romData) {
			compData = romData[hdrStart+hdrLen : hdrStart+hdrLen+compLen]
			origSize = origLen
			break
		}
		pos = hdrStart + hdrLen + compLen
	}
	if len(compData) == 0 {
		t.Fatalf("could not locate 128KB System BIOS module in ROM")
	}
	decompressed, crc1, err := DecompressLH5(compData, origSize)
	if err != nil {
		t.Fatalf("DecompressLH5 from ROM module failed: %v", err)
	}
	if len(decompressed) != origSize {
		t.Fatalf("DecompressLH5 size mismatch: got %d, want %d", len(decompressed), origSize)
	}

	// Re-compress the extracted 128KB payload and verify roundtrip parity
	recompressed, crc2, err := CompressLH5(decompressed)
	if err != nil {
		t.Fatalf("CompressLH5 failed: %v", err)
	}

	roundtripData, crc3, err := DecompressLH5(recompressed, origSize)
	if err != nil {
		t.Fatalf("roundtrip DecompressLH5 failed: %v", err)
	}

	if !bytes.Equal(decompressed, roundtripData) {
		t.Fatalf("Roundtrip decompressed data mismatch with authentic System BIOS payload")
	}
	if crc1 != crc2 || crc2 != crc3 {
		t.Fatalf("CRC mismatch across roundtrip: orig=%04X, recompressed=%04X, roundtrip=%04X", crc1, crc2, crc3)
	}
	t.Logf("Validated 128KB System BIOS LH5 roundtrip (orig=%d, comp=%d, crc=%04X)", origSize, len(recompressed), crc1)
}
