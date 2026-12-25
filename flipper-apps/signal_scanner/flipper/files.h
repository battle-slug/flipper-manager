// The files of one start of the app: a folder named by date and time, with a
// table of the stops, a table of the minutes, and the recordings.

#pragma once

#include <furi_hal.h>
#include <storage/storage.h>

#include "radio.h"

// So many files are the most that a folder takes without getting slow.
#define FILES_MAX 3000

typedef struct {
    Storage* storage;
    File* file; // one at a time, and open only while it is written
    char folder[40];
    char* stops; // lines for the table that wait
    size_t waiting; // bytes of them
    uint32_t saved; // recordings
    bool ok; // until a call fails. Then nothing more is written
} Files;

void files_open(Files* files, const DateTime* now);
// files_take saves a stop, which began ms after the app's start. Its line waits
// for files_keep.
void files_take(Files* files, const Take* take, uint32_t clock, uint32_t ms);
void files_keep(Files* files);
void files_minute(Files* files, const Report* report);
void files_close(Files* files);
