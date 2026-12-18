# Vendored LHa for UNIX

This directory contains the unmodified upstream source of **LHa for UNIX 1.14i**
(the Autoconf version maintained by Koji Arai), vendored so `reward/lha` can
link it as a CGO static library.

- Build: `task build:native` (or `task workplace:build:native`) runs
  `autoreconf && ./configure && make` here and archives `src/liblha.a`.
- License: redistribution, reposting and modification are permitted under the
  terms in `man/lha.man` (Japanese). Key conditions for this vendoring:
  copyright notices are retained, the full source and documentation are
  shipped (binary-only redistribution is not allowed), and this software is
  not distributed as "LHa" itself.
