// Tests of the glue's USB part (flipper/usb.c) against the fakes of the SDK
// (decision D10): the interface's callbacks, which only raise flags, and the
// worker's endpoint and mode calls.

#include <string.h>

#include "check.h"
#include "fake_sdk/fake.h"
#include "glue_world.h"

// Setup packets (USB 2.0 9.3; BOT 3).
static const uint8_t get_max_lun[8] = {0xA1, 0xFE, 0, 0, 0, 0, 1, 0};
static const uint8_t bot_reset[8] = {0x21, 0xFF, 0, 0, 0, 0, 0, 0};
static const uint8_t clear_halt_in[8] = {0x02, 0x01, 0, 0, 0x81, 0, 0, 0};
static const uint8_t clear_halt_out[8] = {0x02, 0x01, 0, 0, 0x02, 0, 0, 0};
static const uint8_t get_device_descriptor[8] = {0x80, 0x06, 0, 1, 0, 0, 18, 0};

// The control callback answers the reader's requests itself and leaves the
// rest to the library and the HAL (brief, part 2; notes B6, A6).
TEST(glue_answers_each_setup_packet_as_the_reader_sorts_it) {
    world_usb_ours();
    uint8_t data[64];
    uint16_t size;

    test_row("Get Max LUN: one byte, 0, though the library offered 120");
    CHECK_EQ(host_control(get_max_lun, data, &size), usbd_ack);
    CHECK_EQ(size, 1);
    CHECK_EQ(data[0], 0);
    CHECK_EQ(fake.flags, 0);

    test_row("Bulk-Only Mass Storage Reset: acked at once, and the worker's flag");
    CHECK_EQ(host_control(bot_reset, data, &size), usbd_ack);
    CHECK_EQ(fake.flags, GlueFlagReset);
    fake.flags = 0;

    test_row("Clear Feature HALT of Bulk-In and Bulk-Out, no reset recovery waiting: acked, the halt off in the request, the flags");
    size_t mark = fake.log_length;
    CHECK_EQ(host_control(clear_halt_in, data, &size), usbd_ack);
    CHECK_EQ(fake.flags, GlueFlagClearIn);
    fake.flags = 0;
    CHECK_EQ(host_control(clear_halt_out, data, &size), usbd_ack);
    CHECK_EQ(fake.flags, GlueFlagClearOut);
    CHECK_TEXT(fake_log_since(mark), "ep_unstall:81 ep_unstall:02 ");
    fake.flags = 0;

    test_row("Get Max LUN with another length: stalled");
    const uint8_t bad_lun[8] = {0xA1, 0xFE, 0, 0, 0, 0, 2, 0};
    CHECK_EQ(host_control(bad_lun, data, &size), usbd_fail);

    test_row("Get Descriptor: the library's, so the HAL and its watchdog see it");
    mark = fake.log_length;
    CHECK_EQ(host_control(get_device_descriptor, data, &size), usbd_ack);
    CHECK(strstr(fake_log_since(mark), "descriptor") != NULL);

    test_row("Clear Feature HALT of another endpoint: the library's");
    const uint8_t clear_other[8] = {0x02, 0x01, 0, 0, 0x83, 0, 0, 0};
    mark = fake.log_length;
    CHECK_EQ(host_control(clear_other, data, &size), usbd_ack);
    CHECK(strstr(fake_log_since(mark), "ep_unstall:83") != NULL);

    test_row("a vendor request: the library's, which stalls it");
    const uint8_t vendor[8] = {0xC0, 0x01, 0, 0, 0, 0, 4, 0};
    CHECK_EQ(host_control(vendor, data, &size), usbd_fail);
    CHECK_EQ(fake.flags, 0);
    CHECK_EQ(fake.violations, 0);
}

static void no_callback(usbd_device* dev, uint8_t event, uint8_t ep) {
    (void)dev;
    (void)event;
    (void)ep;
}

