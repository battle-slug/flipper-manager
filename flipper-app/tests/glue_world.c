// The glue's test world (glue_world.h).

#include "glue_world.h"

#include <stdio.h>
#include <string.h>

#include "check.h"

#include "fake_sdk/fake.h"

App world_app;

void world_reset(void) {
    fake_reset(64);
    memset(&world_app, 0, sizeof world_app);
    world_app.worker = furi_thread_alloc_ex("SdCardReader", 1024, NULL, NULL);
    world_app.worker_id = furi_thread_get_id(world_app.worker);
    fake.thread_started = fake.thread_running = true;
    fake.context = FakeWorker;
}

void world_usb_ours(void) {
    world_reset();
    furi_hal_usb_set_config(&glue_usb, &world_app);
}

bool world_check_text(const char* got, const char* want, const char* file, int line) {
    static char message[2048];
    snprintf(message, sizeof message, "\"%s\" (wanted \"%s\")", got, want);
    return check_true(strcmp(got, want) == 0, file, line, message);
}

Mac mac;

void mac_reset(void) {
    memset(&mac, 0, sizeof mac);
}

MacCommand* mac_add(const uint8_t* cb, uint8_t cb_size, uint32_t length) {
    MacCommand* command = &mac.command[mac.count++];
    uint8_t* cbw = command->cbw;
    memcpy(cbw, "USBC", 4);
    cbw[4] = (uint8_t)mac.count; // the tag
    cbw[8] = (uint8_t)length;
    cbw[9] = (uint8_t)(length >> 8);
    cbw[12] = length ? 0x80 : 0;
    cbw[14] = cb_size;
    memcpy(cbw + 15, cb, cb_size);
    command->length = length;
    return command;
}

MacCommand* mac_add_out(const uint8_t* cb, uint8_t cb_size, uint32_t length) {
    MacCommand* command = mac_add(cb, cb_size, length);
    command->cbw[12] = 0;
    command->length = 0;
    command->out_length = length;
    return command;
}

// The Mac's first enumeration, as the HAL and the bus give it: the bus idles
// for a moment after the attach, a suspend; then the Mac's reset wakes it.
void mac_step(void) {
    if(fake.usb_if == &glue_usb && fake.pull_up && !mac.enumerated) {
        if(!mac.idled) {
            host_suspend();
            mac.idled = true;
            return;
        }
        host_wakeup();
        host_bus_reset();
        host_configure(1);
        mac.enumerated = true;
        return;
    }
    if(!mac.enumerated || mac.current >= mac.count) {
        if(mac.after) mac.after();
        return;
    }
    MacCommand* command = &mac.command[mac.current];
    if(!command->sent) {
        command->sent = host_send(0x02, command->cbw, sizeof command->cbw);
        return;
    }
    uint8_t packet[64];
    if(command->put < command->out_length) {
        uint32_t left = command->out_length - command->put;
        uint32_t size = left < 64 ? left : 64;
        for(uint32_t i = 0; i < size; i++) packet[i] = (uint8_t)((command->put + i) % 251);
        if(host_send(0x02, packet, size)) command->put += size;
        return;
    }
    int32_t size = host_take(0x81, packet);
    if(size < 0) return;
    if(command->got < command->length) {
        memcpy(command->data + command->got, packet, (size_t)size);
        command->got += (uint32_t)size;
        return;
    }
    memcpy(command->csw, packet, sizeof command->csw);
    command->done = true;
    mac.current++;
}

void world_open(const char* argument) {
    world_reset();
    FuriThread* worker = world_app.worker;
    glue_open(&world_app, argument);
    world_app.worker = worker;
    world_app.worker_id = furi_thread_get_id(worker);
}

void world_run(uint32_t waits) {
    for(uint32_t i = 0; i < waits && !world_app.exit; i++) {
        uint32_t flags = furi_thread_flags_wait(GLUE_FLAGS, FuriFlagWaitAny, GLUE_TICK_MS);
        if(flags & FuriFlagError) flags = 0;
        glue_signals(&world_app, flags);
    }
}

const char* world_text(void) {
    static char text[READER_TEXT_SIZE];
    reader_text(&world_app.reader, text, sizeof text);
    return text;
}

void world_lend(const char* argument) {
    world_open(argument);
    mac_reset();
    fake.on_wait = mac_step;
    glue_start(&world_app);
    for(int i = 0; i < 100 && !(mac.enumerated && world_app.rx_armed); i++) world_run(1);
    fake.on_wait = NULL;
}

void world_serve(void) {
    fake.on_wait = mac_step;
    for(int i = 0; i < 200 && mac.current < mac.count; i++) world_run(1);
    fake.on_wait = NULL;
}
