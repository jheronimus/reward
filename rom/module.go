package rom

import (
	"bytes"
	"encoding/binary"
	"fmt"
	"strings"

	"reward/lha"
)

// Module represents an Award LHA Level 1 module inside the BIOS image.
type Module struct {
	Name           string
	Offset         int
	HeaderSize     int
	CompressedSize int
	OriginalSize   int
	LoadOffset     uint16
	LoadSegment    uint16
	Attribute      byte
	CRC16          uint16
	HeaderBytes    []byte
	CompressedData []byte
	Decompressed   []byte
	IsSystemBIOS   bool
}

// ParseModuleHeader parses an Award level-1 LHA header from raw ROM data at offset.
func ParseModuleHeader(romData []byte, offset int) (*Module, error) {
	if offset < 0 || offset+27 > len(romData) {
		return nil, fmt.Errorf("offset %d out of bounds for header", offset)
	}

	headerSize := int(romData[offset])
	if headerSize < 20 || headerSize > 100 || offset+headerSize+2 > len(romData) {
		return nil, fmt.Errorf("invalid header size %d at offset 0x%X", headerSize, offset)
	}

	if !ValidateHeaderChecksum(romData[offset : offset+headerSize+2]) {
		expectedSum := romData[offset+1]
		actualSum := Checksum8(romData[offset+2 : offset+2+headerSize])
		return nil, fmt.Errorf("header checksum mismatch at offset 0x%X: got 0x%02X, expected 0x%02X", offset, actualSum, expectedSum)
	}

	sig := string(romData[offset+2 : offset+7])
	if sig != "-lh5-" {
		return nil, fmt.Errorf("unsupported compression signature %q at offset 0x%X", sig, offset)
	}

	compSize := int(binary.LittleEndian.Uint32(romData[offset+7 : offset+11]))
	origSize := int(binary.LittleEndian.Uint32(romData[offset+11 : offset+15]))
	loadOffset := binary.LittleEndian.Uint16(romData[offset+15 : offset+17])
	loadSegment := binary.LittleEndian.Uint16(romData[offset+17 : offset+19])
	attr := romData[offset+19]
	fnLen := int(romData[offset+21])

	if offset+22+fnLen+2 > len(romData) {
		return nil, fmt.Errorf("filename length %d overflows at offset 0x%X", fnLen, offset)
	}

	fnBytes := romData[offset+22 : offset+22+fnLen]
	if idx := bytes.IndexByte(fnBytes, 0); idx != -1 {
		fnBytes = fnBytes[:idx]
	}
	name := string(fnBytes)

	crcIdx := offset + 22 + fnLen
	crc16 := binary.LittleEndian.Uint16(romData[crcIdx : crcIdx+2])

	fullHeaderLen := headerSize + 2
	if offset+fullHeaderLen+compSize > len(romData) {
		return nil, fmt.Errorf("compressed payload (%d bytes) exceeds ROM size at offset 0x%X", compSize, offset)
	}

	headerBytes := make([]byte, fullHeaderLen)
	copy(headerBytes, romData[offset:offset+fullHeaderLen])

	compData := make([]byte, compSize)
	copy(compData, romData[offset+fullHeaderLen:offset+fullHeaderLen+compSize])

	isSys := isSystemBIOS(name, loadSegment, origSize)

	m := &Module{
		Name:           name,
		Offset:         offset,
		HeaderSize:     headerSize,
		CompressedSize: compSize,
		OriginalSize:   origSize,
		LoadOffset:     loadOffset,
		LoadSegment:    loadSegment,
		Attribute:      attr,
		CRC16:          crc16,
		HeaderBytes:    headerBytes,
		CompressedData: compData,
		IsSystemBIOS:   isSys,
	}

	return m, nil
}

// BuildAwardLevel1Header constructs the Award Level 1 LHA header byte slice.
func BuildAwardLevel1Header(name string, origSize, compSize int, loadOffset, loadSegment uint16, crc16 uint16) []byte {
	fn := []byte(name)
	fnLen := len(fn)
	headerSize := 25 + fnLen

	buf := make([]byte, headerSize+2)
	buf[0] = byte(headerSize)
	buf[1] = 0 // Checksum calculated below
	copy(buf[2:7], "-lh5-")
	binary.LittleEndian.PutUint32(buf[7:11], uint32(compSize))
	binary.LittleEndian.PutUint32(buf[11:15], uint32(origSize))
	binary.LittleEndian.PutUint16(buf[15:17], loadOffset)
	binary.LittleEndian.PutUint16(buf[17:19], loadSegment)
	buf[19] = 0x20 // Attribute
	buf[20] = 0x01 // Level 1
	buf[21] = byte(fnLen)
	copy(buf[22:22+fnLen], fn)

	crcIdx := 22 + fnLen
	binary.LittleEndian.PutUint16(buf[crcIdx:crcIdx+2], crc16)
	buf[crcIdx+2] = 0x20 // Award OS ID / attribute (' ')
	buf[crcIdx+3] = 0x00 // Extended header size low
	buf[crcIdx+4] = 0x00 // Extended header size high

	// Compute header checksum
	buf[1] = Checksum8(buf[2 : 2+headerSize])

	return buf
}

// CompressModule compresses raw decompressed data and builds its full Award LZH stream.
func CompressModule(name string, rawData []byte, loadOffset, loadSegment uint16) (*Module, error) {
	compData, crc16, err := lha.CompressLH5(rawData)
	if err != nil {
		return nil, fmt.Errorf("compressing module %s: %w", name, err)
	}

	hdrBytes := BuildAwardLevel1Header(name, len(rawData), len(compData), loadOffset, loadSegment, crc16)

	isSys := isSystemBIOS(name, loadSegment, len(rawData))

	m := &Module{
		Name:           name,
		HeaderSize:     int(hdrBytes[0]),
		CompressedSize: len(compData),
		OriginalSize:   len(rawData),
		LoadOffset:     loadOffset,
		LoadSegment:    loadSegment,
		Attribute:      0x20,
		CRC16:          crc16,
		HeaderBytes:    hdrBytes,
		CompressedData: compData,
		Decompressed:   rawData,
		IsSystemBIOS:   isSys,
	}

	return m, nil
}

// isSystemBIOS reports whether a module represents the primary Award System BIOS image.
func isSystemBIOS(name string, loadSegment uint16, origSize int) bool {
	return strings.EqualFold(name, "original.tmp") ||
		((loadSegment == 0x5000 || loadSegment == 0x4000) && (origSize == 131072 || origSize == 65536))
}
