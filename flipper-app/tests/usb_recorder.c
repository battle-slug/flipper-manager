#include "usb_recorder.h"

#include <string.h>

#include "../core/descriptors.h"

#define BLOCK 512

// The events that wait to be given to the transport, first in first out.
#define QUEUE 16
typedef struct {
    BotEvent events[QUEUE];
    size_t head, count;
} Queue;

static void put(Queue* queue, BotEvent event) {
    queue->events[(queue->head + queue->count++) % QUEUE] = event;
}

uint8_t recorder_block_byte(uint32_t lba, uint32_t at) {
    return (uint8_t)(lba * 13 + at * 7 + 5);
}

// send_armed delivers the armed Bulk-In packet to the host.
static void send_armed(Recorder* rec, Queue* queue) {
    if(rec->in_size + rec->armed_size <= RECORDER_BYTES && rec->in_count < RECORDER_PACKETS) {
        memcpy(rec->in + rec->in_size, rec->armed, rec->armed_size);
        rec->in_size += rec->armed_size;
        rec->in_packets[rec->in_count++] = rec->armed_size;
    } else {
        rec->overflows++;
    }
    rec->armed = NULL;
    put(queue, (BotEvent){.kind = BotEventSent});
}

// receive gives the transport the host's next packet, if it asked for one and
// one waits. Like a USB read, it takes at most the size asked for, and the
// rest of the packet is lost.
static void receive(Recorder* rec, Queue* queue) {
    if(!rec->receiving || rec->stalled_out || rec->out_taken == rec->out_queued) return;
    uint32_t packet = rec->out_packets[rec->out_taken++];
    uint32_t size = packet < rec->receive_size ? packet : rec->receive_size;
    memcpy(rec->receive, rec->out + rec->out_at, size);
    rec->out_at += packet;
    rec->receiving = false;
    put(queue, (BotEvent){.kind = BotEventReceived, .size = size});
}

// overruns says whether size bytes at data start in the buffer and run past
// its end.
static bool overruns(const Recorder* rec, const uint8_t* data, size_t size) {
    uintptr_t at = (uintptr_t)data, start = (uintptr_t)rec->buffer;
    return at >= start && at < start + RECORDER_BUFFER && at - start + size > RECORDER_BUFFER;
}

// fill_or_keep plays the card without a card_call: a read fills the buffer
// with recorder_block_byte, a write adds its blocks to written.
static void fill_or_keep(Recorder* rec, const BotAction* action) {
    for(uint32_t i = 0; i < action->count * BLOCK; i++) {
        if(action->kind == BotActionRead) {
            action->data[i] = recorder_block_byte(action->lba + i / BLOCK, i % BLOCK);
        } else if(rec->written_size < RECORDER_BYTES) {
            rec->written[rec->written_size++] = action->data[i];
        } else {
            rec->overflows++;
        }
    }
}

static void carry_out(Recorder* rec, const BotAction* action, Queue* queue) {
    rec->actions++;
    size_t size = action->kind == BotActionRead || action->kind == BotActionWrite ?
                      (size_t)action->count * BLOCK :
                      action->size;
    if(overruns(rec, action->data, size)) {
        rec->overruns++;
        return;
    }
    switch(action->kind) {
    case BotActionReceive:
        rec->receiving = true;
        rec->receive = action->data;
        rec->receive_size = action->size;
        break;
    case BotActionSend:
        rec->armed = action->data;
        rec->armed_size = action->size;
        if(!rec->hold_in) send_armed(rec, queue);
        break;
    case BotActionStallIn:
        rec->stalled_in = true;
        rec->stalls_in++;
        rec->armed = NULL;
        break;
    case BotActionStallOut:
        rec->stalled_out = true;
        rec->stalls_out++;
        rec->receiving = false;
        break;
    case BotActionRead:
    case BotActionWrite:
        if(rec->call_count < RECORDER_CALLS) {
            rec->calls[rec->call_count] =
                (RecorderCall){action->kind, action->id, action->lba, action->count};
        } else {
            rec->overflows++;
        }
        rec->call_count++;
        BotCard card = rec->card;
        if(rec->card_call) {
            card = rec->card_call(rec->card_context, action->kind, action->lba, action->count, action->data);
        } else {
            fill_or_keep(rec, action);
        }
        rec->held = (BotEvent){.kind = BotEventCard, .id = action->id, .card = card};
        rec->card_held = rec->hold_card;
        if(!rec->hold_card) put(queue, rec->held);
        break;
    case BotActionFinished:
        rec->finished++;
        if(rec->on_finished) rec->on_finished(rec->finished_context);
        break;
    }
}

