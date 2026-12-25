// The SD Card Reader's fake of the canvas, and the call that only this app uses.

#pragma once

#include "../../../../sd_card_reader/tests/fake_sdk/gui/canvas.h"

void canvas_draw_glyph(Canvas* canvas, int32_t x, int32_t y, uint16_t ch);
