// The session: the start argument, the time shown, the keys and the texts.

#include "../core/session.h"

#include <string.h>

#include "check.h"

// 25 December 2026, 08:20:09.500 UTC.
#define NOW ((uint64_t)(20812 * 1440 + 500) * 60000 + 9500)

// ready is a session of the manager's whose clock was read.
static Session ready(const char* argument) {
    Session session;
    session_start(&session, argument);
    CHECK_EQ(session.state, SessionNoClock);
    session.state = SessionReady;
    return session;
}

static void check_text(const Session* session, uint64_t utc, const char* want) {
    char text[SESSION_TEXT_SIZE];
    session_text(session, utc, text);
    test_row(text);
    CHECK(strcmp(text, want) == 0);
    test_row(NULL);
}

TEST(the_argument_is_the_managers_or_refused) {
    static const struct {
        const char* argument;
        int32_t ahead;
    } good[] = {
        {"wwvb1,0", 0},
        {"wwvb1,20700004", 20700004},
        {"wwvb1,-12600000", -12600000},
        {"wwvb1,50401000", 50401000},
        {"wwvb1,-50401000", -50401000},
    };
    for(size_t i = 0; i < sizeof good / sizeof good[0]; i++) {
        test_row(good[i].argument);
        Session session;
        session_start(&session, good[i].argument);
        CHECK_EQ(session.state, SessionNoClock);
        CHECK(session.ahead == good[i].ahead);
        CHECK_EQ(session.minutes, 5);
    }
    static const char* const bad[] = {
        NULL, "", "wwvb1", "wwvb1,", "wwvb1,-", "wwvb2,0", "WWVB1,0", " wwvb1,0", "wwvb1, 0", "wwvb1,0 ", "wwvb1,+5",
        "wwvb1,--5", "wwvb1,5-", "wwvb1,1.5", "wwvb1,1e3", "wwvb1,0,0", "wwvb1,50401001", "wwvb1,-50401001",
        "wwvb1,4294967296", "wwvb1,99999999999999999999",
    };
    for(size_t i = 0; i < sizeof bad / sizeof bad[0]; i++) {
        test_row(bad[i] ? bad[i] : "none");
        Session session;
        session_start(&session, bad[i]);
        CHECK_EQ(session.state, SessionNotStarted);
    }
}

TEST(the_time_is_utc_and_the_screen_shows_the_macs) {
    // The Flipper's clock may be up to a second off, the Mac's zone isn't.
    static const struct {
        const char* argument;
        const char* shown;
    } rows[] = {
        {"wwvb1,0", "08:20:09"},          {"wwvb1,1000", "08:20:09"},      {"wwvb1,-1000", "08:20:09"},
        {"wwvb1,20700004", "14:05:09"},   {"wwvb1,-12600000", "04:50:09"}, {"wwvb1,-35101000", "22:35:09"},
        {"wwvb1,50401000", "22:20:09"},   {"wwvb1,-43200999", "20:20:09"},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        Session session = ready(rows[i].argument);
        test_row(rows[i].argument);
        // When the Flipper's clock changes to a second, UTC is that less the argument.
        CHECK_EQ(session_utc(&session, 1798186809) + (uint64_t)session.ahead, 1798186809000);
        char text[SESSION_TEXT_SIZE];
        session_text(&session, NOW, text);
        CHECK(strncmp(text, "Time received: ", 15) == 0 && strncmp(text + 15, rows[i].shown, 8) == 0);
    }
}

TEST(left_and_right_choose_1_to_20_minutes) {
    Session session = ready("wwvb1,20700004");
    check_text(&session, NOW, "Time received: 14:05:09\nSend it for 5 minutes.\nLeft and Right change that.\nOK sends, Back leaves.");
    CHECK(session_key(&session, SessionRight, NOW));
    CHECK_EQ(session.minutes, 6);
    for(int i = 0; i < 20; i++) CHECK(session_key(&session, SessionRight, NOW));
    CHECK_EQ(session.minutes, 20);
    CHECK(session_key(&session, SessionLeft, NOW));
    CHECK_EQ(session.minutes, 19);
    for(int i = 0; i < 20; i++) CHECK(session_key(&session, SessionLeft, NOW));
    CHECK_EQ(session.minutes, 1);
    CHECK(session_key(&session, SessionOther, NOW));
    CHECK_EQ(session.state, SessionReady);
    check_text(&session, NOW, "Time received: 14:05:09\nSend it for 1 minute.\nLeft and Right change that.\nOK sends, Back leaves.");
}

TEST(ok_sends_until_the_minutes_are_over) {
    Session session = ready("wwvb1,20700004");
    session_tick(&session, NOW);
    CHECK_EQ(session.state, SessionReady);
    CHECK(session_key(&session, SessionOk, NOW));
    CHECK_EQ(session.state, SessionSending);
    check_text(&session, NOW, "Sending: 14:05:09\nStops in 5:00.\nStart a receive on the watch.\nBack stops it now.");
    // No key but Back does anything while sending.
    for(SessionKey key = SessionOther; key < SessionBack; key++) CHECK(session_key(&session, key, NOW + 60000));
    CHECK_EQ(session.minutes, 5);
    // It ends at a whole second of the clock.
    uint64_t end = NOW - 500 + 5 * 60000;
    session_tick(&session, end - 1);
    CHECK_EQ(session.state, SessionSending);
    check_text(&session, end - 1, "Sending: 14:10:08\nStops in 0:01.\nStart a receive on the watch.\nBack stops it now.");
    session_tick(&session, end);
    CHECK_EQ(session.state, SessionDone);
    check_text(&session, end, "Done: sent for 5 minutes.\nBack leaves.");
}

TEST(back_stops_the_sending_and_leaves_any_other_screen) {
    static const struct {
        SessionState state;
        const char* text;
    } rows[] = {
        {SessionNotStarted, "Start it from the manager\non your Mac.\nBack leaves."},
        {SessionNoClock, "The Flipper's clock stands\nstill. Restart the Flipper.\nBack leaves."},
        {SessionCoilBusy, "The coil is busy.\nRestart the Flipper, then\nstart again from the Mac.\nBack leaves."},
        {SessionStopped, "Stopped. Nothing is sent now.\nBack leaves."},
        {SessionDone, "Done: sent for 5 minutes.\nBack leaves."},
        {SessionReady, NULL},
    };
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        Session session = ready("wwvb1,0");
        session.state = rows[i].state;
        if(rows[i].text) {
            check_text(&session, NOW, rows[i].text);
            for(SessionKey key = SessionOther; key < SessionBack; key++) CHECK(session_key(&session, key, NOW));
            CHECK_EQ(session.state, rows[i].state);
        }
        CHECK(!session_key(&session, SessionBack, NOW));
    }
    Session session = ready("wwvb1,0");
    session.state = SessionSending;
    CHECK(session_key(&session, SessionBack, NOW));
    CHECK_EQ(session.state, SessionStopped);
}
