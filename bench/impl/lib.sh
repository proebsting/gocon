# What the adapters here share (see icon-tests, README.md, "The adapters").
# bench/seq sets BENCH_BUILD, the directory of the commands it built,
# BENCH_ICONF, icon-in-icon's iconf, and GOCON, gocon's directory.

IMPL=gocon

# ir SRC: write the IR of SRC, name.icn, as name.json beside it
ir() { "$BENCH_ICONF" -s -fd -i "$1"; }

# script EXE COMMAND...: make EXE a script that runs the command, with the
# program's arguments after its own
script() {
    exe=$1; shift
    { echo '#!/bin/sh'; echo "exec $* \"\$@\""; } >"$exe" && chmod +x "$exe"
}

# compiled COMMAND SRC EXE: have COMMAND compile the IR of SRC to Go, and
# build it, inside gocon's module
compiled() {
    ir "$2" || return 1
    go=$(mktemp -d "$GOCON/bench/_build/ir.XXXXXX") || return 1
    "$1" -o "$go/main.go" "${2%.icn}.json" && (cd "$go" && go build -o "$3" .)
    status=$?
    rm -rf "$go"
    return $status
}
