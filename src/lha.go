package reward

/*
#cgo CFLAGS: -I../native/lha/src -I../native/lha -DHAVE_CONFIG_H
#cgo darwin LDFLAGS: -L../native/lha/src -llha -liconv
#cgo linux LDFLAGS: -L../native/lha/src -llha
#cgo windows LDFLAGS: -L../native/lha/src -llha
#include <stdlib.h>
#include "lha_bridge.h"
*/
import "C"
import (
	"errors"
	"unsafe"
)

// CompressLH5 compresses raw data into raw -lh5- compressed stream.
func CompressLH5(data []byte) ([]byte, uint16, error) {
	if len(data) == 0 {
		return nil, 0, nil
	}

	var dst *C.uint8_t
	var dstLen C.size_t
	var crc16 C.uint16_t

	srcPtr := (*C.uint8_t)(unsafe.Pointer(&data[0]))
	srcLen := C.size_t(len(data))

	res := C.lha_compress_lh5_mem(srcPtr, srcLen, &dst, &dstLen, &crc16)
	if res != 0 {
		return nil, 0, errors.New("lha lh5 compression failed")
	}
	defer C.lha_free_mem(dst)

	out := C.GoBytes(unsafe.Pointer(dst), C.int(dstLen))
	return out, uint16(crc16), nil
}

// DecompressLH5 decompresses an -lh5- compressed stream to uncompressed bytes.
func DecompressLH5(compressed []byte, originalSize int) ([]byte, uint16, error) {
	if originalSize <= 0 {
		return nil, 0, errors.New("invalid original size")
	}
	if len(compressed) == 0 {
		return nil, 0, errors.New("empty compressed data")
	}

	out := make([]byte, originalSize)
	srcPtr := (*C.uint8_t)(unsafe.Pointer(&compressed[0]))
	srcLen := C.size_t(len(compressed))
	dstPtr := (*C.uint8_t)(unsafe.Pointer(&out[0]))
	var crc16 C.uint16_t

	res := C.lha_decompress_lh5_mem(srcPtr, srcLen, dstPtr, C.size_t(originalSize), &crc16)
	if res != 0 {
		return nil, 0, errors.New("lha lh5 decompression failed")
	}

	return out, uint16(crc16), nil
}
