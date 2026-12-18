// The USB recorder: a test double that plays the glue and the host around the
// transport. It carries out the transport's actions as the glue would, keeps
// every Bulk-In packet, stall and card call, and gives the transport the
// events that follow: a packet read, a packet sent, a card call's end. A test
// can hold the armed Bulk-In packet or the card call back, and give other
// events first.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

#include "../core/bot.h"

#define RECORDER_BUFFER  4096 // the block buffer: 8 blocks of 512 bytes
#define RECORDER_BYTES   32768 // Bulk-In and Bulk-Out bytes kept, and card writes
#define RECORDER_PACKETS 1024
#define RECORDER_CALLS   64

typedef struct {
    BotActionKind kind; // BotActionRead or BotActionWrite
    uint32_t id, lba, count;
} RecorderCall;

typedef struct {
    Bot bot;
    uint8_t buffer[RECORDER_BUFFER];
    unsigned actions; // every action the transport asked for

    // Bulk-In: every packet the host got, in order, and the one armed.
    uint8_t in[RECORDER_BYTES];
    size_t in_size;
    uint32_t in_packets[RECORDER_PACKETS]; // their sizes
    size_t in_count;
    bool hold_in; // keep an armed packet until recorder_release_in
    const uint8_t* armed;
    uint32_t armed_size;

    // Bulk-Out: the host's packets that wait, and the read that is asked for.
    uint8_t out[RECORDER_BYTES];
    uint32_t out_packets[RECORDER_PACKETS];
    size_t out_queued, out_taken, out_size, out_at; // packets queued, read; bytes
    bool receiving;
    uint8_t* receive;
    uint32_t receive_size;

    bool stalled_in, stalled_out;
    unsigned stalls_in, stalls_out;

    // Card calls. A read fills the buffer with recorder_block_byte, a write
    // adds its blocks to written. Each ends with card.
    RecorderCall calls[RECORDER_CALLS];
    size_t call_count;
    BotCard card;
    bool hold_card; // keep the call's end until recorder_release_card
    bool card_held;
    BotEvent held;
    uint8_t written[RECORDER_BYTES];
    size_t written_size;

    unsigned finished; // CSWs that went out (BotActionFinished)
    // Packets and card calls that would run past the end of the buffer.
    unsigned overruns;

    // A card behind the card calls, if the test gives one (mem_card_call):
    // it carries out each call instead of the fill and the written bytes
    // above, and says how the call ended.
    BotCard (*card_call)(void* context, BotActionKind kind, uint32_t lba, uint32_t count, uint8_t* data);
    void* card_context;
    // Called on each BotActionFinished, once a CSW went out, as the glue
    // does (scsi_finished).
    void (*on_finished)(void* context);
    void* finished_context;
    // Bulk-In bytes or packets, Bulk-Out bytes and card calls that didn't
    // fit in their logs above. A test that overflows them tests nothing.
    unsigned overflows;
    uint32_t tag; // the tag of the last recorder_command
} Recorder;

// What the host got for a command of recorder_command: its Data-In, then a
// CSW with the command's tag and signature, if one came.
typedef struct {
    const uint8_t* data;
    uint32_t size;
    bool csw;
    BotStatus status;
    uint32_t residue;
} RecorderReply;

// recorder_init starts a transport over the recorder's buffer, unconfigured.
void recorder_init(Recorder* rec, BotCommands commands);
// recorder_event gives the transport an event from the glue, then carries out
// what follows. As the glue does, it drops an armed Bulk-In packet on a reset,
// a bus reset or a new configuration, forgets the read on a bus reset, and
// clears an endpoint's halt on Clear Feature HALT before the transport hears
// of it.
void recorder_event(Recorder* rec, BotEvent event);
// recorder_host_out queues one Bulk-Out transfer of the host, in packets of 64
// bytes and a short last one, then carries out what follows.
void recorder_host_out(Recorder* rec, const uint8_t* bytes, size_t size);
void recorder_release_in(Recorder* rec);
void recorder_release_card(Recorder* rec);
// recorder_command has the host send one command: a CBW for LUN 0 with tag,
// flags, length and the command block cb, then for Data-Out length bytes
// from out, or none if out is NULL: the test then sends them itself with
// recorder_host_out. First it forgets the Bulk-In packets of earlier
// commands, and the host's Bulk-Out bytes if all were read. It returns
// recorder_reply.
RecorderReply recorder_command(
    Recorder* rec,
    uint32_t tag,
    const uint8_t* cb,
    uint8_t cb_length,
    uint8_t flags,
    uint32_t length,
    const uint8_t* out);
// recorder_reply is what the host got since the last recorder_command, also
// after a held packet or card call was released.
RecorderReply recorder_reply(const Recorder* rec);
// recorder_block_byte is byte at of block lba, as a card read gives it.
uint8_t recorder_block_byte(uint32_t lba, uint32_t at);
