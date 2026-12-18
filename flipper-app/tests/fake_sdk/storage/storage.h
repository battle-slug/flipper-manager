// A fake of the storage calls that the glue uses (decision D10), written by
// hand to the signatures of the pinned SDK's applications/services/storage
// headers.

#pragma once

#include <stdbool.h>
#include <stdint.h>

#define RECORD_STORAGE          "storage"
#define STORAGE_EXT_PATH_PREFIX "/ext"
#define EXT_PATH(path)          STORAGE_EXT_PATH_PREFIX "/" path

typedef enum {
    FSAM_READ = (1 << 0),
    FSAM_WRITE = (1 << 1),
    FSAM_READ_WRITE = FSAM_READ | FSAM_WRITE,
} FS_AccessMode;

typedef enum {
    FSOM_OPEN_EXISTING = 1,
    FSOM_OPEN_ALWAYS = 2,
    FSOM_OPEN_APPEND = 4,
    FSOM_CREATE_NEW = 8,
    FSOM_CREATE_ALWAYS = 16,
} FS_OpenMode;

typedef enum {
    FSE_OK,
    FSE_NOT_READY,
    FSE_EXIST,
    FSE_NOT_EXIST,
    FSE_INVALID_PARAMETER,
    FSE_DENIED,
    FSE_INVALID_NAME,
    FSE_INTERNAL,
    FSE_NOT_IMPLEMENTED,
    FSE_ALREADY_OPEN,
} FS_Error;

typedef struct Storage Storage;
typedef struct File File;

File* storage_file_alloc(Storage* storage);
void storage_file_free(File* file);
bool storage_file_open(File* file, const char* path, FS_AccessMode access_mode, FS_OpenMode open_mode);
bool storage_file_close(File* file);
FS_Error storage_common_mkdir(Storage* storage, const char* path);
bool storage_common_exists(Storage* storage, const char* path);
FS_Error storage_sd_unmount(Storage* storage);
FS_Error storage_sd_mount(Storage* storage);
FS_Error storage_sd_status(Storage* storage);
