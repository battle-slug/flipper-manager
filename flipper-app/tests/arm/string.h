// A stand-in for the C library's string.h in make arm, which compiles the
// core and the glue for the Flipper's Cortex-M4 without its SDK: a
// freestanding build has stddef.h and stdint.h but no string.h. It declares
// what they use, as C11 7.24 does.

#pragma once

#include <stddef.h>

void* memcpy(void* restrict to, const void* restrict from, size_t size);
void* memset(void* to, int value, size_t size);
size_t strlen(const char* text);
int memcmp(const void* left, const void* right, size_t size);
void* memchr(const void* where, int value, size_t size);
int strcmp(const char* left, const char* right);
size_t strcspn(const char* text, const char* stops);
