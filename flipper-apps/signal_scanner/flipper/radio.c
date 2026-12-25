#include "radio.h"

#include <furi_hal.h>
#include <lib/subghz/devices/cc1101_configs.h>
#include <stdlib.h>
#include <string.h>

// The receiver's registers that our settings change, and their new values.
#define MCSM0        0x18
#define NO_AUTOCAL   0x08 // the tuning calibrates already
#define MDMCFG4      0x10
#define FM_FAST_RATE 0x69 // 4 times the data rate: steps of 6.5 us, not of 26

struct Radio {
    FuriThread* thread;
    FuriMessageQueue* finished;
    FuriMessageQueue* empty; // takes that wait to be filled
    volatile bool leave;
    Listen listen;
    Take* take; // in the making, or NULL
    uint32_t stopped, lost, tune; // for the report
    Take takes[RADIO_TAKES];
};

// load loads the firmware's setting for AM or for FM, with our changes.
static void load(bool fm) {
    const uint8_t* original = fm ? subghz_device_cc1101_preset_2fsk_dev47_6khz_async_regs :
                                   subghz_device_cc1101_preset_ook_650khz_async_regs;
    // Pairs of a register and its value, up to a pair of zeros. The last 8
    // bytes are for sending, which this app never does.
    uint8_t setting[64];
    size_t i = 0;
    for(; original[i]; i += 2) {
        setting[i] = original[i];
        setting[i + 1] = original[i + 1];
        if(original[i] == MCSM0) setting[i + 1] = NO_AUTOCAL;
        if(fm && original[i] == MDMCFG4) setting[i + 1] = FM_FAST_RATE;
    }
    for(size_t end = i + 10; i < end; i++) setting[i] = original[i];
    furi_hal_subghz_load_custom_preset(setting);
}

static void tune(Radio* radio) {
    uint32_t start = furi_hal_cortex_timer_get(0).start;
    furi_hal_subghz_idle();
    furi_hal_subghz_set_frequency_and_path(listen_bands[radio->listen.band]);
    furi_hal_subghz_rx();
    uint32_t cycles = furi_hal_cortex_timer_get(0).start - start;
    uint32_t us = cycles / furi_hal_cortex_instructions_per_microsecond();
    if(us > radio->tune) radio->tune = us;
}

// The receiver's interrupt.
static void captured(bool level, uint32_t duration, void* context) {
    recording_add(context, level, duration);
}

static void record(Radio* radio) {
    recording_start(&radio->take->recording);
    furi_hal_subghz_start_async_rx(captured, &radio->take->recording);
}

static void finish(Radio* radio) {
    const ListenStop* stop = &radio->listen.stop;
    radio->stopped += furi_get_tick() - stop->since;
    if(radio->take == NULL) {
        radio->lost++;
        return;
    }
    furi_hal_subghz_stop_async_rx();
    if(stop->fm) load(false);
    radio->take->stop = *stop;
    furi_message_queue_put(radio->finished, &radio->take, 0);
    radio->take = NULL;
}

static void act(Radio* radio, ListenStep step) {
    switch(step) {
    case ListenTune:
        tune(radio);
        break;
    case ListenRecord:
        // Without a free take, the radio learns nothing about the signal, and goes
        // on after a while.
        if(furi_message_queue_get(radio->empty, &radio->take, 0) == FuriStatusOk) record(radio);
        break;
    case ListenRecordFm: // only the data of a recording can say so
    case ListenRecordAm:
        furi_hal_subghz_stop_async_rx();
        load(step == ListenRecordFm);
        tune(radio);
        record(radio);
        break;
    case ListenEnd:
        finish(radio);
        tune(radio);
        break;
    default: // ListenStay
        break;
    }
}

// rest waits as listen.h says: whole ms end with a tick.
static void rest(uint32_t us) {
    if(us >= 1000) furi_delay_tick(us / 1000);
    furi_delay_us(us % 1000);
}

static int32_t run(void* context) {
    Radio* radio = context;
    load(false);
    listen_start(&radio->listen);
    ListenStep step = ListenTune;
    while(!radio->leave) {
        act(radio, step);
        rest(radio->listen.pause);
        ListenReading reading = {.strength = (int)furi_hal_subghz_get_rssi()};
        if(radio->take) {
            reading.on = furi_hal_gpio_read(furi_hal_subghz_get_data_gpio());
            reading.even = radio->take->recording.even;
            reading.full = recording_full(&radio->take->recording);
        }
        step = listen_next(&radio->listen, furi_get_tick(), &reading);
        if(radio->take) radio->take->recording.quiet = radio->listen.quiet;
    }
    if(radio->take) finish(radio);
    furi_hal_subghz_idle();
    furi_hal_subghz_sleep();
    return 0;
}

Radio* radio_start(FuriMessageQueue* finished) {
    // Cleared where it is: a copy of it doesn't fit on this thread's stack.
    Radio* radio = malloc(sizeof(Radio));
    memset(radio, 0, sizeof(Radio));
    radio->finished = finished;
    radio->empty = furi_message_queue_alloc(RADIO_TAKES, sizeof(Take*));
    for(uint32_t i = 0; i < RADIO_TAKES; i++) radio_reuse(radio, &radio->takes[i]);
    // The charger disturbs the receiver. The firmware's Sub-GHz app also stops
    // it. A Flipper on USB still runs on USB's power.
    furi_hal_power_suppress_charge_enter();
    furi_hal_power_insomnia_enter();
    radio->thread = furi_thread_alloc_ex("SignalRadio", 2048, run, radio);
    furi_thread_set_priority(radio->thread, FuriThreadPriorityHigh);
    furi_thread_start(radio->thread);
    return radio;
}

void radio_reuse(Radio* radio, Take* take) {
    furi_message_queue_put(radio->empty, &take, 0);
}

void radio_count(const Radio* radio, Report* report) {
    // So that the numbers belong together.
    FURI_CRITICAL_ENTER();
    report->rounds = radio->listen.rounds;
    report->stopped = radio->stopped;
    report->lost = radio->lost;
    report->tune = radio->tune;
    for(uint8_t band = 0; band < LISTEN_BANDS; band++) {
        report->floors[band] = (int8_t)listen_floor(&radio->listen, band);
    }
    FURI_CRITICAL_EXIT();
}

void radio_stop(Radio* radio) {
    radio->leave = true;
    furi_thread_join(radio->thread);
    furi_thread_free(radio->thread);
    furi_hal_power_insomnia_exit();
    furi_hal_power_suppress_charge_exit();
}

void radio_free(Radio* radio) {
    furi_message_queue_free(radio->empty);
    free(radio);
}
