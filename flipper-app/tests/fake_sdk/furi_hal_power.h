// A fake of the one furi_hal_power call that the glue uses (decision D10),
// written by hand to the pinned SDK's signature.

#pragma once

float furi_hal_power_get_usb_voltage(void);
