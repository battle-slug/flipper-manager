// Tests of the glue's worker (flipper/worker.c) against the fakes of the SDK
// (decision D10): the order in which it gives USB's signals, the polls, the
// buttons and the queue of answers (reader.h; brief, part 2).

#include <string.h>

#include "check.h"
#include "fake_sdk/fake.h"
#include "glue_world.h"

static const uint8_t test_unit_ready[] = {0x00, 0, 0, 0, 0, 0};
static const uint8_t inquiry[] = {0x12, 0, 0, 0, 36, 0};
static const uint8_t bulk_only_reset[8] = {0x21, 0xFF, 0, 0, 0, 0, 0, 0};
static const uint8_t clear_halt_in[8] = {0x02, 0x01, 0, 0, 0x81, 0, 0, 0};
static const uint8_t clear_halt_out[8] = {0x02, 0x01, 0, 0, 0x02, 0, 0, 0};

static void control(const uint8_t setup[8]) {
    uint8_t data[8];
    uint16_t size = 0;
    host_control(setup, data, &size);
}

// served says whether the Mac's next TEST UNIT READY passes.
static bool served(void) {
    MacCommand* command = mac_add(test_unit_ready, sizeof test_unit_ready, 0);
    world_serve();
    return command->done && MAC_STATUS(command) == 0;
}

