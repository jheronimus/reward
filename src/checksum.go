package reward

// Checksum8 computes the 8-bit sum modulo 256 of the given slice.
func Checksum8(data []byte) byte {
	var sum byte
	for _, b := range data {
		sum += b
	}
	return sum
}

// ValidateHeaderChecksum verifies that the Level-1 header checksum byte matches the sum of the header body.
func ValidateHeaderChecksum(header []byte) bool {
	if len(header) < 3 {
		return false
	}
	headerSize := int(header[0])
	if len(header) < headerSize+2 {
		return false
	}
	expected := header[1]
	actual := Checksum8(header[2 : 2+headerSize])
	return expected == actual
}

// RecalculateFSegmentChecksum ensures the last 64KB (F000:0000..FFFF) sums to 0x00 modulo 256.
func RecalculateFSegmentChecksum(sysBytes []byte) {
	if len(sysBytes) < 0x10000 {
		return
	}
	fSeg := sysBytes[len(sysBytes)-0x10000:]
	lastIdx := len(fSeg) - 1
	var sum byte
	for i := 0; i < lastIdx; i++ {
		sum += fSeg[i]
	}
	fSeg[lastIdx] = byte(0x100 - int(sum))
}
