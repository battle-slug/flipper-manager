// A fake of the GUI calls that the glue uses (decision D10), written by hand
// to the signatures of the pinned SDK's applications/services/gui/gui.h.

#pragma once

#include "canvas.h"
#include "view_port.h"

#define RECORD_GUI "gui"

typedef enum {
    GuiLayerDesktop,
    GuiLayerWindow,
    GuiLayerStatusBarLeft,
    GuiLayerStatusBarRight,
    GuiLayerFullscreen,
    GuiLayerMAX,
} GuiLayer;

typedef struct Gui Gui;

void gui_add_view_port(Gui* gui, ViewPort* view_port, GuiLayer layer);
void gui_remove_view_port(Gui* gui, ViewPort* view_port);
