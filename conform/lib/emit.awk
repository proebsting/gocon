#
#  emit.awk -- write the result lines of one check file.
#
#  awk -v impl=I -v config=C -v test=T -v built=yes|no -v rc=N -v limit=S \
#      -f emit.awk DOCUMENTS CHECK BUILD-OUTPUT STDERR STDOUT
#
#  DOCUMENTS is documents.txt, the documents that checks cite.  CHECK
#  is the check program, whose declarations say what it checks (see
#  ../README.md):
#
#    #@ id class description...
#    #^ id document page section...   a citation (page "-" if none)
#    #" id quote...                    words of the last citation of id
#    #= runerr id number      the check passes if the program stops
#                             with run-time error number
#    #= compile-fail status   the status of each check if the program
#                             cannot be built (default "error")
#    #= no-result status      the status of a check that the program
#                             gave no result for (default "error")
#
#  ("#= library SRC DEST" lines are for conform/run, which puts the
#  modules in place before the build.)
#
#  STDOUT has the lines the program wrote with conform_result.  For each
#  declared check, one line is written: the program's, with the
#  harness's fields put before its own, or one the harness makes, with a
#  "note" that says why.
#

function json(s) {
    gsub(/\\/, "\\\\", s)
    gsub(/"/, "\\\"", s)
    gsub(/\t/, "\\t", s)
    gsub(/\r/, "\\r", s)
    gsub(/[\001-\037]/, "?", s)
    return "\"" s "\""
}

# cites returns the citations of check id, as a JSON array.
function cites(id,    s, i, k) {
    s = ""
    for (i = 1; i <= ncite[id]; i++) {
        k = id SUBSEP i
        if (s != "") s = s ","
        s = s "{\"document\":" json(title[citedoc[k]]) ",\"url\":" json(url[citedoc[k]])
        if (citesec[k] != "") s = s ",\"section\":" json(citesec[k])
        if (citepage[k] != "-") s = s ",\"page\":" json(citepage[k])
        if (citequote[k] != "") s = s ",\"quote\":" json(citequote[k])
        s = s "}"
    }
    return "[" s "]"
}

# head returns the fields that the harness gives every line of check id.
function head(id) {
    return "{\"suite\":\"icon-conformance\",\"schema\":1" \
        ",\"impl\":" json(impl) ",\"config\":" json(config) \
        ",\"test\":" json(test) \
        ",\"class\":" json(class[id]) ",\"description\":" json(desc[id]) \
        ",\"citations\":" cites(id)
}

function made(id, status, got, expected, note,    s) {
    s = head(id) ",\"id\":" json(id) ",\"status\":" json(status)
    if (got != "") s = s ",\"got\":" json(got)
    if (expected != "") s = s ",\"expected\":" json(expected)
    if (note != "") s = s ",\"note\":" json(note)
    print s "}"
}

# why says why a program gave no result for a check.
function why(    s) {
    if (rc == 142) return "stopped after " limit " seconds"
    s = "no result; the program exited with status " rc
    if (errline != "") s = s ": " errline
    return s
}

FILENAME == ARGV[1] {
    split($0, f, "\t")
    title[f[1]] = f[2]
    url[f[1]] = f[3]
    next
}

FILENAME == ARGV[2] && /^#@ / {
    id = $2
    order[++n] = id
    class[id] = $3
    d = $0
    sub(/^#@ +[^ ]+ +[^ ]+ */, "", d)
    desc[id] = d
    next
}
FILENAME == ARGV[2] && /^#\^ / {
    id = $2
    k = id SUBSEP (++ncite[id])
    if (!($3 in title)) {
        title[$3] = $3 " (not in documents.txt)"
        url[$3] = ""
    }
    citedoc[k] = $3
    citepage[k] = $4
    d = $0
    sub(/^#\^ +[^ ]+ +[^ ]+ +[^ ]+ */, "", d)
    citesec[k] = d
    next
}
FILENAME == ARGV[2] && /^#" / {
    id = $2
    d = $0
    sub(/^#" +[^ ]+ */, "", d)
    k = id SUBSEP ncite[id]
    citequote[k] = citequote[k] == "" ? d : citequote[k] " " d
    next
}
FILENAME == ARGV[2] && /^#= runerr / { runerr[$3] = $4; next }
FILENAME == ARGV[2] && /^#= compile-fail / { compilefail = $3; next }
FILENAME == ARGV[2] && /^#= no-result / { noresult = $3; next }
FILENAME == ARGV[2] { next }

FILENAME == ARGV[3] {
    if (buildline == "" && $0 ~ /[^ \t]/) buildline = $0
    next
}

FILENAME == ARGV[4] {
    if (errline == "" && $0 ~ /[^ \t]/) errline = $0
    if (errnum == "" && match($0, /[Rr]un-time error [0-9]+/)) {
        errnum = substr($0, RSTART, RLENGTH)
        sub(/.* /, "", errnum)
    }
    next
}

FILENAME == ARGV[5] && /^\{"id":"/ {
    id = $0
    sub(/^\{"id":"/, "", id)
    sub(/".*/, "", id)
    if (!(id in class)) {
        class[id] = ""
        undeclared[++nu] = id
    }
    if (!(id in line)) line[id] = substr($0, 2)
    next
}

END {
    if (compilefail == "") compilefail = "error"
    if (noresult == "") noresult = "error"
    for (i = 1; i <= n; i++) {
        id = order[i]
        if (built != "yes") {
            note = "the program could not be built"
            if (buildline != "") note = note ": " buildline
            made(id, compilefail, "", "", note)
        } else if (id in runerr) {
            if (rc == 142)
                made(id, "error", "", "error " runerr[id], why())
            else if (errnum == runerr[id])
                made(id, "pass", "error " errnum, "error " runerr[id], "")
            else if (errnum != "")
                made(id, "fail", "error " errnum, "error " runerr[id], "")
            else
                made(id, "fail", "no error (status " rc ")", "error " runerr[id],
                    errline == "" ? "" : "it wrote: " errline)
        } else if (id in line) {
            print head(id) "," line[id]
        } else {
            made(id, rc == 142 ? "error" : noresult, "", "", why())
        }
    }
    # a result for a check that the file does not declare is written
    # too, so that the mistake shows
    for (i = 1; i <= nu; i++) {
        id = undeclared[i]
        s = line[id]
        sub(/\}$/, "", s)
        print head(id) "," s ",\"note\":\"not declared by the check file\"}"
    }
}
