// A stand-in for the C library's inttypes.h in make arm. Its format macros
// come from the compiler's own definitions of the fixed-width types, so they
// match stdint.h on the target (C11 7.8.1).
#pragma once
#include <stdint.h>
#define PRIu32 __UINT32_FMTu__
