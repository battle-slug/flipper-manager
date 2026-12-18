// The harness's own test. Most of its checks fail on purpose: make test wants
// exit code 1 and exactly the report in selftest.txt.

#include "check.h"

TEST(a_test_that_passes) {
    CHECK(1 + 1 == 2);
    CHECK_EQ(2 + 2, 4);
    CHECK_BYTES(((const uint8_t[]){1, 2, 3}), ((const uint8_t[]){1, 2, 3}), 3);
}

TEST(a_check_that_fails) {
    CHECK(1 + 1 == 3);
}

TEST(numbers_that_differ) {
    CHECK_EQ(UINT32_MAX, 0x80000000u);
}

TEST(a_table) {
    static const struct {
        const char* name;
        unsigned got, want;
    } rows[] = {{"the same", 1, 1}, {"one more", 2, 3}};
    for(size_t i = 0; i < sizeof rows / sizeof rows[0]; i++) {
        test_row(rows[i].name);
        CHECK_EQ(rows[i].got, rows[i].want);
    }
}

TEST(a_row_ends_with_its_test) {
    CHECK(0);
}

TEST(bytes_that_differ) {
    const uint8_t got[4] = {0x55, 0x53, 0x42, 0x53}, want[4] = {0x55, 0x53, 0x42, 0x43};
    CHECK_BYTES(got, want, 4);
}

TEST(bytes_that_differ_far_in) {
    uint8_t got[40] = {0}, want[40] = {0};
    got[37] = 0xff;
    CHECK_BYTES(got, want, 40);
}

TEST(a_failed_check_says_so) {
    if(!CHECK_EQ(1, 2)) CHECK(0);
}

// Only the first 20 failed checks are reported, so that one bug that fails
// every row of a large table doesn't bury the report. All are counted.
TEST(many_checks_that_fail) {
    for(unsigned i = 0; i < 15; i++) CHECK_EQ(i, 15);
}
