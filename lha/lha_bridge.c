#define LHA_MAIN_SRC 1
#include <stdio.h>
#include <stdlib.h>
#include <string.h>
#include "lha_bridge.h"

#include "../native/lha/src/lha.h"
#include "../native/lha/src/prototypes.h"

/* Global options required by LHA internals */
boolean quiet = 1;
boolean quiet_mode = 1;
boolean text_mode = 0;
boolean verbose = 0;
boolean noexec = 0;
boolean force = 1;
boolean extract_broken_archive = 0;
boolean dump_lzss = 0;
boolean generic_format = 0;
boolean verify_mode = 0;
boolean euc_mode = 0;
boolean sjis_mode = 0;
int compress_method = LZHUFF5_METHOD_NUM;
int header_level = 1;
char *reading_filename = "";
char *writing_filename = "";

/* Utility functions expected by LHA internals */
void *xmalloc(size_t size) {
    void *p = malloc(size);
    if (!p) {
        fprintf(stderr, "lha_bridge: out of memory (%zu bytes)\n", size);
        exit(1);
    }
    return p;
}

void *xrealloc(void *old, size_t size) {
    void *p = realloc(old, size);
    if (!p) {
        fprintf(stderr, "lha_bridge: out of memory in realloc (%zu bytes)\n", size);
        exit(1);
    }
    return p;
}

#include <setjmp.h>

static jmp_buf lha_jmp_env;
static int lha_in_jmp = 0;

void lha_exit(int code) {
    if (lha_in_jmp) {
        longjmp(lha_jmp_env, code ? code : 1);
    }
    exit(code);
}

void error(char *fmt, ...) {
    // ignore or log
}

void warning(char *fmt, ...) {
    // ignore or log
}

void fatal_error(char *fmt, ...) {
    if (lha_in_jmp) {
        longjmp(lha_jmp_env, 1);
    }
    fprintf(stderr, "lha fatal error: %s\n", fmt ? fmt : "");
}

static int crc_initialized = 0;

int lha_compress_lh5_mem(const uint8_t *src, size_t src_len, uint8_t **dst, size_t *dst_len, uint16_t *crc16) {
    if (!crc_initialized) {
        make_crctable();
        crc_initialized = 1;
    }

    FILE *in = fmemopen((void *)src, src_len, "rb");
    if (!in) return -1;

    char *out_buf = NULL;
    size_t out_size = 0;
    FILE *out = open_memstream(&out_buf, &out_size);
    if (!out) {
        fclose(in);
        return -2;
    }

    lha_in_jmp = 1;
    if (setjmp(lha_jmp_env) != 0) {
        lha_in_jmp = 0;
        fclose(in);
        fclose(out);
        if (out_buf) free(out_buf);
        return -3;
    }

    off_t orig_size = 0;
    off_t packed_size = 0;
    char method_hdr[6] = {0};

    int crc = encode_lzhuf(in, out, (off_t)src_len, &orig_size, &packed_size, "module.bin", method_hdr);

    lha_in_jmp = 0;
    fclose(in);
    fclose(out);

    *dst = (uint8_t *)out_buf;
    *dst_len = out_size;
    if (crc16) {
        *crc16 = (uint16_t)(crc & 0xFFFF);
    }
    return 0;
}

int lha_decompress_lh5_mem(const uint8_t *src, size_t src_len, uint8_t *dst, size_t original_size, uint16_t *crc16) {
    if (!crc_initialized) {
        make_crctable();
        crc_initialized = 1;
    }

    FILE *in = fmemopen((void *)src, src_len, "rb");
    if (!in) return -1;

    char *out_buf = NULL;
    size_t out_size = 0;
    FILE *out = open_memstream(&out_buf, &out_size);
    if (!out) {
        fclose(in);
        return -2;
    }

    lha_in_jmp = 1;
    if (setjmp(lha_jmp_env) != 0) {
        lha_in_jmp = 0;
        fclose(in);
        fclose(out);
        if (out_buf) free(out_buf);
        return -3;
    }

    off_t read_size = 0;
    int crc = decode_lzhuf(in, out, (off_t)original_size, (off_t)src_len, "module.bin", LZHUFF5_METHOD_NUM, &read_size);

    lha_in_jmp = 0;
    fclose(in);
    fclose(out);

    if (out_buf) {
        size_t to_copy = (out_size < original_size) ? out_size : original_size;
        memcpy(dst, out_buf, to_copy);
        free(out_buf);
    }

    if (crc16) {
        *crc16 = (uint16_t)(crc & 0xFFFF);
    }
    return 0;
}

void lha_free_mem(uint8_t *ptr) {
    if (ptr) free(ptr);
}
