// The other apps' fakes of furi, and the calls that only this app uses,
// written by hand to the signatures of the pinned SDK's headers (furi/core).

#pragma once

#include "../../../set_my_watch/tests/fake_sdk/furi.h"

void furi_thread_set_priority(FuriThread* thread, FuriThreadPriority priority);
void furi_delay_us(uint32_t microseconds);

size_t memmgr_get_free_heap(void);
size_t memmgr_get_minimum_free_heap(void);

#define UNUSED(X) (void)(X)
