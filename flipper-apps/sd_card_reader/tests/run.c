// The runner of check.h: it runs every test, reports each failed check, and
// counts.

#include <stdio.h>

#include "check.h"

static Test *first, *last;
static const Test* current;
static const char* row;
static int checks, failed;

void test_add(Test* test) {
    if(last) {
        last->next = test;
    } else {
        first = test;
    }
    last = test;
}

void test_row(const char* name) {
    row = name;
}

// Only the first failed checks are reported, so that one bug that fails every
// row of a large table doesn't bury the report. All are counted.
#define SHOWN 20

// fail counts a failed check, and starts its report if it is to be shown.
static bool fail(const char* file, int line) {
    failed++;
    if(failed > SHOWN) {
        if(failed == SHOWN + 1) printf("Only the first %d failed checks are shown.\n", SHOWN);
        return false;
    }
    printf("%s:%d: %s", file, line, current->name);
    if(row) printf(" [%s]", row);
    printf(": ");
    return true;
}

bool check_true(bool ok, const char* file, int line, const char* text) {
    checks++;
    if(ok) return true;
    if(fail(file, line)) printf("%s is false\n", text);
    return false;
}

bool check_equal(uintmax_t got, uintmax_t want, const char* file, int line, const char* text) {
    checks++;
    if(got == want) return true;
    if(fail(file, line)) {
        printf("%s is %ju (0x%jx), want %ju (0x%jx)\n", text, got, got, want, want);
    }
    return false;
}

// dump shows up to 16 bytes, from the start of the line of 16 that holds at.
static void dump(const char* label, const uint8_t* bytes, size_t size, size_t at) {
    size_t from = at / 16 * 16;
    printf("  %s %zu:", label, from);
    for(size_t i = from; i < size && i < from + 16; i++) printf(" %02x", bytes[i]);
    printf("\n");
}

bool check_bytes(
    const uint8_t* got,
    const uint8_t* want,
    size_t size,
    const char* file,
    int line,
    const char* got_text,
    const char* want_text) {
    checks++;
    size_t at = 0;
    while(at < size && got[at] == want[at]) at++;
    if(at == size) return true;
    if(fail(file, line)) {
        printf("%s differs from %s at byte %zu of %zu\n", got_text, want_text, at, size);
        dump("got ", got, size, at);
        dump("want", want, size, at);
    }
    return false;
}

int main(void) {
    // A sanitizer that stops the program must not take the report with it.
    setvbuf(stdout, NULL, _IOLBF, 0);
    int tests = 0, failed_tests = 0;
    for(const Test* test = first; test; test = test->next) {
        current = test;
        row = NULL;
        int before = failed;
        test->run();
        tests++;
        if(failed > before) failed_tests++;
    }
    if(tests == 0) {
        printf("no tests ran\n");
        return 1;
    }
    if(failed) {
        printf("%d tests, %d checks, %d failed in %d tests\n", tests, checks, failed, failed_tests);
        return 1;
    }
    printf("%d tests, %d checks, all passed\n", tests, checks);
    return 0;
}
