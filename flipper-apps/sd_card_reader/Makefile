# The SD Card Reader app: tests of its core and its glue on the Mac, their
# coverage, and the app's build with ufbt. Paths are relative, because the commit checks run this
# in a copy of the repository in another folder.

# Xcode's clang builds the tests for coverage.
CC = xcrun clang
# The SDK also refuses an undefined macro in #if and a float made double.
CFLAGS = -std=c11 -Wall -Wextra -Werror -Wundef -Wdouble-promotion -g
SANITIZE = -fsanitize=address,undefined -fno-sanitize-recover=all
# The coverage mapping names files relative to this folder.
COVERAGE = -fprofile-instr-generate -fcoverage-mapping -fcoverage-compilation-dir=.
# Only the tools of the compiler that made a profile are sure to read it right.
# So they come from that compiler's own folder, never from PATH.
TOOLS = $(shell $(CC) --version 2> /dev/null | sed -n 's/^InstalledDir: //p')
LLVM_PROFDATA = $(TOOLS)/llvm-profdata
LLVM_COV = $(TOOLS)/llvm-cov

# The sanitizers read their options from these variables, AddressSanitizer
# from all three. Set here, the developer's own can't change what a report
# does: it stops the program, which then fails.
export ASAN_OPTIONS = abort_on_error=1:halt_on_error=1
export UBSAN_OPTIONS = abort_on_error=1:halt_on_error=1
export LSAN_OPTIONS =

# The AddressSanitizer of Xcode 17 hangs before main on macOS 26. So the tests
# get both sanitizers from the first of two compilers whose own work:
# CC_SANITIZE, Xcode's clang, then CC_LLVM, Homebrew's LLVM clang, wherever
# Homebrew put it.
CC_SANITIZE = $(CC)
CC_LLVM = $$(brew --prefix llvm 2>/dev/null)/bin/clang
TEST_CC = $(shell cat build/test/compiler)

# $(call limit,seconds) runs a program for at most that long. Then perl's alarm
# stops it, with status 142. A program that can't start fails with 127.
limit = perl -e 'alarm $(1); exec { $$ARGV[0] } @ARGV; print STDERR "could not start $$ARGV[0]: $$!\n"; exit 127'
# Every program that the tests build runs for at most 20 seconds, well within
# the 5 minutes that the commit checks give the app.
SECONDS_MAX = 20
LIMIT = $(call limit,$(SECONDS_MAX))
# Building a probe and running it get 5 seconds each. That is how long make
# check waits for a sanitizer that hangs.
PROBE = $(call limit,5)

# $(call run,program,step) runs a program of tests and shows what it printed.
# It fails unless the program ends with status 0 and its last line is the
# runner's count of passed tests, so a program that stops early or never
# starts passes nothing.
run = $(LIMIT) $(1) > $(1).txt; status=$$?; cat $(1).txt; \
	[ $$status != 142 ] || { echo "$(2): $(1) took longer than $(SECONDS_MAX) seconds and was stopped"; exit 1; }; \
	[ $$status = 0 ] && tail -n 1 $(1).txt | grep -Eqx '[0-9]+ tests, [0-9]+ checks, all passed' || \
	{ echo "$(2): $(1) failed. A pass ends with exit code 0 and the runner's line that all tests passed."; exit 1; }

