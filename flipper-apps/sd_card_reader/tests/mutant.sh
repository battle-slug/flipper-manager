#!/bin/sh
# One mistake of the mutation check (make mutants), run in the app's folder.
# The patch $1 plants it in a copy of core/, flipper/ and tests/ with its
# fakes of the SDK in $OUT/NAME/, whose files are copied again on each run,
# so that nothing is deleted. The copy builds $CORE and $TESTS without
# sanitizers, or for a patch named glue-* $GLUE_CORE and $GLUE_TESTS with
# $GLUE_CFLAGS too, and runs them for at most $SECONDS_MAX seconds. It prints
# one line: "NAME: caught" if the mistake builds and a test then fails, or why
# the mistake doesn't count. make mutants gives it OUT, CC, CFLAGS, CORE,
# TESTS, GLUE_CORE, GLUE_TESTS, GLUE_CFLAGS and SECONDS_MAX.
name=$(basename "$1" .patch)
say() {
    echo "$name: $1"
    exit 0
}
[ -n "$OUT" ] && [ -n "$name" ] && [ -f "$1" ] || { echo "mutant.sh: give OUT and a patch"; exit 1; }
dir=$OUT/$name
mkdir -p "$dir/core" "$dir/tests" && cp -f core/*.[ch] "$dir/core/" && cp -f tests/*.[ch] "$dir/tests/" &&
    { [ ! -d flipper ] || { mkdir -p "$dir/flipper" && cp -f flipper/*.[ch] "$dir/flipper/"; }; } &&
    { [ ! -d tests/fake_sdk ] || cp -R tests/fake_sdk "$dir/tests/"; } ||
    say "its copy failed"
case $name in
glue-*)
    CORE=$GLUE_CORE
    TESTS=$GLUE_TESTS
    CFLAGS="$CFLAGS $GLUE_CFLAGS"
    ;;
esac
patch -f -s -p1 -F0 -d "$dir" < "$1" > "$dir/patch.txt" 2>&1 || say "its patch no longer applies"
(cd "$dir" && $CC $CFLAGS -o run $CORE $TESTS) > "$dir/build.txt" 2>&1 || say "it stops the build"
(cd "$dir" && perl -e 'alarm shift; exec { $ARGV[0] } @ARGV' "$SECONDS_MAX" ./run) > "$dir/run.txt" 2>&1 &&
    say "survived, the tests pass with it"
say "caught"
