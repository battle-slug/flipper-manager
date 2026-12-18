# Reads what llvm-cov report prints and fails unless the tests run all of the
# regions, functions, lines and branches of every file in core/ and flipper/.

BEGIN {
    known = "Filename Regions Missed Regions Cover Functions Missed Functions Executed Lines Missed Lines Cover Branches Missed Branches Cover"
}

NR == 1 {
    $1 = $1
    if ($0 != known) {
        print "coverage: llvm-cov reports other columns than this check knows"
        unknown = 1
        exit 1
    }
}

$1 ~ /^(core|flipper)\// && NF == 13 {
    files++
    if ($1 ~ /^core\//) core++
    else glue++
    if ($3 + $6 + $9 + $12 > 0) {
        printf "coverage: %s leaves %d of %d regions, %d of %d functions, %d of %d lines and %d of %d branches untested\n", $1, $3, $2, $6, $5, $9, $8, $12, $11
        untested = 1
    }
}

END {
    if (unknown) exit 1
    if (core == 0) print "coverage: the report has no file in core/"
    if (glue == 0) print "coverage: the report has no file in flipper/"
    if (core == 0 || glue == 0) exit 1
    if (untested) {
        print "coverage: every file in core/ and flipper/ needs all of them tested. build/coverage/core.txt shows what isn't."
        exit 1
    }
    printf "coverage: all regions, functions, lines and branches of %d files in core/ and %d in flipper/ tested\n", core, glue
}