// run gives the transport the queued events and carries out its actions,
// until nothing more follows.
static void run(Recorder* rec, Queue* queue) {
    for(;;) {
        if(queue->count == 0) receive(rec, queue);
        if(queue->count == 0) return;
        BotEvent event = queue->events[queue->head];
        queue->head = (queue->head + 1) % QUEUE;
        queue->count--;
        BotAction actions[BOT_ACTIONS];
        size_t count = bot_event(&rec->bot, event, actions);
        for(size_t i = 0; i < count; i++) carry_out(rec, &actions[i], queue);
    }
}

void recorder_init(Recorder* rec, BotCommands commands) {
    memset(rec, 0, sizeof *rec);
    bot_init(&rec->bot, commands, rec->buffer, RECORDER_BUFFER);
}

void recorder_event(Recorder* rec, BotEvent event) {
    switch(event.kind) {
    case BotEventBusReset:
        rec->receiving = false;
        rec->stalled_in = rec->stalled_out = false;
        rec->armed = NULL;
        break;
    case BotEventConfigured:
        rec->stalled_in = rec->stalled_out = false;
        rec->armed = NULL;
        break;
    case BotEventReset:
        rec->armed = NULL;
        break;
    case BotEventClearHaltIn:
        rec->stalled_in = false;
        break;
    case BotEventClearHaltOut:
        rec->stalled_out = false;
        break;
    default:
        break;
    }
    Queue queue = {0};
    put(&queue, event);
    run(rec, &queue);
}

void recorder_host_out(Recorder* rec, const uint8_t* bytes, size_t size) {
    if(rec->out_size + size > RECORDER_BYTES ||
       rec->out_queued + (size + DESCRIPTORS_PACKET_SIZE - 1) / DESCRIPTORS_PACKET_SIZE > RECORDER_PACKETS) {
        rec->overflows++;
        return;
    }
    memcpy(rec->out + rec->out_size, bytes, size);
    rec->out_size += size;
    for(size_t at = 0; at < size; at += DESCRIPTORS_PACKET_SIZE) {
        size_t left = size - at;
        rec->out_packets[rec->out_queued++] =
            (uint32_t)(left < DESCRIPTORS_PACKET_SIZE ? left : DESCRIPTORS_PACKET_SIZE);
    }
    Queue queue = {0};
    run(rec, &queue);
}

void recorder_release_in(Recorder* rec) {
    Queue queue = {0};
    if(rec->armed) send_armed(rec, &queue);
    run(rec, &queue);
}

void recorder_release_card(Recorder* rec) {
    Queue queue = {0};
    if(rec->card_held) put(&queue, rec->held);
    rec->card_held = false;
    run(rec, &queue);
}

static uint32_t get_le32(const uint8_t* bytes) {
    return (uint32_t)bytes[0] | (uint32_t)bytes[1] << 8 | (uint32_t)bytes[2] << 16 | (uint32_t)bytes[3] << 24;
}

RecorderReply recorder_reply(const Recorder* rec) {
    RecorderReply reply = {.data = rec->in, .size = (uint32_t)rec->in_size};
    if(rec->in_count == 0 || rec->in_packets[rec->in_count - 1] != BOT_CSW_SIZE) return reply;
    const uint8_t* csw = rec->in + rec->in_size - BOT_CSW_SIZE;
    if(get_le32(csw) == 0x53425355 && get_le32(csw + 4) == rec->tag) {
        reply.csw = true;
        reply.residue = get_le32(csw + 8);
        reply.status = (BotStatus)csw[12];
        reply.size -= BOT_CSW_SIZE;
    }
    return reply;
}

RecorderReply recorder_command(
    Recorder* rec,
    uint32_t tag,
    const uint8_t* cb,
    uint8_t cb_length,
    uint8_t flags,
    uint32_t length,
    const uint8_t* out) {
    rec->in_size = rec->in_count = 0;
    if(rec->out_taken == rec->out_queued) rec->out_size = rec->out_at = rec->out_queued = rec->out_taken = 0;
    rec->tag = tag;
    uint8_t cbw[BOT_CBW_SIZE] = {0x55, 0x53, 0x42, 0x43};
    for(int i = 0; i < 4; i++) {
        cbw[4 + i] = (uint8_t)(tag >> (8 * i));
        cbw[8 + i] = (uint8_t)(length >> (8 * i));
    }
    cbw[12] = flags;
    cbw[14] = cb_length;
    memcpy(cbw + 15, cb, cb_length);
    recorder_host_out(rec, cbw, sizeof cbw);
    if(!(flags & 0x80) && length > 0 && out) recorder_host_out(rec, out, length);
    return recorder_reply(rec);
}
