// The SD Card Reader's fake of the storage calls, and those that only this app
// uses, written by hand to the signatures of the pinned SDK's header.

#pragma once

#include <stddef.h>

#include "../../../../sd_card_reader/tests/fake_sdk/storage/storage.h"

#define APP_DATA_PATH(path) "/data/" path

size_t storage_file_write(File* file, const void* buff, size_t bytes_to_write);
bool storage_file_sync(File* file);
bool storage_simply_mkdir(Storage* storage, const char* path);
