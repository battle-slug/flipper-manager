#include "files.h"

#include <stdio.h>
#include <stdlib.h>
#include <string.h>

// snprintf is called as a function, not through the C library's checking
// macro, whose size test the tests can't run both ways.

// So few lengths hold nothing that a device would send.
#define FEWEST 16
// Bytes of lines that can wait, about 16 of them.
#define ROOM 1024

static bool write(void* context, const char* text, size_t size) {
    return storage_file_write(context, text, size) == size;
}

static void begin(Files* files, const char* name, FS_OpenMode mode) {
    char path[64];
    (snprintf)(path, sizeof path, "%s/%s", files->folder, name);
    files->ok = files->ok && storage_file_open(files->file, path, FSAM_WRITE, mode);
}

// end closes the file, also one that couldn't be opened or written.
static void end(Files* files) {
    files->ok = storage_file_close(files->file) && files->ok;
}

// put writes to a table and closes it again. Whoever opens a file that is open,
// such as the manager over USB, waits until it is closed, however long that takes.
static void put(Files* files, const char* name, FS_OpenMode mode, const char* text, size_t size) {
    begin(files, name, mode);
    files->ok = files->ok && write(files->file, text, size);
    end(files);
}

void files_open(Files* files, const DateTime* now) {
    Storage* storage = furi_record_open(RECORD_STORAGE);
    *files = (Files){.storage = storage, .file = storage_file_alloc(storage), .stops = malloc(ROOM)};
    (snprintf)(
        files->folder,
        sizeof files->folder,
        APP_DATA_PATH("%04u-%02u-%02u_%02u%02u%02u"),
        now->year,
        now->month,
        now->day,
        now->hour,
        now->minute,
        now->second);
    files->ok = storage_simply_mkdir(storage, files->folder);
    put(files, "stops.csv", FSOM_CREATE_NEW, report_stops, strlen(report_stops));
    put(files, "minutes.csv", FSOM_CREATE_NEW, report_minutes, strlen(report_minutes));
}

void files_take(Files* files, const Take* take, uint32_t clock, uint32_t ms) {
    const ListenStop* stop = &take->stop;
    uint32_t file = 0;
    // In FM, the strength has said that there is a sender.
    bool worth = stop->fm ? stop->signs && take->recording.count >= FEWEST : recording_holds_a_sender(&take->recording);
    if(worth && files->saved < FILES_MAX && files->ok) {
        char name[16];
        file = ++files->saved;
        (snprintf)(name, sizeof name, "%05u.sub", (unsigned)file);
        begin(files, name, FSOM_CREATE_NEW);
        files->ok = files->ok &&
                    recording_save(&take->recording, listen_bands[stop->band], stop->fm, write, files->file);
        end(files);
    }
    if(files->waiting > ROOM - REPORT_LINE) files_keep(files);
    char* line = files->stops + files->waiting;
    report_stop(line, clock, ms, stop, take->recording.count, file);
    files->waiting += strlen(line);
}

void files_keep(Files* files) {
    if(files->waiting) put(files, "stops.csv", FSOM_OPEN_APPEND, files->stops, files->waiting);
    files->waiting = 0;
}

void files_minute(Files* files, const Report* report) {
    char line[REPORT_LINE];
    report_minute(line, report);
    put(files, "minutes.csv", FSOM_OPEN_APPEND, line, strlen(line));
}

void files_close(Files* files) {
    files_keep(files);
    storage_file_free(files->file);
    free(files->stops);
    furi_record_close(RECORD_STORAGE);
}
