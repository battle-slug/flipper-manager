// make test builds this with both sanitizers, by one compiler after the other,
// and runs it with a time limit. It adds 1 to the largest int, so a compiler
// whose UndefinedBehaviorSanitizer works stops it with a report. A compiler
// that leaves the sanitizer out, or lets the program go on after a report,
// lets the overflow pass.

#include <limits.h>

int main(int argc, char** argv) {
    (void)argv;
    int largest = INT_MAX - 1 + argc; // argc is 1
    return largest + argc;
}