// Init registers what the mode uses and clears what another mode may have
// left; the configuration frees the endpoints before it configures them, so
// that a second one leaks no buffer memory; deinit clears every callback
// (notes A2, B2, B3, B7).
TEST(glue_configures_its_endpoints_as_the_host_sets_the_configuration) {
    world_reset();
    for(int i = 1; i < 8; i++) fake.dev.endpoint[i] = no_callback;
    fake.dev.events[usbd_evt_sof] = fake.dev.events[usbd_evt_error] = no_callback;
    furi_hal_usb_set_config(&glue_usb, &world_app);
    CHECK(fake.pull_up);
    CHECK(fake.dev.control_callback != NULL);
    CHECK(fake.dev.config_callback != NULL);
    CHECK(fake.dev.endpoint[1] != NULL && fake.dev.endpoint[1] != no_callback);
    CHECK(fake.dev.endpoint[2] == fake.dev.endpoint[1]);
    for(int i = 3; i < 8; i++) CHECK(fake.dev.endpoint[i] == NULL);
    CHECK(fake.dev.events[usbd_evt_sof] == NULL);
    CHECK(fake.dev.events[usbd_evt_error] == NULL);
    uint8_t data[64];
    uint16_t size;
    const uint8_t get_interface[8] = {0x81, 0x0A, 0, 0, 0, 0, 1, 0};

    test_row("before a configuration, Get Interface is the library's, which stalls it");
    CHECK_EQ(host_control(get_interface, data, &size), usbd_fail);

    test_row("configuration 1: both endpoints freed, then configured; the worker told");
    host_bus_reset();
    size_t mark = fake.log_length;
    CHECK_EQ(host_configure(1), usbd_ack);
    CHECK_TEXT(fake_log_since(mark), "ep_deconfig:81 ep_deconfig:02 ep_config:81 ep_config:02 ");
    CHECK_EQ(fake.in[1].state, FakeEpNak);
    CHECK_EQ(fake.out[2].state, FakeEpValid);
    CHECK_EQ(fake.flags, GlueFlagConfigured);
    fake.flags = 0;
    CHECK_EQ(host_control(get_interface, data, &size), usbd_ack);
    CHECK_EQ(size, 1);
    CHECK_EQ(data[0], 0);

    test_row("configuration 1 again: no endpoint configured on top");
    CHECK_EQ(host_configure(1), usbd_ack);
    CHECK_EQ(fake.flags, GlueFlagConfigured);
    fake.flags = 0;

    test_row("configuration 2: stalled, and nothing changes");
    CHECK_EQ(host_configure(2), usbd_fail);
    CHECK_EQ(fake.flags, 0);
    CHECK_EQ(fake.in[1].state, FakeEpNak);

    test_row("configuration 0: both freed, a bus reset for the worker");
    CHECK_EQ(host_configure(0), usbd_ack);
    CHECK_EQ(fake.in[1].state, FakeEpDisabled);
    CHECK_EQ(fake.out[2].state, FakeEpDisabled);
    CHECK_EQ(fake.flags, GlueFlagBusReset);
    fake.flags = 0;
    CHECK_EQ(host_control(get_interface, data, &size), usbd_fail);

    test_row("no buffer memory for an endpoint: stalled, both freed");
    static const uint8_t failing[] = {0x81, 0x02};
    for(size_t i = 0; i < sizeof failing; i++) {
        fake.ep_config_fails = failing[i];
        CHECK_EQ(host_configure(1), usbd_fail);
        CHECK_EQ(fake.in[1].state, FakeEpDisabled);
        CHECK_EQ(fake.out[2].state, FakeEpDisabled);
        CHECK_EQ(fake.flags, 0);
    }
    fake.ep_config_fails = 0;

    test_row("deinit, as another mode takes over: every callback cleared, a bus reset");
    CHECK_EQ(host_configure(1), usbd_ack);
    fake.flags = 0;
    furi_hal_usb_set_config(&fake.console, NULL);
    CHECK(fake.dev.control_callback == NULL);
    CHECK(fake.dev.config_callback == NULL);
    CHECK(fake.dev.endpoint[1] == NULL);
    CHECK(fake.dev.endpoint[2] == NULL);
    CHECK_EQ(fake.flags, GlueFlagBusReset);
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

// The state callback and the endpoint callback only raise the worker's
// flags, each with at most a word: no call of the SDK but the flag's (brief,
// part 2; notes A8).
TEST(glue_callbacks_only_raise_flags_with_a_word_each) {
    world_usb_ours();
    furi_hal_usb_set_state_callback(glue_usb_state, &world_app);
    // At plug-in, a wakeup usually comes first, then the reset (notes,
    // answer 6).
    host_wakeup();
    host_bus_reset();
    CHECK_EQ(host_configure(1), usbd_ack);
    fake.flags = 0;
    uint32_t session = world_app.session;
    CHECK(GLUE_LIVE(session));
    size_t mark = fake.log_length;

    test_row("a Bulk-Out packet: marked waiting");
    const uint8_t packet[31] = {0x55, 0x53, 0x42, 0x43};
    CHECK(host_send(0x02, packet, sizeof packet));
    CHECK_EQ(fake.flags, GlueFlagReceived);
    CHECK_EQ(world_app.rx_session, session);
    fake.flags = 0;

    test_row("a Bulk-In packet sent: counted");
    {
        FURI_CRITICAL_ENTER();
        CHECK_EQ(usbd_ep_write(&fake.dev, 0x81, packet, 13), 13);
        FURI_CRITICAL_EXIT();
    }
    mark = fake.log_length;
    uint8_t got[64];
    CHECK_EQ(host_take(0x81, got), 13);
    CHECK_EQ(fake.flags, GlueFlagSent);
    CHECK_EQ(world_app.tx_count, 1);
    fake.flags = 0;

    test_row("suspend and wakeup: whether USB sleeps");
    host_suspend();
    CHECK_EQ(fake.flags, GlueFlagSleep);
    CHECK(world_app.asleep);
    fake.flags = 0;
    host_wakeup();
    CHECK_EQ(fake.flags, GlueFlagSleep);
    CHECK(!world_app.asleep);
    fake.flags = 0;

    test_row("a suspend while the HAL counts USB suspended, a wakeup while it counts it awake: each heard, as the HAL tells the state callback always");
    host_suspend();
    fake.flags = 0;
    host_suspend();
    CHECK_EQ(fake.flags, GlueFlagSleep);
    CHECK(world_app.asleep);
    host_wakeup();
    fake.flags = 0;
    host_wakeup();
    CHECK_EQ(fake.flags, GlueFlagSleep);
    CHECK(!world_app.asleep);
    fake.flags = 0;

    test_row("a descriptor request: nothing for the worker");
    uint8_t data[64];
    uint16_t size;
    const uint8_t get_device_descriptor[8] = {0x80, 0x06, 0, 1, 0, 0, 18, 0};
    CHECK_EQ(host_control(get_device_descriptor, data, &size), usbd_ack);
    CHECK_EQ(fake.flags, 0);

    test_row("a bus reset: the endpoints gone, a new session");
    host_bus_reset();
    CHECK_EQ(fake.flags, GlueFlagBusReset);
    CHECK(!GLUE_LIVE(world_app.session));
    CHECK(world_app.session != session);
    CHECK(world_app.rx_session != world_app.session);
    CHECK_TEXT(fake_log_since(mark), "descriptor ");
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

// world_plugged_in: the app's mode with its state callback, enumerated by
// the host, and the session given to the reader, as the worker does.
static void world_plugged_in(void) {
    world_usb_ours();
    furi_hal_usb_set_state_callback(glue_usb_state, &world_app);
    host_wakeup();
    host_bus_reset();
    host_configure(1);
    glue_usb_session(&world_app);
    fake.flags = 0;
}

// The worker's endpoint calls (notes B4, B5, B8): a packet read only once
// its callback marked it, written only up to 64 bytes, and none at all for
// a session that the worker hasn't given to the reader (reader.h).
TEST(glue_moves_packets_only_in_the_session_that_the_worker_gave) {
    world_plugged_in();
    uint8_t data[64] = {0};
    uint8_t cbw[64];
    for(int i = 0; i < 64; i++) cbw[i] = (uint8_t)(0x40 + i);
    uint32_t size = 0;

    test_row("Receive: no read before the packet's callback");
    size_t mark = fake.log_length;
    glue_usb_receive(&world_app, data, 64);
    CHECK(!glue_usb_read(&world_app, &size));
    CHECK_TEXT(fake_log_since(mark), "");

    test_row("the packet: read, its length, and nothing more");
    CHECK(host_send(0x02, cbw, 31));
    CHECK(glue_usb_read(&world_app, &size));
    CHECK_EQ(size, 31);
    CHECK_BYTES(data, cbw, 31);
    CHECK(!glue_usb_read(&world_app, &size));
    CHECK_TEXT(fake_log_since(mark), "ep_read:02 ");

    test_row("a packet longer than asked: its whole length, only the bytes asked for");
    memset(data, 0, sizeof data);
    glue_usb_receive(&world_app, data, 13);
    CHECK(host_send(0x02, cbw, 64));
    CHECK(glue_usb_read(&world_app, &size));
    CHECK_EQ(size, 64);
    CHECK_BYTES(data, cbw, 13);
    CHECK_EQ(data[13], 0);

    test_row("Send: one packet, then its callback");
    CHECK(glue_usb_send(&world_app, cbw, 13));
    CHECK(!glue_usb_sent(&world_app));
    uint8_t got[64];
    CHECK_EQ(host_take(0x81, got), 13);
    CHECK_BYTES(got, cbw, 13);
    CHECK(glue_usb_sent(&world_app));
    CHECK(!glue_usb_sent(&world_app));

    test_row("a packet of 65 bytes: refused, no write");
    mark = fake.log_length;
    CHECK(!glue_usb_send(&world_app, cbw, 65));
    CHECK_TEXT(fake_log_since(mark), "");

    test_row("a packet while the last is queued: refused by the endpoint");
    CHECK(glue_usb_send(&world_app, cbw, 64));
    CHECK(!glue_usb_send(&world_app, cbw, 64));

    test_row("Stall: the queued packet never goes; the unstall resets the toggle");
    glue_usb_stall(&world_app, 0x81);
    CHECK_EQ(fake.in[1].state, FakeEpStall);
    CHECK_EQ(host_take(0x81, got), -1);
    glue_usb_unstall(&world_app, 0x81);
    CHECK_EQ(fake.in[1].state, FakeEpNak);
    CHECK_EQ(fake.in[1].toggle_resets, 1);
    CHECK(!glue_usb_sent(&world_app));

    test_row("an unread Bulk-Out packet is gone with a stall: no read of a halted endpoint");
    glue_usb_receive(&world_app, data, 64);
    CHECK(host_send(0x02, cbw, 31));
    glue_usb_stall(&world_app, 0x02);
    mark = fake.log_length;
    CHECK(!glue_usb_read(&world_app, &size));
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK(!host_send(0x02, cbw, 31));
    glue_usb_unstall(&world_app, 0x02);
    CHECK(host_send(0x02, cbw, 31));
    glue_usb_stall(&world_app, 0x02);
    glue_usb_unstall(&world_app, 0x02);
    CHECK(!glue_usb_read(&world_app, &size));

    test_row("after a bus reset, until the worker gives the session: nothing touched");
    host_bus_reset();
    host_configure(1);
    mark = fake.log_length;
    CHECK(glue_usb_send(&world_app, cbw, 13));
    glue_usb_receive(&world_app, data, 64);
    CHECK(host_send(0x02, cbw, 31));
    CHECK(!glue_usb_read(&world_app, &size));
    glue_usb_stall(&world_app, 0x81);
    glue_usb_unstall(&world_app, 0x02);
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK_EQ(fake.in[1].state, FakeEpNak);

    test_row("once given: the packet that waited is read");
    glue_usb_session(&world_app);
    glue_usb_receive(&world_app, data, 64);
    CHECK(glue_usb_read(&world_app, &size));
    CHECK_EQ(size, 31);

    test_row("after deinit: nothing touched");
    furi_hal_usb_set_config(&fake.console, NULL);
    mark = fake.log_length;
    CHECK(glue_usb_send(&world_app, cbw, 13));
    glue_usb_stall(&world_app, 0x02);
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

// A Clear Feature HALT is carried out in its own request (notes Q1): the
// transport's halt for a reset recovery stays until the recovery's Bulk-Only
// reset (BOT 5.3.4, 6.6.1); any other clear takes the halt off and resets
// the toggle at once (USB 2.0 9.4.5), before the host's next packet, and an
// unread Bulk-Out packet goes with it (notes B5).
TEST(glue_takes_a_halt_off_in_its_request_unless_a_recovery_waits_for_its_reset) {
    world_plugged_in();
    uint8_t data[8];
    uint16_t size;
    const uint8_t cbw[31] = {0x55, 0x53, 0x42, 0x43};

    test_row("the transport's halt: a clear before the Bulk-Only reset keeps it, and the worker hears of it");
    glue_usb_stall(&world_app, 0x81);
    glue_usb_stall(&world_app, 0x02);
    size_t mark = fake.log_length;
    CHECK_EQ(host_control(clear_halt_in, data, &size), usbd_ack);
    CHECK_EQ(host_control(clear_halt_out, data, &size), usbd_ack);
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK_EQ(fake.in[1].state, FakeEpStall);
    CHECK_EQ(fake.out[2].state, FakeEpStall);
    CHECK_EQ(fake.flags, GlueFlagClearIn | GlueFlagClearOut);
    fake.flags = 0;

    test_row("after the Bulk-Only reset: each clear takes the halt off and resets the toggle at once");
    CHECK_EQ(host_control(bot_reset, data, &size), usbd_ack);
    CHECK_EQ(host_control(clear_halt_in, data, &size), usbd_ack);
    CHECK_EQ(fake.in[1].state, FakeEpNak);
    CHECK_EQ(fake.in[1].toggle_resets, 1);
    CHECK_EQ(host_control(clear_halt_out, data, &size), usbd_ack);
    CHECK_EQ(fake.out[2].state, FakeEpValid);
    CHECK_EQ(fake.out[2].toggle_resets, 1);
    CHECK_TEXT(fake_log_since(mark), "ep_unstall:81 ep_unstall:02 ");
    CHECK_EQ(fake.flags, GlueFlagReset | GlueFlagClearIn | GlueFlagClearOut);
    fake.flags = 0;

    test_row("the host's next CBW meets no halt");
    CHECK(host_send(0x02, cbw, sizeof cbw));
    CHECK_EQ(world_app.rx_session, world_app.session);

    test_row("a clear of Bulk-Out outside a reset recovery: the packet that waited is gone with the halt");
    CHECK_EQ(host_control(clear_halt_out, data, &size), usbd_ack);
    CHECK_EQ(fake.out[2].state, FakeEpValid);
    CHECK(world_app.rx_session != world_app.session);
    CHECK(host_send(0x02, cbw, sizeof cbw));

    CHECK_EQ(fake.violations, 0);

    test_row("a halt of an earlier session: a clear in the new one takes the halt off");
    world_plugged_in();
    glue_usb_stall(&world_app, 0x81);
    glue_usb_stall(&world_app, 0x02);
    host_bus_reset();
    CHECK_EQ(host_configure(1), usbd_ack);
    mark = fake.log_length;
    CHECK_EQ(host_control(clear_halt_in, data, &size), usbd_ack);
    CHECK_EQ(host_control(clear_halt_out, data, &size), usbd_ack);
    CHECK_TEXT(fake_log_since(mark), "ep_unstall:81 ep_unstall:02 ");
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

static void another_bulk_only_reset(void) {
    uint8_t data[8];
    uint16_t size;
    host_control(bot_reset, data, &size);
}

// The worker's step for a Bulk-Only reset clears Bulk-In only if a packet is
// queued there, so that it never reaches the host (reader.h); a halt keeps
// through the reset (BOT 5.3.4), and a halt that the worker didn't make
// leaves the packet for the reset to clear.
TEST(glue_clears_at_a_bulk_only_reset_only_a_packet_still_queued) {
    uint8_t data[64];
    uint16_t size;
    const uint8_t csw[13] = {0x55, 0x53, 0x42, 0x53};

    test_row("a packet armed, then the transport's halt: the reset keeps the halt");
    world_plugged_in();
    CHECK(glue_usb_send(&world_app, csw, sizeof csw));
    glue_usb_stall(&world_app, 0x81);
    glue_usb_stall(&world_app, 0x02);
    CHECK_EQ(host_control(bot_reset, data, &size), usbd_ack);
    size_t mark = fake.log_length;
    glue_usb_reset(&world_app);
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK_EQ(fake.in[1].state, FakeEpStall);
    CHECK_EQ(fake.out[2].state, FakeEpStall);

    test_row("a packet armed, then a Bulk-Only reset: a halt asked before the worker's step is dropped, and the step clears the packet");
    world_plugged_in();
    CHECK(glue_usb_send(&world_app, csw, sizeof csw));
    CHECK_EQ(host_control(bot_reset, data, &size), usbd_ack);
    mark = fake.log_length;
    glue_usb_stall(&world_app, 0x81);
    CHECK_TEXT(fake_log_since(mark), "");
    glue_usb_reset(&world_app);
    CHECK_TEXT(fake_log_since(mark), "ep_unstall:81 ");
    CHECK_EQ(fake.in[1].state, FakeEpNak);
    CHECK_EQ(host_take(0x81, data), -1);

    test_row("another Bulk-Only reset right before the step clears: nothing touched, and the next step clears the packet");
    world_plugged_in();
    CHECK(glue_usb_send(&world_app, csw, sizeof csw));
    CHECK_EQ(host_control(bot_reset, data, &size), usbd_ack);
    fake.on_critical = another_bulk_only_reset;
    mark = fake.log_length;
    glue_usb_reset(&world_app);
    CHECK(fake.on_critical == NULL);
    CHECK_TEXT(fake_log_since(mark), "");
    glue_usb_reset(&world_app);
    CHECK_TEXT(fake_log_since(mark), "ep_unstall:81 ");
    CHECK_EQ(host_take(0x81, data), -1);

    test_row("nothing armed: the reset touches no endpoint");
    world_plugged_in();
    CHECK_EQ(host_control(bot_reset, data, &size), usbd_ack);
    mark = fake.log_length;
    glue_usb_reset(&world_app);
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

// USB's mode, from the worker (notes A3-A6): the state callback only after
// the switch returned, the restore with one more try after an unlock, and
// the descriptors as static bytes (A2).
TEST(glue_switches_usb_to_its_mode_and_back) {
    world_reset();
    size_t mark = fake.log_length;

    test_row("save, unlock, switch, lock: the state callback set after the switch");
    glue_usb_save(&world_app);
    furi_hal_usb_unlock();
    CHECK(glue_usb_switch(&world_app));
    furi_hal_usb_lock();
    CHECK_TEXT(fake_log_since(mark),
               "usb_unlock usb_set_config:app console_deinit connect usb_state_callback usb_lock ");
    CHECK(fake.state_callback == glue_usb_state);
    CHECK_EQ(fake.flags, 0); // the console's suspend during the switch never reaches the app

    test_row("the descriptors: the core's bytes, and its strings");
    CHECK(fake.usb_if == &glue_usb);
    CHECK_BYTES((const uint8_t*)glue_usb.dev_descr, descriptors_device, DESCRIPTORS_DEVICE_SIZE);
    CHECK_BYTES((const uint8_t*)glue_usb.cfg_descr, descriptors_configuration, DESCRIPTORS_CONFIGURATION_SIZE);
    uint8_t text[64];
    size_t size = descriptors_string(text, sizeof text, DESCRIPTORS_MANUFACTURER);
    CHECK_BYTES((const uint8_t*)glue_usb.str_manuf_descr, text, size);
    size = descriptors_string(text, sizeof text, DESCRIPTORS_PRODUCT);
    CHECK_BYTES((const uint8_t*)glue_usb.str_prod_descr, text, size);
    size = descriptors_string(text, sizeof text, DESCRIPTORS_SERIAL);
    CHECK_BYTES((const uint8_t*)glue_usb.str_serial_descr, text, size);

    test_row("check: ours and locked, ours unlocked, another's");
    CHECK_EQ(glue_usb_check(&world_app), LendUsbOurs);
    furi_hal_usb_unlock();
    CHECK_EQ(glue_usb_check(&world_app), LendUsbUnlocked);
    furi_hal_usb_lock();

    test_row("a second save while the mode is ours keeps the console's");
    glue_usb_save(&world_app);

    test_row("restore: the state callback cleared first, the console back");
    furi_hal_usb_unlock();
    mark = fake.log_length;
    glue_usb_restore(&world_app);
    CHECK_TEXT(fake_log_since(mark), "usb_state_callback:none usb_set_config:console ep_deconfig:81 ep_deconfig:02 console_init ");
    CHECK(fake.usb_if == &fake.console);
    CHECK_EQ(glue_usb_check(&world_app), LendUsbOther);

    test_row("a refused switch: false, and no state callback");
    furi_hal_usb_lock();
    mark = fake.log_length;
    CHECK(!glue_usb_switch(&world_app));
    CHECK_TEXT(fake_log_since(mark), "usb_set_config:app ");
    CHECK(fake.state_callback == NULL);
    furi_hal_usb_unlock();

    test_row("a refused restore: unlocked, and once more");
    CHECK(glue_usb_switch(&world_app));
    fake.set_config_refused = true;
    mark = fake.log_length;
    glue_usb_restore(&world_app);
    CHECK_TEXT(fake_log_since(mark),
               "usb_state_callback:none usb_set_config:console usb_unlock usb_set_config:console ep_deconfig:81 "
               "ep_deconfig:02 console_init ");
    CHECK(fake.usb_if == &fake.console);

    test_row("the way out with USB the app's: as a restore after an unlock");
    CHECK(glue_usb_switch(&world_app));
    furi_hal_usb_lock();
    mark = fake.log_length;
    glue_usb_finish(&world_app);
    CHECK_TEXT(fake_log_since(mark),
               "usb_state_callback:none usb_unlock usb_set_config:console ep_deconfig:81 ep_deconfig:02 "
               "console_init ");
    CHECK(fake.usb_if == &fake.console && !fake.usb_locked);

    test_row("a restore with USB already the saved mode: the call alone, as the HAL changes nothing for the mode that runs");
    mark = fake.log_length;
    uint32_t now = fake.now;
    glue_usb_restore(&world_app);
    CHECK_TEXT(fake_log_since(mark), "usb_set_config:console ");
    CHECK_EQ(fake.now, now);
    CHECK(fake.usb_if == &fake.console);

    test_row("the way out with USB another's: nothing");
    mark = fake.log_length;
    glue_usb_finish(&world_app);
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}
