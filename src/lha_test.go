package reward

import (
	"bytes"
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
