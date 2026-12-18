// The self-test of make arm: a 64-bit value narrowed to size_t without a
// cast. On the Mac's 64-bit processor that is no narrowing, so only a real
// 32-bit build with -Wconversion refuses it, as make arm must.

#include <stddef.h>
#include <stdint.h>

size_t arm_sample(uint64_t value) {
    return value;
}
