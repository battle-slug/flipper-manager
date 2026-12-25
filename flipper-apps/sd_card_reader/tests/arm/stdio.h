// A stand-in for the C library's stdio.h in make arm, which compiles the
// core for the Flipper's Cortex-M4 without its SDK. It declares what the
// core uses, as C11 7.21 does.
#pragma once
#include <stddef.h>
int snprintf(char* restrict to, size_t size, const char* restrict format, ...);
