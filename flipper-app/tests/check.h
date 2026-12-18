// Our own small test harness. TEST makes a test, which adds itself to the
// runner in run.c. A check that fails reports its file and line and the values
// it compared, and the test goes on. The runner counts tests and checks, and
// exits with 1 if a check failed or no test ran.

#pragma once

#include <stdbool.h>
#include <stddef.h>
#include <stdint.h>

typedef struct Test Test;
struct Test {
    const char* name;
    void (*run)(void);
    Test* next;
};

// test_add puts a test at the end of the runner's list.
void test_add(Test* test);

#define TEST(name)                                          \
    static void name(void);                                     \
    __attribute__((constructor)) static void name##_add(void) { \
        static Test test = {#name, name, NULL};                 \
        test_add(&test);                                        \
    }                                                           \
    static void name(void)

// test_row names the row of a table that the next failures belong to, until
// the next row or the end of the test.
void test_row(const char* row);

bool check_true(bool ok, const char* file, int line, const char* text);
bool check_equal(
    uintmax_t got,
    uintmax_t want,
    const char* file,
    int line,
    const char* text);
bool check_bytes(
    const uint8_t* got,
    const uint8_t* want,
    size_t size,
    const char* file,
    int line,
    const char* got_text,
    const char* want_text);

// Each returns whether the check passed. CHECK_EQ compares unsigned numbers,
// such as sizes, bytes and enums.
#define CHECK(ok)           check_true((ok), __FILE__, __LINE__, #ok)
#define CHECK_EQ(got, want) check_equal((uintmax_t)(got), (uintmax_t)(want), __FILE__, __LINE__, #got)
#define CHECK_BYTES(got, want, size) \
    check_bytes((got), (want), (size), __FILE__, __LINE__, #got, #want)
