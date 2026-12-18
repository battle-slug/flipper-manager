// A fake of the furi calls that the glue uses (decision D10), written by
// hand to the signatures of the pinned SDK's headers (furi/core). Nothing is
// copied from them. tests/fake_sdk/fake.h says what the fakes record.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef enum {
    FuriWaitForever = 0xFFFFFFFFU,
} FuriWait;

typedef enum {
    FuriFlagWaitAny = 0x00000000U,
    FuriFlagWaitAll = 0x00000001U,
    FuriFlagNoClear = 0x00000002U,
    FuriFlagError = 0x80000000U,
    FuriFlagErrorUnknown = 0xFFFFFFFFU,
    FuriFlagErrorTimeout = 0xFFFFFFFEU,
    FuriFlagErrorResource = 0xFFFFFFFDU,
    FuriFlagErrorParameter = 0xFFFFFFFCU,
    FuriFlagErrorISR = 0xFFFFFFFAU,
} FuriFlag;

typedef enum {
    FuriStatusOk = 0,
    FuriStatusError = -1,
    FuriStatusErrorTimeout = -2,
    FuriStatusErrorResource = -3,
    FuriStatusErrorParameter = -4,
    FuriStatusErrorNoMemory = -5,
    FuriStatusErrorISR = -6,
    FuriStatusReserved = 0x7FFFFFFF,
} FuriStatus;

// Threads and their flags.
typedef struct FuriThread FuriThread;
typedef void* FuriThreadId;
typedef int32_t (*FuriThreadCallback)(void* context);

FuriThread* furi_thread_alloc_ex(
    const char* name,
    uint32_t stack_size,
    FuriThreadCallback callback,
    void* context);
void furi_thread_free(FuriThread* thread);
void furi_thread_start(FuriThread* thread);
bool furi_thread_join(FuriThread* thread);
FuriThreadId furi_thread_get_id(FuriThread* thread);
uint32_t furi_thread_flags_set(FuriThreadId thread_id, uint32_t flags);
uint32_t furi_thread_flags_wait(uint32_t flags, uint32_t options, uint32_t timeout);

// Mutexes.
typedef enum {
    FuriMutexTypeNormal,
    FuriMutexTypeRecursive,
} FuriMutexType;

typedef struct FuriMutex FuriMutex;

FuriMutex* furi_mutex_alloc(FuriMutexType type);
void furi_mutex_free(FuriMutex* instance);
FuriStatus furi_mutex_acquire(FuriMutex* instance, uint32_t timeout);
FuriStatus furi_mutex_release(FuriMutex* instance);

// Records, the clock.
void* furi_record_open(const char* name);
void furi_record_close(const char* name);
uint32_t furi_get_tick(void);

// The critical section: like the SDK's macros, ENTER declares a local, so a
// block holds one pair.
typedef struct {
    int depth;
} FakeCritical;

FakeCritical fake_critical_enter(void);
void fake_critical_exit(FakeCritical critical);

#define FURI_CRITICAL_ENTER() FakeCritical fake_critical_ = fake_critical_enter();
#define FURI_CRITICAL_EXIT()  fake_critical_exit(fake_critical_);
