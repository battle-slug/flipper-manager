// A fake of the canvas calls that the glue uses (decision D10), written by
// hand to the signatures of the pinned SDK's applications/services/gui/canvas.h.

#pragma once

#include <stddef.h>
#include <stdint.h>

typedef enum {
    FontPrimary,
    FontSecondary,
    FontKeyboard,
    FontBigNumbers,
    FontTotalNumber,
} Font;

typedef struct Canvas Canvas;

void canvas_clear(Canvas* canvas);
void canvas_set_font(Canvas* canvas, Font font);
void canvas_draw_str(Canvas* canvas, int32_t x, int32_t y, const char* str);
size_t canvas_glyph_width(Canvas* canvas, uint16_t symbol);
void canvas_draw_dot(Canvas* canvas, int32_t x, int32_t y);