CORE = $(wildcard core/*.c)
TESTS = $(filter-out tests/glue_%,$(wildcard tests/*_test.c)) tests/run.c
# The card images that the FAT32 module's tests build.
TESTS += tests/fat_image.c
# The USB recorder, a test double of the glue and the host.
TESTS += tests/usb_recorder.c
# The memory card, a test double of the SD card with failing blocks and removal.
TESTS += tests/mem_card.c

# The glue, the code for the Flipper in flipper/, is built on the Mac against
# fakes of the SDK written by hand in tests/fake_sdk/ (decision D10), with
# the SCSI log of a debug build. Its tests and their world are tests/glue_*.
GLUE = $(wildcard flipper/*.c)
GLUE_TESTS = $(wildcard tests/glue_*_test.c) tests/glue_world.c $(wildcard tests/fake_sdk/*.c) tests/run.c
GLUE_CFLAGS = -Itests/fake_sdk -DGLUE_SCSI_LOG

# The app is built against the SDK of firmware 1.5.1 for the f7, API 88.2.
UFBT = ufbt
API = 88.2
SDK = https://update.flipperzero.one/builds/firmware/1.5.1/flipper-z-f7-sdk-1.5.1.zip

.PHONY: check test sanitizers coverage arm mutants property fap clean

check: test coverage arm mutants

# Builds the harness's self-test, a runner without tests, and the tests, each
# with both sanitizers, and runs them.
test: sanitizers
	@$(TEST_CC) $(CFLAGS) $(SANITIZE) -o build/test/selftest tests/selftest.c tests/run.c
	@$(LIMIT) build/test/selftest > build/test/selftest.txt; [ $$? = 1 ] || { echo "test: the harness's self-test must end with exit code 1"; exit 1; }
	@diff -u tests/selftest.txt build/test/selftest.txt
	@$(TEST_CC) $(CFLAGS) $(SANITIZE) -o build/test/empty tests/run.c
	@out=$$($(LIMIT) build/test/empty); [ $$? = 1 ] && [ "$$out" = "no tests ran" ] || { echo "test: a run without tests didn't fail"; exit 1; }
	@$(TEST_CC) $(CFLAGS) $(SANITIZE) -o build/test/tests $(CORE) $(TESTS)
	@$(call run,build/test/tests,test)
	@$(TEST_CC) $(CFLAGS) $(GLUE_CFLAGS) $(SANITIZE) -o build/test/glue $(CORE) $(GLUE) $(GLUE_TESTS)
	@$(call run,build/test/glue,test)

# The property test of tests/reader_test.c runs 200 random lends in make check
# (PROPERTY_SEEDS). make property runs SEEDS of them, with both sanitizers and
# no time limit, and prints how often each rule broke: make property SEEDS=500.
SEEDS = 20000
property: sanitizers
	@mkdir -p build/property
	@$(TEST_CC) $(CFLAGS) $(SANITIZE) -DPROPERTY_SEEDS=$(SEEDS) -DPROPERTY_REPORT -o build/property/tests $(CORE) $(TESTS)
	@build/property/tests > build/property/tests.txt; status=$$?; \
	grep -E 'times broken|^[0-9]+ tests, ' build/property/tests.txt; \
	[ $$status = 0 ] || { echo "property: build/property/tests failed; build/property/tests.txt has its output"; exit 1; }

# Writes to build/test/compiler the first compiler whose sanitizers report
# both probes: AddressSanitizer a read past an array, UndefinedBehaviorSanitizer
# a signed overflow. Each report must stop its probe with a failure. Without
# such a compiler, no test runs.
sanitizers:
	@mkdir -p build/test
	@works() { \
		rm -f build/test/asan_probe build/test/ubsan_probe; \
		{ $(PROBE) "$$@" $(CFLAGS) $(SANITIZE) -o build/test/asan_probe tests/asan_probe.c && \
		  $(PROBE) build/test/asan_probe; } > build/test/probe.txt 2>&1; \
		[ $$? != 0 ] && grep -q 'ERROR: AddressSanitizer: stack-buffer-overflow' build/test/probe.txt || return 1; \
		{ $(PROBE) "$$@" $(CFLAGS) $(SANITIZE) -o build/test/ubsan_probe tests/ubsan_probe.c && \
		  $(PROBE) build/test/ubsan_probe; } >> build/test/probe.txt 2>&1; \
		[ $$? != 0 ] && grep -q 'runtime error: signed integer overflow' build/test/probe.txt; \
	}; \
	first="$(CC_SANITIZE)"; \
	if works $$first; then \
		echo "test: AddressSanitizer and UndefinedBehaviorSanitizer from $$first"; echo "$$first" > build/test/compiler; \
	elif second="$(CC_LLVM)" && works $$second; then \
		echo "test: AddressSanitizer and UndefinedBehaviorSanitizer from $$second, because those of $$first don't work here"; echo "$$second" > build/test/compiler; \
	else \
		echo "test: no compiler here has an AddressSanitizer and an UndefinedBehaviorSanitizer that work (build/test/probe.txt has the last try). Install Homebrew's LLVM with: brew install llvm"; exit 1; \
	fi

# Fails unless every file in core/ and flipper/ has all of its lines,
# functions, regions and branches run by the tests, which are built into one
# program for it. The check first proves that it fails on a sample.
coverage:
	@mkdir -p build/coverage
	@folders=$$(find core flipper -mindepth 1 -type d); [ -z "$$folders" ] || { echo "coverage: core/ or flipper/ has folders:" $$folders". The tests and the app build only core/*.c and flipper/*.c, so keep them flat."; exit 1; }
	@{ awk -f tests/coverage.awk tests/coverage_sample.txt; echo "exit $$?"; \
	  sed 1s/Branches/Paths/ tests/coverage_sample.txt | awk -f tests/coverage.awk; echo "exit $$?"; \
	  grep -v '^core/' tests/coverage_sample.txt | awk -f tests/coverage.awk; echo "exit $$?"; \
	  grep -v '^flipper/' tests/coverage_sample.txt | awk -f tests/coverage.awk; echo "exit $$?"; \
	} > build/coverage/sample.txt
	@diff -u tests/coverage_sample.out build/coverage/sample.txt
	@[ -x "$(LLVM_PROFDATA)" ] && [ -x "$(LLVM_COV)" ] || { echo "coverage: $(CC) has no llvm-profdata and llvm-cov in its own folder, and those of another compiler could misread its profile"; exit 1; }
	@$(CC) $(CFLAGS) $(GLUE_CFLAGS) $(COVERAGE) -o build/coverage/tests $(CORE) $(GLUE) $(TESTS) $(filter-out tests/run.c,$(GLUE_TESTS))
	@export LLVM_PROFILE_FILE=build/coverage/tests.profraw; $(call run,build/coverage/tests,coverage)
	@"$(LLVM_PROFDATA)" merge -sparse -o build/coverage/tests.profdata build/coverage/tests.profraw
	@"$(LLVM_COV)" report -instr-profile=build/coverage/tests.profdata build/coverage/tests > build/coverage/report.txt
	@"$(LLVM_COV)" show -instr-profile=build/coverage/tests.profdata build/coverage/tests -ignore-filename-regex='^tests/' -show-branches=count > build/coverage/core.txt
	@awk -f tests/coverage.awk build/coverage/report.txt

# The 32-bit check: the core compiled for the Flipper's Cortex-M4 with
# Apple clang, syntax only, so that a change that breaks the 32-bit build
# fails here, even without ufbt. A freestanding build has no string.h, so
# tests/arm/ holds a stand-in. The check first proves that it refuses a
# sample that only a 32-bit build sees narrowing.
ARM = $(CC) --target=thumbv7em-none-eabi -ffreestanding -fsyntax-only $(CFLAGS) -Wconversion -Wsign-conversion -isystem tests/arm

arm:
	@! $(ARM) tests/arm_sample.c 2> /dev/null || { echo "arm: the 32-bit check passed tests/arm_sample.c, which narrows a 64-bit value to a 32-bit size_t"; exit 1; }
	@$(ARM) $(CORE)
	@$(ARM) -Itests/fake_sdk $(GLUE)

# The mutation check: deliberate mistakes, one patch each in tests/mutants/,
# planted one at a time by tests/mutant.sh in a copy of the core, the glue and
# the tests under build/mutants/, built without sanitizers and run, four at a
# time. A patch named glue-* builds the glue and its tests, any other the
# core and its tests. A mistake counts as caught only if it builds and a test then fails.
# One that survives fails the check, and so do a patch that no longer
# applies and a mistake that stops the build: rewrite that patch. The check
# first proves that it tells these apart, on the sample app and mistakes in
# tests/mutant_samples/.
MUTANTS = $(wildcard tests/mutants/*.patch)
plant = OUT="$(1)" CC="$(CC)" CFLAGS="$(filter-out -g,$(CFLAGS))" CORE="$(2)" TESTS="$(3)" \
	GLUE_CORE="$(CORE) $(GLUE)" GLUE_TESTS="$(GLUE_TESTS)" GLUE_CFLAGS="$(GLUE_CFLAGS)" \
	SECONDS_MAX=$(SECONDS_MAX) xargs -n 1 -P 4 sh

mutants:
	@mkdir -p build/mutants/samples
	@cd tests/mutant_samples && printf '%s\n' *.patch | \
		$(call plant,$(CURDIR)/build/mutants/samples,core/sample.c,tests/sample_test.c) ../mutant.sh | sort > $(CURDIR)/build/mutants/samples.txt
	@diff -u tests/mutant_samples.out build/mutants/samples.txt
	@[ -n "$(MUTANTS)" ] || { echo "mutants: tests/mutants/ has no patch"; exit 1; }
	@printf '%s\n' $(MUTANTS) | $(call plant,build/mutants,$(CORE),$(TESTS)) tests/mutant.sh | sort > build/mutants/results.txt
	@bad=0; for patch in $(MUTANTS); do name=$$(basename $$patch .patch); \
		line=$$(grep "^$$name: " build/mutants/results.txt); \
		[ "$$line" = "$$name: caught" ] || { echo "mutants: $${line:-$$name: no result}"; bad=$$((bad + 1)); }; \
	done; \
	[ $$bad = 0 ] || { echo "mutants: $$bad of $(words $(MUTANTS)) mistakes fail the check; build/mutants/NAME/ has the copy, its build and its run"; exit 1; }; \
	echo "mutants: all $(words $(MUTANTS)) mistakes caught"

# Builds the app into build/fap/dist. ufbt writes next to the app it builds, so
# it builds a copy. It neither installs nor starts the app. make fap LOG=1
# makes the debug build, with the SCSI log and its screen.
fap:
	@command -v $(UFBT) > /dev/null || { echo "fap: ufbt is missing. Install it with: pipx install ufbt"; exit 1; }
	@sdk=$$($(UFBT) status sdk_dir 2>/dev/null) && grep -qx 'Version,+,$(API),,' "$$sdk/sdk_headers/f7_sdk/targets/f7/api_symbols.csv" || { echo "fap: ufbt has another SDK than that of firmware 1.5.1, API $(API). Get it with: ufbt update --hw-target f7 --url $(SDK)"; exit 1; }
	@rm -rf build/fap
	@mkdir -p build/fap
	@cp -R application.fam core flipper build/fap/
	@[ -z "$(LOG)" ] || awk '/^\)$$/ { print "    cdefines=[\"GLUE_SCSI_LOG\"]," } { print }' application.fam > build/fap/application.fam
	@cd build/fap && $(UFBT)

clean:
	@rm -rf build
