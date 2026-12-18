#!/bin/sh
# One mistake of the mutation check (make mutants), run in the app's folder.
# The patch $1 plants it in a copy of core/ and tests/ in $OUT/NAME/, whose
# files are copied again on each run, so that nothing is deleted. The copy
# builds $CORE and $TESTS without sanitizers and runs them for at most
# $SECONDS_MAX seconds. It prints one line: "NAME: caught" if the mistake
# builds and a test then fails, or why the mistake doesn't count. make
# mutants gives it OUT, CC, CFLAGS, CORE, TESTS and SECONDS_MAX.
name=$(basename "$1" .patch)
say() {
    echo "$name: $1"
    exit 0
}
[ -n "$OUT" ] && [ -n "$name" ] && [ -f "$1" ] || { echo "mutant.sh: give OUT and a patch"; exit 1; }
dir=$OUT/$name
mkdir -p "$dir/core" "$dir/tests" && cp -f core/*.[ch] "$dir/core/" && cp -f tests/*.[ch] "$dir/tests/" ||
    say "its copy failed"
patch -f -s -p1 -F0 -d "$dir" < "$1" > "$dir/patch.txt" 2>&1 || say "its patch no longer applies"
(cd "$dir" && $CC $CFLAGS -o run $CORE $TESTS) > "$dir/build.txt" 2>&1 || say "it stops the build"
(cd "$dir" && perl -e 'alarm shift; exec { $ARGV[0] } @ARGV' "$SECONDS_MAX" ./run) > "$dir/run.txt" 2>&1 &&
    say "survived, the tests pass with it"
say "caught"
