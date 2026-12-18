// The glue's worker (plan U5, worker.c): one thread runs the reader. It waits
// on its flags for at most GLUE_TICK_MS, turns them into the reader's events
// in the order that reader.h gives, and carries out the actions in order;
// each action's answer comes back as a later event, through a queue.

#include "glue.h"

#include <furi_hal_power.h>
#include <furi_hal_sd.h>

// The queue of answers. A full queue loses the answer, and the reader hears
// ReaderEventLost: a signal that the glue couldn't post (reader.h).
void glue_queue_push(App* app, ReaderEvent event) {
    if(app->queue_count == GLUE_QUEUE) {
        app->queue_lost = true;
        return;
    }
    event.now = furi_get_tick();
    app->queue[(app->queue_first + app->queue_count++) % GLUE_QUEUE] = event;
}

bool glue_queue_pop(App* app, ReaderEvent* event) {
    if(app->queue_count > 0) {
        *event = app->queue[app->queue_first];
        app->queue_first = (app->queue_first + 1) % GLUE_QUEUE;
        app->queue_count--;
        return true;
    }
    if(!app->queue_lost) return false;
    app->queue_lost = false;
    *event = (ReaderEvent){.kind = ReaderEventLost, .now = furi_get_tick()};
    return true;
}

void glue_act(App* app, const ReaderAction* action) {
    switch(action->kind) {
    case ReaderActionReceive:
        glue_usb_receive(app, action->data, action->size);
        break;
    case ReaderActionSend:
        if(!glue_usb_send(app, action->data, action->size)) glue_queue_push(app, (ReaderEvent){.kind = ReaderEventLost});
        break;
    case ReaderActionStallIn:
        glue_usb_stall(app, DESCRIPTORS_ENDPOINT_IN);
        break;
    case ReaderActionStallOut:
        glue_usb_stall(app, DESCRIPTORS_ENDPOINT_OUT);
        break;
    case ReaderActionRead:
    case ReaderActionWrite:
        glue_queue_push(app, (ReaderEvent){.kind = ReaderEventCard, .card = glue_card_io(action)});
        break;
    case ReaderActionCheckCard:
        glue_queue_push(app, (ReaderEvent){.kind = ReaderEventChecked, .present = furi_hal_sd_is_present()});
        break;
    case ReaderActionMakeFiles:
        glue_queue_push(app, glue_make_files(app));
        break;
    case ReaderActionUnmount:
        glue_queue_push(app, glue_unmount(app));
        break;
    case ReaderActionMount:
        glue_queue_push(app, glue_mount(app));
        break;
    case ReaderActionUsbSave:
        glue_usb_save(app);
        break;
    case ReaderActionUsbUnlock:
        furi_hal_usb_unlock();
        break;
    case ReaderActionUsbSwitch:
        glue_queue_push(app, (ReaderEvent){.kind = ReaderEventSwitch, .ok = glue_usb_switch(app)});
        break;
    case ReaderActionUsbLock:
        furi_hal_usb_lock();
        break;
    case ReaderActionUsbCheck:
        glue_queue_push(app, (ReaderEvent){.kind = ReaderEventUsbCheck, .usb = glue_usb_check(app)});
        break;
    case ReaderActionUsbRestore:
        glue_usb_restore(app);
        break;
    case ReaderActionDraw:
        glue_draw(app);
        break;
    default: // ReaderActionExit
        app->exit = true;
        break;
    }
}

static void carry_out(App* app, const ReaderActions* actions) {
    for(size_t i = 0; i < actions->count; i++) glue_act(app, &actions->action[i]);
}

// drain hands the reader the answers that wait, each in turn, carrying out
// the actions of each. Once the reader asked to exit, it takes nothing more.
static void drain(App* app) {
    ReaderEvent event;
    while(!app->exit && glue_queue_pop(app, &event)) {
        ReaderActions actions = reader_event(&app->reader, &event);
        carry_out(app, &actions);
    }
}

// give hands the reader one event, carries out its actions, then drains.
static void give(App* app, ReaderEvent event) {
    event.now = furi_get_tick();
    ReaderActions actions = reader_event(&app->reader, &event);
    carry_out(app, &actions);
    drain(app);
}

