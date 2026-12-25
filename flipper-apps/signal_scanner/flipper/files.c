#include "files.h"

#include <stdio.h>
#include <string.h>

// snprintf is called as a function, not through the C library's checking
// macro, whose size test the tests can't run both ways.

// So few lengths hold nothing that a device would send.
#define FEWEST 16

// make begins a file of the folder.
static void make(Files* files, File* file, const char* name) {
    char path[64];
    (snprintf)(path, sizeof path, "%s/%s", files->folder, name);
    files->ok = files->ok && storage_file_open(file, path, FSAM_WRITE, FSOM_CREATE_NEW);
}

static bool write(void* context, const char* text, size_t size) {
    return storage_file_write(context, text, size) == size;
}

static void add(Files* files, File* file, const char* line) {
    files->ok = files->ok && write(file, line, strlen(line));
}

void files_open(Files* files, const DateTime* now) {
    Storage* storage = furi_record_open(RECORD_STORAGE);
    *files = (Files){
        .storage = storage,
        .stops = storage_file_alloc(storage),
        .minutes = storage_file_alloc(storage),
        .recording = storage_file_alloc(storage),
    };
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
    make(files, files->stops, "stops.csv");
    add(files, files->stops, report_stops);
    make(files, files->minutes, "minutes.csv");
    add(files, files->minutes, report_minutes);
}

void files_take(Files* files, const Take* take, uint32_t clock, uint32_t ms) {
    const ListenStop* stop = &take->stop;
    uint32_t file = 0;
    if(stop->strong && take->recording.count >= FEWEST && files->saved < FILES_MAX && files->ok) {
        char name[16];
        file = ++files->saved;
        (snprintf)(name, sizeof name, "%05u.sub", (unsigned)file);
        make(files, files->recording, name);
        files->ok = files->ok &&
                    recording_save(&take->recording, listen_bands[stop->band], stop->fm, write, files->recording);
        files->ok = storage_file_close(files->recording) && files->ok;
    }
    char line[REPORT_LINE];
    report_stop(line, clock, ms, stop, take->recording.count, file);
    add(files, files->stops, line);
}

void files_minute(Files* files, const Report* report) {
    char line[REPORT_LINE];
    report_minute(line, report);
    add(files, files->minutes, line);
    // From here on, a crash can't take what there is.
    files->ok = files->ok && storage_file_sync(files->stops) && storage_file_sync(files->minutes);
}

void files_close(Files* files) {
    File* all[] = {files->stops, files->minutes, files->recording};
    for(size_t i = 0; i < 3; i++) {
        storage_file_close(all[i]);
        storage_file_free(all[i]);
    }
    furi_record_close(RECORD_STORAGE);
}
