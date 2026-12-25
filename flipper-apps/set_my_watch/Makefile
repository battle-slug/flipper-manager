# The Set My Watch app: tests of its core and its glue on the Mac, their
# coverage, and the app's build with ufbt. The tests use the harness of the SD
# Card Reader app where it is. Paths are relative, because the commit checks run
# this in a copy of the repository in another folder.

READER = ../sd_card_reader
HARNESS = $(READER)/tests

# The flags and the tools are the reader's, whose Makefile gives the reasons.
CC = xcrun clang
CFLAGS = -std=c11 -Wall -Wextra -Werror -Wundef -Wdouble-promotion -g \
	-Itests/fake_sdk -Itests -I$(HARNESS) -I$(HARNESS)/fake_sdk
SANITIZE = -fsanitize=address,undefined -fno-sanitize-recover=all
COVERAGE = -fprofile-instr-generate -fcoverage-mapping -fcoverage-compilation-dir=.
TOOLS = $(shell $(CC) --version 2> /dev/null | sed -n 's/^InstalledDir: //p')
TEST_CC = $(shell cat $(READER)/build/test/compiler)
export ASAN_OPTIONS = abort_on_error=1:halt_on_error=1
export UBSAN_OPTIONS = abort_on_error=1:halt_on_error=1
export LSAN_OPTIONS =

SOURCES = $(wildcard core/*.c flipper/*.c tests/*.c) $(HARNESS)/run.c $(HARNESS)/fake_sdk/fake_sdk.c
# Tests that take longer than 20 seconds hang. Then perl's alarm stops them.
LIMIT = perl -e 'alarm 20; exec { $$ARGV[0] } @ARGV; exit 127'

.PHONY: check test sanitizers coverage fap clean

check: test coverage

test: sanitizers
	@mkdir -p build/test
	@$(TEST_CC) $(CFLAGS) $(SANITIZE) -o build/test/tests $(SOURCES)
	@$(LIMIT) build/test/tests

# The reader finds a compiler whose sanitizers work on this Mac.
sanitizers:
	@$(MAKE) --no-print-directory -C $(READER) sanitizers

# Fails unless the tests run all lines, functions, regions and branches of
# every file in core/ and flipper/.
coverage:
	@mkdir -p build/coverage
	@$(CC) $(CFLAGS) $(COVERAGE) -o build/coverage/tests $(SOURCES)
	@LLVM_PROFILE_FILE=build/coverage/tests.profraw $(LIMIT) build/coverage/tests
	@"$(TOOLS)/llvm-profdata" merge -sparse -o build/coverage/tests.profdata build/coverage/tests.profraw
	@"$(TOOLS)/llvm-cov" report -instr-profile=build/coverage/tests.profdata build/coverage/tests > build/coverage/report.txt
	@"$(TOOLS)/llvm-cov" show -instr-profile=build/coverage/tests.profdata build/coverage/tests -ignore-filename-regex='tests/' -show-branches=count > build/coverage/core.txt
	@awk -f $(HARNESS)/coverage.awk build/coverage/report.txt

# Builds the app into build/fap/dist, by the reader's rule.
fap:
	@$(MAKE) --no-print-directory -f $(READER)/Makefile fap

clean:
	@rm -rf build