// The USB signals, the resets first (reader.h): a bus reset or deinit, a
// configuration that still holds, then the Bulk-Only reset and the halts, a
// packet sent, and sleep. Each of the first three drops the armed Bulk-In
// packet: the first two with the session, the reset by clearing the
// endpoint. A Clear Feature HALT was carried out in its request (usb.c), so
// the worker only halts the endpoint again if the transport asks.
static void usb_signals(App* app, uint32_t flags) {
    if(flags & GlueFlagBusReset) {
        glue_usb_session(app);
        give(app, (ReaderEvent){.kind = ReaderEventBusReset});
    }
    if((flags & GlueFlagConfigured) && GLUE_LIVE(app->session)) {
        glue_usb_session(app);
        give(app, (ReaderEvent){.kind = ReaderEventConfigured});
    }
    if(flags & GlueFlagReset) {
        glue_usb_reset(app);
        give(app, (ReaderEvent){.kind = ReaderEventReset});
    }
    if(flags & GlueFlagClearIn) give(app, (ReaderEvent){.kind = ReaderEventClearHaltIn});
    if(flags & GlueFlagClearOut) give(app, (ReaderEvent){.kind = ReaderEventClearHaltOut});
    if(glue_usb_sent(app)) give(app, (ReaderEvent){.kind = ReaderEventSent});
    if(flags & GlueFlagSleep) give(app, (ReaderEvent){.kind = app->asleep ? ReaderEventSuspend : ReaderEventResume});
}

// The buttons. A press and a release of one key in one wake come in the
// order that leaves the reader with the key as it is now: a tap ends up, a
// key released and pressed again ends down, so that its hold counts.
static void buttons(App* app, uint32_t flags) {
    uint32_t down = app->keys_down;
    for(uint32_t button = LendButtonOk; button <= LendButtonDown; button++) {
        bool press = flags & ((uint32_t)GlueFlagPress << button);
        bool release = flags & ((uint32_t)GlueFlagRelease << button);
        bool held = down & (1u << button);
        if(release && held) give(app, (ReaderEvent){.kind = ReaderEventRelease, .button = (LendButton)button});
        if(press) give(app, (ReaderEvent){.kind = ReaderEventPress, .button = (LendButton)button});
        if(release && !held) give(app, (ReaderEvent){.kind = ReaderEventRelease, .button = (LendButton)button});
    }
}

static void presence(App* app) {
    give(app, (ReaderEvent){.kind = ReaderEventPresence, .present = furi_hal_sd_is_present()});
}

void glue_signals(App* app, uint32_t flags) {
    usb_signals(app, flags);
    buttons(app, flags);
    // Every GLUE_TICK_MS: the card's pin, USB power and the clock (reader.h).
    uint32_t now = furi_get_tick();
    if(now - app->polled >= GLUE_TICK_MS) {
        app->polled = now;
        presence(app);
        give(app, (ReaderEvent){.kind = ReaderEventCable, .plugged = furi_hal_power_get_usb_voltage() > GLUE_VBUS_VOLTS});
        give(app, (ReaderEvent){.kind = ReaderEventTick});
    }
    // Last, once any halt is cleared: the Bulk-Out packet, with the card's
    // pin polled right before it (reader.h).
    uint32_t size;
    while(!app->exit && glue_usb_read(app, &size)) {
        presence(app);
        give(app, (ReaderEvent){.kind = ReaderEventReceived, .size = size});
    }
}

void glue_start(App* app) {
    gui_add_view_port(app->gui, app->view_port, GuiLayerFullscreen);
    app->polled = furi_get_tick();
    ReaderActions actions = reader_start(&app->reader, app->argument, (uint8_t*)app->buffer, GLUE_LOG(app), GLUE_LOG_SIZE, app->polled);
    carry_out(app, &actions);
    drain(app);
}

void glue_stop(App* app) {
    glue_usb_finish(app);
    // No key may raise a flag on this thread once it ends.
    view_port_enabled_set(app->view_port, false);
    gui_remove_view_port(app->gui, app->view_port);
}

int32_t glue_worker(void* context) {
    App* app = context;
    glue_start(app);
    while(!app->exit) {
        uint32_t flags = furi_thread_flags_wait(GLUE_FLAGS, FuriFlagWaitAny, GLUE_TICK_MS);
        // An error other than the timeout ends the worker, through the same
        // way out as an exit (brief, part 2: the crash path).
        if(flags == (uint32_t)FuriFlagErrorTimeout) flags = 0;
        if(flags & FuriFlagError) break;
        glue_signals(app, flags);
    }
    glue_stop(app);
    return 0;
}