// reader.h: a bus reset or deinit first, then a configuration that holds.
TEST(glue_gives_a_bus_reset_before_a_configuration_that_holds) {
    world_lend("lend");
    CHECK(served());

    test_row("a bus reset and a configuration in one wake: the transport waits for a command");
    host_bus_reset();
    host_configure(1);
    world_run(1);
    CHECK(world_app.rx_armed);
    CHECK(served());

    test_row("a configuration undone by a bus reset before the wake: none");
    host_configure(1);
    host_bus_reset();
    world_run(1);
    CHECK(!world_app.rx_armed);
    host_configure(1);
    world_run(1);
    CHECK(world_app.rx_armed);
    CHECK(served());
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

// reader.h: a Bulk-Only reset drops the Bulk-In packet that is armed but not
// yet sent, so that the Mac never takes it after the reset.
TEST(glue_drops_the_waiting_bulk_in_packet_at_a_bulk_only_reset) {
    world_lend("lend");
    MacCommand* command = mac_add(inquiry, sizeof inquiry, 36);
    host_send(0x02, command->cbw, sizeof command->cbw);
    world_run(1);
    CHECK_EQ(fake.in[1].size, 36);
    size_t mark = fake.log_length;
    control(bulk_only_reset);
    world_run(1);
    CHECK_TEXT(fake_log_since(mark), "ep_unstall:81 ");
    CHECK_EQ(fake.in[1].size, 0);
    mac.current = mac.count; // the Mac gave that command up
    CHECK(served());

    test_row("a reset with no packet armed leaves the endpoint");
    mark = fake.log_length;
    control(bulk_only_reset);
    world_run(1);
    CHECK_TEXT(fake_log_since(mark), "");
    CHECK(served());
    CHECK_EQ(fake.violations, 0);
}

// reader.h, ReaderSetupClearHaltIn: the endpoint stays halted only if the
// transport halts it again, as it does before the reset of a reset recovery
// (BOT 5.3.4).
TEST(glue_clears_a_halt_unless_the_transport_halts_again) {
    world_lend("lend");
    MacCommand* bad = mac_add(test_unit_ready, sizeof test_unit_ready, 0);
    bad->cbw[3] = 'X'; // not a CBW: the transport halts both endpoints
    host_send(0x02, bad->cbw, sizeof bad->cbw);
    world_run(1);
    CHECK(fake.in[1].state == FakeEpStall && fake.out[2].state == FakeEpStall);
    mac.current = mac.count;

    test_row("a clear before the reset: halted again, never cleared");
    size_t mark = fake.log_length;
    control(clear_halt_in);
    world_run(1);
    CHECK_TEXT(fake_log_since(mark), "ep_stall:81 ");
    CHECK(fake.in[1].state == FakeEpStall);

    test_row("after the reset: each endpoint cleared, then the next command");
    control(bulk_only_reset);
    world_run(1);
    mark = fake.log_length;
    control(clear_halt_in);
    control(clear_halt_out);
    world_run(1);
    CHECK_TEXT(fake_log_since(mark), "ep_unstall:81 ep_unstall:02 ");
    CHECK(served());
    CHECK_EQ(fake.violations, 0);
}

// sent_now is a Mac's command whose CBW the Bulk-Out endpoint took now, as the
// host sends it at once; the world's Mac then takes its data and status.
static MacCommand* sent_now(void) {
    MacCommand* command = mac_add(test_unit_ready, sizeof test_unit_ready, 0);
    command->sent = host_send(0x02, command->cbw, sizeof command->cbw);
    return command;
}

// The host's reset recovery (BOT 5.3.4) can come while the worker is busy
// with a card call: the Bulk-Only reset, both Clear Feature HALTs and the
// CBW that the host sends right after them may all come before the worker's
// next wake, or the worker may be late for the last clear only. The halts
// come off in their requests, so the endpoint takes that CBW, and it is the
// next command, answered.
TEST(glue_answers_the_cbw_that_follows_a_reset_recovery) {
    test_row("after a command: the recovery and the CBW, all before one wake");
    world_lend("lend");
    CHECK(served());
    control(bulk_only_reset);
    control(clear_halt_in);
    control(clear_halt_out);
    MacCommand* command = sent_now();
    CHECK(command->sent);
    world_serve();
    CHECK(command->done && MAC_STATUS(command) == 0);
    CHECK(served());

    test_row("after a command: the worker one wake late for the clear of Bulk-Out only");
    world_lend("lend");
    CHECK(served());
    control(bulk_only_reset);
    world_run(1);
    control(clear_halt_in);
    world_run(1);
    control(clear_halt_out);
    command = sent_now();
    CHECK(command->sent);
    world_serve();
    CHECK(command->done && MAC_STATUS(command) == 0);

    test_row("after an invalid CBW: the recovery, before the worker's wake, leaves no halt for the CBW");
    world_lend("lend");
    MacCommand* bad = mac_add(test_unit_ready, sizeof test_unit_ready, 0);
    bad->cbw[3] = 'X';
    host_send(0x02, bad->cbw, sizeof bad->cbw);
    world_run(1);
    CHECK(fake.in[1].state == FakeEpStall && fake.out[2].state == FakeEpStall);
    mac.current = mac.count;
    control(bulk_only_reset);
    control(clear_halt_in);
    control(clear_halt_out);
    CHECK(fake.in[1].state != FakeEpStall);
    CHECK(fake.out[2].state != FakeEpStall);
    command = sent_now();
    CHECK(command->sent);
    world_serve();
    CHECK(command->done && MAC_STATUS(command) == 0);
    CHECK_EQ(fake.violations, 0);
}

// The host's reset recovery, in the USB interrupt while the worker is busy:
// the Bulk-Only reset, both Clear Feature HALTs, and the CBW of the command
// that the host sends next (BOT 5.3.4). The command that was under way is
// given up.
static MacCommand* after_recovery;

static void recovery_now(void) {
    control(bulk_only_reset);
    control(clear_halt_in);
    control(clear_halt_out);
}

static void recovery_then_cbw(void) {
    mac.current = mac.count;
    recovery_now();
    after_recovery = sent_now();
}

// answered says whether a command got its own CSW, passed.
static bool answered(const MacCommand* command) {
    return command && command->done && memcmp(command->csw, "USBS", 4) == 0 &&
           memcmp(command->csw + 4, command->cbw + 4, 4) == 0 && MAC_STATUS(command) == 0;
}

// From a Bulk-Only reset in the interrupt until the worker gives it to the
// reader, the worker touches no endpoint (reader.h): a halt, a packet or a
// read that the transport asked for before the reset belongs to the command
// that the reset ended, and would halt, answer or eat the host's next one.
TEST(glue_touches_no_endpoint_from_a_bulk_only_reset_until_the_reader_has_it) {
    static const uint8_t read_10[] = {0x28, 0, 0, 0, 0, 0, 0, 0, 1, 0};
    static const uint8_t write_10[] = {0x2A, 0, 0, 0, 0, 0, 0, 0, 9, 0};

    test_row("a halt again for a clear before the reset, with the reset and its clears right before it: dropped");
    world_lend("lend");
    MacCommand* bad = mac_add(test_unit_ready, sizeof test_unit_ready, 0);
    bad->cbw[3] = 'X';
    host_send(0x02, bad->cbw, sizeof bad->cbw);
    world_run(1);
    mac.current = mac.count;
    control(clear_halt_in);
    fake.on_critical = recovery_now;
    world_run(1);
    CHECK(fake.on_critical == NULL);
    CHECK(fake.in[1].state != FakeEpStall);
    CHECK(fake.out[2].state != FakeEpStall);
    CHECK(served());
    CHECK_EQ(fake.violations, 0);

    test_row("a READ's data, after a recovery during its card call: not sent, and the next command gets its own CSW");
    world_lend("lend");
    CHECK(served());
    mac_add(read_10, sizeof read_10, 512);
    after_recovery = NULL;
    fake.on_card = recovery_then_cbw;
    world_serve();
    CHECK(fake.on_card == NULL);
    CHECK(answered(after_recovery));
    CHECK(served());
    CHECK_EQ(fake.violations, 0);

    test_row("a WRITE's next packet, after a recovery during its card call: the CBW that came is not read as data");
    world_lend("lend");
    CHECK(served());
    mac_add_out(write_10, sizeof write_10, 9 * 512);
    after_recovery = NULL;
    fake.on_card = recovery_then_cbw;
    world_serve();
    CHECK(fake.on_card == NULL);
    CHECK(answered(after_recovery));
    CHECK(served());
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}

// A Clear Feature HALT of one session, still a flag when the bus reset and
// the next configuration come, must not touch the new session's endpoint:
// the first CBW of the new session, taken before the worker's wake, is
// answered.
TEST(glue_keeps_the_new_sessions_cbw_after_a_clear_of_the_old_session) {
    world_lend("lend");
    CHECK(served());
    control(clear_halt_out);
    host_bus_reset();
    host_configure(1);
    MacCommand* command = sent_now();
    CHECK(command->sent);
    world_serve();
    CHECK(command->done && MAC_STATUS(command) == 0);
    CHECK_EQ(fake.violations, 0);
}

// USB's sleep and wake, from the state callback (reader.h).
TEST(glue_gives_usb_sleep_and_wake) {
    world_lend("lend");
    host_suspend();
    world_run(1);
    CHECK(strstr(world_text(), "Computer asleep") != NULL);
    host_wakeup();
    world_run(1);
    CHECK(strstr(world_text(), "Computer asleep") == NULL);
    CHECK(served());
    CHECK_EQ(fake.violations, 0);
}

// Every 100 ms, and only then: the card's pin, USB power and the clock
// (reader.h; brief, part 2).
TEST(glue_polls_the_card_power_and_clock_every_100_ms) {
    test_row("the card pulled while lent: the next poll finds it");
    world_lend("lend");
    fake.card_in = false;
    world_run(1);
    CHECK(strstr(world_text(), "Card removed") != NULL);

    test_row("USB power gone: the unplugged text");
    world_lend("lend");
    fake.vbus = 0;
    world_run(1);
    CHECK(strstr(world_text(), "Unplugged") != NULL);

    test_row("the clock: another's unlock locked again within a second (D4)");
    world_lend("lend");
    furi_hal_usb_unlock();
    world_run(11);
    CHECK(fake.usb_locked);

    test_row("a wake within 100 ms of the last poll polls nothing");
    uint32_t reads = fake.pin_reads;
    fake.flags = GlueFlagRelease << LendButtonUp;
    world_run(1);
    CHECK_EQ(fake.pin_reads, reads);
    world_run(1);
    CHECK_EQ(fake.pin_reads, reads + 1);
    CHECK_EQ(fake.violations, 0);
}

// reader.h: the pin is polled right before each packet is given, so that
// each command finds the card as it is.
TEST(glue_polls_the_pin_right_before_each_packet) {
    world_lend("lend");
    fake.card_in = false;
    MacCommand* command = mac_add(test_unit_ready, sizeof test_unit_ready, 0);
    world_serve();
    CHECK(command->done);
    CHECK_EQ(MAC_STATUS(command), 1);
    CHECK_EQ(fake.violations, 0);
}

// The buttons: a flag from the input callback for the four keys the reader
// knows. A press and a release of one key in one wake are given in the order
// that leaves the reader with the key as it is now: a tap ends up, and a key
// released and pressed again ends down, so that its hold counts.
TEST(glue_gives_a_press_and_a_release_in_one_wake_as_the_key_is_now) {
    world_open(NULL);
    glue_start(&world_app);
    flipper_input(InputKeyDown, InputTypePress);
    flipper_input(InputKeyDown, InputTypeRelease);
    world_run(1);
    CHECK(strstr(world_text(), "> Read only") != NULL);

    test_row("other keys and other kinds of input: no flag");
    flipper_input(InputKeyLeft, InputTypePress);
    flipper_input(InputKeyRight, InputTypeRelease);
    flipper_input(InputKeyOk, InputTypeShort);
    flipper_input(InputKeyBack, InputTypeLong);
    flipper_input(InputKeyUp, InputTypeRepeat);
    CHECK_EQ(fake.flags, 0);

    test_row("Back pressed and released in one wake while the Mac reads is no hold");
    world_lend("lend");
    mac_add((const uint8_t[]){0x28, 0, 0, 0, 0, 0, 0, 0, 1, 0}, 10, 512);
    world_serve();
    flipper_input(InputKeyBack, InputTypePress);
    flipper_input(InputKeyBack, InputTypeRelease);
    world_run(30);
    CHECK(strstr(world_text(), "Eject it in Finder first") != NULL);
    CHECK(fake.usb_if == &glue_usb);
    CHECK(served());
    CHECK_EQ(fake.violations, 0);

    test_row("Back down, then released and pressed again in one wake: down, so its hold gives the card back");
    world_lend("lend");
    mac_add((const uint8_t[]){0x28, 0, 0, 0, 0, 0, 0, 0, 1, 0}, 10, 512);
    world_serve();
    flipper_input(InputKeyBack, InputTypePress);
    world_run(1);
    flipper_input(InputKeyBack, InputTypeRelease);
    flipper_input(InputKeyBack, InputTypePress);
    world_run(30);
    CHECK(fake.usb_if == &fake.console);
    CHECK(fake.mounted);
    CHECK_EQ(fake.violations, 0);
}

// The queue of answers: in order, and one lost to a full queue reaches the
// reader as ReaderEventLost, once (reader.h).
TEST(glue_queues_answers_in_order_and_reports_a_lost_one) {
    world_reset();
    for(uint32_t i = 0; i <= GLUE_QUEUE; i++) {
        glue_queue_push(&world_app, (ReaderEvent){.kind = ReaderEventChecked, .present = i % 2 == 0});
    }
    ReaderEvent event;
    for(uint32_t i = 0; i < GLUE_QUEUE; i++) {
        CHECK(glue_queue_pop(&world_app, &event));
        CHECK_EQ(event.kind, ReaderEventChecked);
        CHECK_EQ(event.present, i % 2 == 0);
    }
    CHECK(glue_queue_pop(&world_app, &event));
    CHECK_EQ(event.kind, ReaderEventLost);
    CHECK(!glue_queue_pop(&world_app, &event));

    test_row("the ring wraps");
    for(uint32_t round = 0; round < 3 * GLUE_QUEUE; round++) {
        glue_queue_push(&world_app, (ReaderEvent){.kind = ReaderEventSent});
        CHECK(glue_queue_pop(&world_app, &event) && event.kind == ReaderEventSent);
    }
    CHECK(!glue_queue_pop(&world_app, &event));
}

// Each action's answer (reader.h): a Send the endpoint can't take is lost,
// the pin's answer to CheckCard.
TEST(glue_answers_each_action_as_reader_h_asks) {
    world_reset();
    uint8_t data[65] = {0};
    ReaderEvent event;

    test_row("a Send over 64 bytes: lost");
    glue_act(&world_app, &(ReaderAction){.kind = ReaderActionSend, .data = data, .size = 65});
    CHECK(glue_queue_pop(&world_app, &event) && event.kind == ReaderEventLost);

    test_row("a Write: the card written, and its answer");
    world_app.storage = furi_record_open(RECORD_STORAGE);
    fake.mounted = false;
    uint32_t blocks[512 / 4];
    memset(blocks, 0xA5, sizeof blocks);
    glue_act(&world_app, &(ReaderAction){.kind = ReaderActionWrite, .data = (uint8_t*)blocks, .block = 7, .count = 1});
    CHECK(glue_queue_pop(&world_app, &event) && event.kind == ReaderEventCard && event.card == BotCardOk);
    CHECK_BYTES(fake.card + 7 * 512, (const uint8_t*)blocks, 512);

    test_row("CheckCard: the pin");
    glue_act(&world_app, &(ReaderAction){.kind = ReaderActionCheckCard});
    CHECK(glue_queue_pop(&world_app, &event) && event.kind == ReaderEventChecked && event.present);
    fake.card_in = false;
    glue_act(&world_app, &(ReaderAction){.kind = ReaderActionCheckCard});
    CHECK(glue_queue_pop(&world_app, &event) && event.kind == ReaderEventChecked && !event.present);
    CHECK(!glue_queue_pop(&world_app, &event));
}

// The HAL's watchdog may run deinit and init during a lend (notes A6): the
// deinit comes as a bus reset, and the lend goes on once the Mac configures
// the device again. The HAL's events come in their own order: its suspend at
// the re-init, the bus's idle before the Mac's reset, then the reset's
// wakeup; the screen ends awake.
TEST(glue_goes_on_after_the_watchdog_reinits_usb) {
    world_lend("lend");
    flipper_reinit();
    world_run(1);
    CHECK(!world_app.rx_armed);
    host_suspend();
    world_run(1);
    host_wakeup();
    host_bus_reset();
    host_configure(1);
    world_run(1);
    CHECK(world_app.rx_armed);
    CHECK(strstr(world_text(), "Computer asleep") == NULL);
    CHECK(served());
    CHECK(fake.usb_if == &glue_usb);
    CHECK_EQ(fake.violations, 0);
    CHECK_TEXT(fake.violation, "");
}
