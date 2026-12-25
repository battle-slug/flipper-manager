#include "decoder.h"

#include <stddef.h>
#include <string.h>

#define MARKER 1000
// clang-format off
#define AT(field, weight) {offsetof(Frame, field), weight}
#define P {0, MARKER}
#define R {0, 0}
// What a 1 at each second adds, and to which field. P is a marker, R reserved.
static const struct {
    size_t field;
    uint32_t weight;
} table[60] = {
    P, AT(minute, 40), AT(minute, 20), AT(minute, 10), R, AT(minute, 8), AT(minute, 4), AT(minute, 2), AT(minute, 1), P,
    R, R, AT(hour, 20), AT(hour, 10), R, AT(hour, 8), AT(hour, 4), AT(hour, 2), AT(hour, 1), P,
    R, R, AT(day, 200), AT(day, 100), R, AT(day, 80), AT(day, 40), AT(day, 20), AT(day, 10), P,
    AT(day, 8), AT(day, 4), AT(day, 2), AT(day, 1), R, R, AT(sign, 4), AT(sign, 2), AT(sign, 1), P,
    AT(dut1, 8), AT(dut1, 4), AT(dut1, 2), AT(dut1, 1), R, AT(year, 80), AT(year, 40), AT(year, 20), AT(year, 10), P,
    AT(year, 8), AT(year, 4), AT(year, 2), AT(year, 1), R, AT(leap, 1), AT(leap_second, 1), AT(dst, 2), AT(dst, 1), P,
};
// clang-format on

bool decode(const char* symbols, Frame* frame) {
    memset(frame, 0, sizeof *frame);
    for(int i = 0; i < 60; i++) {
        uint32_t weight = table[i].weight;
        if((symbols[i] == 'M') != (weight == MARKER)) return false;
        if(symbols[i] == 'M' || symbols[i] == '0') continue;
        if(symbols[i] != '1' || weight == 0) return false;
        // 8 and 4, or 8 and 2, would be a digit above 9.
        if((weight == 8 || weight == 80) && (symbols[i + 1] == '1' || symbols[i + 2] == '1')) return false;
        *(uint32_t*)((char*)frame + table[i].field) += weight;
    }
    return symbols[60] == 0;
}
