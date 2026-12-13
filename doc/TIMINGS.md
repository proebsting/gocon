# Timings

Written by `bench/seq -md`, which says how they are taken; do not edit.

- When: 2026-12-12 21:20
- Commit: cce24b6
- Machine: Apple M1 Pro, Darwin 25.6.0
- Go: go1.27.5; icont: Icon Version 9.5.25a, September 7, 2025  (macintosh 32/64, Sep  7 2025)
- Runs: CPU seconds (user + system), the least of 3 runs

The runners: seq interprets Jcon's IR; walk and fwalk interpret the
syntax tree (internal/walk, internal/fastwalk), with the translating
to it in their times; irgo and firgo are the Go that internal/irgo and
internal/fastirgo compile the IR to; goconx interprets ucode; go is the
Go that gocon translates the program to; icont is Icon 9's interpreter.
concord to geddump are Jcon's benchmarks, made larger (see bench/run);
tgrlink and geddump are run 10 times.  fib to recgen are the small
programs of bench/small.

## Seconds

| Program | seq | walk | fwalk | irgo | firgo | goconx | go | icont |
|---|--:|--:|--:|--:|--:|--:|--:|--:|
| concord | 0.55 | 2.55 | 1.06 | 0.92 | 0.40 | 0.75 | 0.12 | 0.30 |
| deal | 1.64 | 4.55 | 2.54 | 2.20 | 1.32 | 1.92 | 1.14 | 1.07 |
| ipxref | 1.07 | 5.05 | 1.84 | 1.63 | 0.71 | 2.19 | 0.37 | 4.65 |
| queens | 1.21 | 4.66 | 2.25 | 1.07 | 0.50 | 1.34 | 0.42 | 0.89 |
| rsg | 1.18 | 5.79 | 2.42 | 1.39 | 0.81 | 1.93 | 0.49 | 0.91 |
| tgrlink | 1.28 | 6.34 | 2.75 | 1.69 | 0.87 | 1.68 | 0.51 | 1.28 |
| geddump | 1.32 | 6.64 | 2.56 | 2.44 | 1.05 | 1.77 | 0.60 | 1.05 |
| fib | 0.20 | 1.40 | 0.45 | 0.64 | 0.08 | 0.41 | 0.05 | 0.18 |
| loop | 0.85 | 2.89 | 1.24 | 0.55 | 0.14 | 1.47 | 0.18 | 0.96 |
| susp | 0.19 | 0.78 | 0.33 | 0.12 | 0.05 | 0.40 | 0.05 | 0.25 |
| scan | 1.00 | 5.50 | 2.11 | 2.27 | 0.86 | 1.69 | 0.16 | 0.68 |
| recgen | 0.18 | 0.25 | 0.22 | 0.16 | 0.06 | 0.28 | 0.06 | 0.16 |

## As a multiple of icont's

Below 1 is faster than icont.

| Program | seq | walk | fwalk | irgo | firgo | goconx | go |
|---|--:|--:|--:|--:|--:|--:|--:|
| concord | 1.83 | 8.50 | 3.53 | 3.07 | 1.33 | 2.50 | 0.40 |
| deal | 1.53 | 4.25 | 2.37 | 2.06 | 1.23 | 1.79 | 1.07 |
| ipxref | 0.23 | 1.09 | 0.40 | 0.35 | 0.15 | 0.47 | 0.08 |
| queens | 1.36 | 5.24 | 2.53 | 1.20 | 0.56 | 1.51 | 0.47 |
| rsg | 1.30 | 6.36 | 2.66 | 1.53 | 0.89 | 2.12 | 0.54 |
| tgrlink | 1.00 | 4.95 | 2.15 | 1.32 | 0.68 | 1.31 | 0.40 |
| geddump | 1.26 | 6.32 | 2.44 | 2.32 | 1.00 | 1.69 | 0.57 |
| fib | 1.11 | 7.78 | 2.50 | 3.56 | 0.44 | 2.28 | 0.28 |
| loop | 0.89 | 3.01 | 1.29 | 0.57 | 0.15 | 1.53 | 0.19 |
| susp | 0.76 | 3.12 | 1.32 | 0.48 | 0.20 | 1.60 | 0.20 |
| scan | 1.47 | 8.09 | 3.10 | 3.34 | 1.26 | 2.49 | 0.24 |
| recgen | 1.12 | 1.56 | 1.38 | 1.00 | 0.38 | 1.75 | 0.38 |

## Notes

- tgrlink:  (10 runs)
- geddump:  (10 runs)
