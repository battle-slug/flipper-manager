// The SD Card Reader's fake of furi, and the calls that only this app uses,
// written by hand to the signatures of the pinned SDK's headers (furi/core).

#pragma once

#include "../../../sd_card_reader/tests/fake_sdk/furi.h"

typedef enum {
    FuriThreadPriorityNormal = 16,
    FuriThreadPriorityHigh = 17,
} FuriThreadPriority;

void furi_thread_set_current_priority(FuriThreadPriority priority);
void furi_delay_tick(uint32_t ticks);

typedef struct FuriMessageQueue FuriMessageQueue;

FuriMessageQueue* furi_message_queue_alloc(uint32_t msg_count, uint32_t msg_size);
void furi_message_queue_free(FuriMessageQueue* instance);
FuriStatus furi_message_queue_put(FuriMessageQueue* instance, const void* msg_ptr, uint32_t timeout);
FuriStatus furi_message_queue_get(FuriMessageQueue* instance, void* msg_ptr, uint32_t timeout);
