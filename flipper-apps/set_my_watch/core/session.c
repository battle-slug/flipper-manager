#include "session.h"

#include <stdio.h>
#include <string.h>

#define MINUTES     5 // unless the owner changes it
#define MINUTES_MAX 20
#define AHEAD_MAX   50401000 // 14 hours and a second: the farthest zone, and the clock's own error
#define DAY         86400 // seconds
#define QUARTER     900 // seconds

// GUIDE is how to receive on a Casio GW-9400J: twice the watch, with the button
// to press and what it shows then, and beside that the signal and the result.
#define GUIDE                   \
    " /--\\   /--\\  L1=weak\n" \
    "|R/C | |RC  | L3=best\n"   \
    "|    | |Hold| wait...\n"   \
    "1\\--/   \\--/2 GET=set\n" \
    "1:tap 2:hold ERR=fail\n"

// parse reads the start argument. It takes nothing that the manager doesn't send.
static bool parse(const char* text, int32_t* ahead) {
    static const char begin[] = "wwvb1,";
    if(text == NULL || strncmp(text, begin, sizeof begin - 1) != 0) return false;
    text += sizeof begin - 1;
    bool minus = *text == '-';
    if(minus) text++;
    if(*text == 0) return false;
    int32_t value = 0;
    for(; *text; text++) {
        if(*text < '0' || *text > '9') return false;
        value = value * 10 + (*text - '0');
        if(value > AHEAD_MAX) return false;
    }
    *ahead = minus ? -value : value;
    return true;
}

void session_start(Session* session, const char* argument) {
    *session = (Session){.minutes = MINUTES};
    session->state = parse(argument, &session->ahead) ? SessionNoClock : SessionNotStarted;
}

uint64_t session_utc(const Session* session, uint32_t clock) {
    return (uint64_t)clock * 1000 - (uint64_t)(int64_t)session->ahead;
}

bool session_key(Session* session, SessionKey key, uint64_t utc) {
    if(key == SessionBack) {
        if(session->state != SessionSending) return false;
        session->state = SessionStopped;
    } else if(session->state == SessionReady) {
        if(key == SessionLeft && session->minutes > 1) session->minutes--;
        if(key == SessionRight && session->minutes < MINUTES_MAX) session->minutes++;
        if(key == SessionOk) {
            session->state = SessionSending;
            session->end = (uint32_t)(utc / 1000) + session->minutes * 60;
        }
    }
    return true;
}

void session_tick(Session* session, uint64_t utc) {
    if(session->state == SessionSending && utc / 1000 >= session->end) session->state = SessionDone;
}

void session_text(const Session* session, uint64_t utc, char* text) {
    static const char* const texts[] = {
        [SessionNotStarted] = "Start it from the\nmanager on your Mac.",
        [SessionNoClock] = "The Flipper's clock\nstands still. Restart\nthe Flipper.",
        [SessionCoilBusy] = "The coil is busy.\nRestart the Flipper,\nthen start again from\nthe Mac.",
        [SessionStopped] = "Stopped.\nNothing is sent now.",
    };
    // The Mac's zone is a whole number of quarters of an hour from UTC. The rest
    // of ahead is the error of the Flipper's clock. A day more keeps it above 0.
    unsigned quarters = (unsigned)(session->ahead + DAY * 1000 + QUARTER * 500) / (QUARTER * 1000);
    unsigned clock = ((unsigned)(utc / 1000 % DAY) + quarters * QUARTER) % DAY;
    unsigned hour = clock / 3600, minute = clock / 60 % 60, second = clock % 60;
    unsigned minutes = session->minutes, left = session->end - (unsigned)(utc / 1000);
    // snprintf is called as a function, not through the C library's checking
    // macro, whose branches the coverage would count.
    switch(session->state) {
    case SessionReady:
        (snprintf)(
            text, SESSION_TEXT_SIZE, "GW-9400J Mac=%02u:%02u:%02u\n" GUIDE "< %2u min >    OK=send", hour, minute, second,
            minutes);
        break;
    case SessionSending:
        (snprintf)(
            text, SESSION_TEXT_SIZE, "GW-9400J Mac=%02u:%02u:%02u\n" GUIDE "ON AIR %2u:%02u Back=off", hour, minute, second,
            left / 60, left % 60);
        break;
    case SessionDone:
        (snprintf)(text, SESSION_TEXT_SIZE, "Done: sent %u min.\nBack leaves.", minutes);
        break;
    default:
        (snprintf)(text, SESSION_TEXT_SIZE, "%s\nBack leaves.", texts[session->state]);
    }
}
