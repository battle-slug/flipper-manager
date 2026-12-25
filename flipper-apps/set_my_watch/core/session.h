// A session of the app: the time that the manager sent, the minutes to send it
// for, and what the screen says. Times are ms of UTC since 1970.

#pragma once

#include <stdbool.h>
#include <stdint.h>

typedef enum {
    SessionNotStarted, // by the manager: no start argument, or another one
    SessionNoClock, // the Flipper's clock hasn't changed its second
    SessionCoilBusy,
    SessionStopped, // by Back
    SessionReady,
    SessionSending,
    SessionDone,
} SessionState;

typedef enum {
    SessionOther, // a key without a use
    SessionLeft,
    SessionRight,
    SessionOk,
    SessionBack,
} SessionKey;

typedef struct {
    SessionState state;
    int32_t ahead; // the Flipper's clock minus UTC, in ms
    uint32_t minutes; // to send for
    uint32_t end; // the second of UTC since 1970 at which sending ends
} Session;

// The screen holds 7 rows of 21 characters, which take 154 bytes. The Flipper's
// compiler wants 6 more, for a number of minutes that can't occur.
#define SESSION_TEXT_SIZE 160

// session_start reads the start argument, wwvb1,D, where D is the Flipper's
// clock minus UTC in ms. The state is then SessionNoClock, until the glue has
// read the clock, or SessionNotStarted.
void session_start(Session* session, const char* argument);

// session_utc is the time at which the Flipper's clock, in seconds since 1970,
// changes to clock.
uint64_t session_utc(const Session* session, uint32_t clock);

// session_key acts on a key. It returns false if the app is to leave.
bool session_key(Session* session, SessionKey key, uint64_t utc);

// session_tick ends the sending when its time is over.
void session_tick(Session* session, uint64_t utc);

// session_text writes the screen's lines, SESSION_TEXT_SIZE at most.
void session_text(const Session* session, uint64_t utc, char* text);
