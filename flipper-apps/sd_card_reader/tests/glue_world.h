// The glue's test world (decision D10): one App with its worker alive, as the
// glue's callbacks find it, and helpers that bring USB to a state through the
// fakes, as the HAL and the host would.

#pragma once

#include "../flipper/glue.h"

extern App world_app;

// world_reset starts a test: the fakes reset with a card of 64 blocks, an
// App whose worker runs, and the test in the worker's place.
void world_reset(void);
// world_usb_ours also switches USB to the app's mode, as the worker does.
void world_usb_ours(void);

// A check of a text that shows both when they differ.
bool world_check_text(const char* got, const char* want, const char* file, int line);
#define CHECK_TEXT(got, want) world_check_text((got), (want), __FILE__, __LINE__)

// The Mac, played at each wait of the worker: it enumerates the app's
// device once the app's mode runs and the bus has idled for a moment, then
// sends each command's CBW and Data-Out packets, takes its Data-In packets
// and its CSW, one step a wait, as the worker leaves room.
typedef struct {
    uint8_t cbw[31];
    uint32_t out_length, put; // Data-Out bytes, and those sent
    uint32_t length; // Data-In bytes
    uint8_t data[1024];
    uint32_t got;
    uint8_t csw[13];
    bool sent, done;
} MacCommand;

#define MAC_COMMANDS 8
typedef struct {
    bool idled; // the bus idled after the attach, before the Mac's reset
    bool enumerated;
    MacCommand command[MAC_COMMANDS];
    uint32_t count, current;
    void (*after)(void); // once every command is done, at each wait
} Mac;

extern Mac mac;

// mac_reset forgets the Mac's commands; mac_add adds one, a CDB of cb_size
// bytes with length bytes of Data-In.
void mac_reset(void);
MacCommand* mac_add(const uint8_t* cb, uint8_t cb_size, uint32_t length);
// mac_add_out adds one with length bytes of Data-Out, byte i of it i % 251.
MacCommand* mac_add_out(const uint8_t* cb, uint8_t cb_size, uint32_t length);
// mac_step is the Mac's turn: fake.on_wait.
void mac_step(void);
// The status byte of a command's CSW.
#define MAC_STATUS(command) ((command)->csw[12])

// world_open starts a test of the app's parts: as world_reset, and the app
// set up by glue_open for argument, its worker the world's thread.
void world_open(const char* argument);
// world_run is waits of the worker's loop: a wait on its flags, then
// glue_signals for them, as glue_worker does, until the reader exits.
void world_run(uint32_t waits);
// world_text is what the reader's screen shows now.
const char* world_text(void);
// world_lend is world_open, then the worker's start and its waits, with the
// Mac playing, until the Mac has enumerated the app's device and the
// transport waits for a command. world_serve runs the waits, the Mac
// playing, until the Mac has done each command that it was given.
void world_lend(const char* argument);
void world_serve(void);
