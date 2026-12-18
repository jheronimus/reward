#!/bin/sh
# Builds liblha.a from the vendored LHa for UNIX sources.
# Usage: native/lha/build.sh
set -e
cd "$(dirname "$0")"

autoreconf -fi
./configure
make -j"$(nproc 2>/dev/null || sysctl -n hw.ncpu 2>/dev/null || echo 4)"

cd src
rm -f liblha.a
ar rcs liblha.a append.o bitio.o crcio.o dhuf.o extract.o header.o huf.o \
	indicator.o larc.o lhadd.o lhext.o lhlist.o maketbl.o maketree.o \
	patmatch.o shuf.o slide.o util.o getopt_long.o pm2.o pm2hist.o \
	pm2tree.o support_utf8.o
