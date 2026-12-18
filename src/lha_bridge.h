#ifndef LHA_BRIDGE_H
#define LHA_BRIDGE_H

#include <stddef.h>
#include <stdint.h>

#ifdef __cplusplus
extern "C" {
#endif

int lha_compress_lh5_mem(const uint8_t *src, size_t src_len, uint8_t **dst, size_t *dst_len, uint16_t *crc16);
int lha_decompress_lh5_mem(const uint8_t *src, size_t src_len, uint8_t *dst, size_t original_size, uint16_t *crc16);
void lha_free_mem(uint8_t *ptr);

#ifdef __cplusplus
}
#endif

#endif /* LHA_BRIDGE_H */
