// make test builds this with both sanitizers, by one compiler after the other,
// and runs it with a time limit. It reads one byte past an array, so a
// compiler whose AddressSanitizer works stops it with a report. Xcode 17's
// hangs before main on macOS 26, and a compiler that leaves the sanitizer out
// lets the read pass.

int main(int argc, char** argv) {
    (void)argv;
    char bytes[4] = {0};
    const char* at = bytes;
    return at[argc + 3]; // argc is 1: the byte after the array
}
