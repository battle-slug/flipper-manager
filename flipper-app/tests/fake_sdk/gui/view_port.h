// A fake of the ViewPort calls that the glue uses (decision D10), written by
// hand to the signatures of the pinned SDK's view_port.h.

#pragma once

#include <stdbool.h>

#include <input/input.h>
#include "canvas.h"

typedef struct ViewPort ViewPort;

typedef void (*ViewPortDrawCallback)(Canvas* canvas, void* context);
typedef void (*ViewPortInputCallback)(InputEvent* event, void* context);

ViewPort* view_port_alloc(void);
void view_port_free(ViewPort* view_port);
void view_port_enabled_set(ViewPort* view_port, bool enabled);
void view_port_draw_callback_set(ViewPort* view_port, ViewPortDrawCallback callback, void* context);
void view_port_input_callback_set(ViewPort* view_port, ViewPortInputCallback callback, void* context);
void view_port_update(ViewPort* view_port);
