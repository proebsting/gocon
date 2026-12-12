# Timings

Written by `bench/seq -md`, which says how they are taken; do not edit.

- When: 2026-12-11 18:30
- Commit: ef7848f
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
| concord | 0.54 | 2.50 | 1.07 | 0.92 | 0.40 | 0.76 | 0.11 | 0.30 |
| deal | 1.64 | 4.52 | 2.54 | 2.20 | 1.32 | 1.92 | 1.08 | 1.07 |
| ipxref | 1.07 | 5.06 | 1.84 | 1.63 | 0.70 | 2.20 | 0.34 | 4.66 |
| queens | 1.21 | 4.67 | 2.25 | 1.08 | 0.50 | 1.34 | 0.41 | 0.89 |
| rsg | 1.18 | 5.78 | 2.42 | 1.40 | 0.82 | 1.95 | 0.48 | 0.91 |
| tgrlink | 1.28 | 6.34 | 2.75 | 1.70 | 0.88 | 1.68 | 0.49 | 1.28 |
| geddump | 1.31 | 6.65 | 2.55 | 2.48 | 1.05 | 1.77 | 0.53 | 1.05 |
| fib | 0.20 | 1.39 | 0.46 | 0.63 | 0.07 | 0.41 | 0.01 | 0.18 |
| loop | 0.85 | 2.89 | 1.24 | 0.57 | 0.14 | 1.46 | 0.18 | 0.96 |
| susp | 0.19 | 0.77 | 0.34 | 0.12 | 0.05 | 0.40 | 0.03 | 0.25 |
| scan | 1.00 | 5.47 | 2.13 | 2.28 | 0.88 | 1.71 | 0.16 | 0.68 |
| recgen | 0.18 | 0.25 | 0.22 | 0.15 | 0.06 | 0.28 | 0.04 | 0.16 |

## As a multiple of icont's

Below 1 is faster than icont.

| Program | seq | walk | fwalk | irgo | firgo | goconx | go |
|---|--:|--:|--:|--:|--:|--:|--:|
| concord | 1.80 | 8.33 | 3.57 | 3.07 | 1.33 | 2.53 | 0.37 |
| deal | 1.53 | 4.22 | 2.37 | 2.06 | 1.23 | 1.79 | 1.01 |
| ipxref | 0.23 | 1.09 | 0.39 | 0.35 | 0.15 | 0.47 | 0.07 |
| queens | 1.36 | 5.25 | 2.53 | 1.21 | 0.56 | 1.51 | 0.46 |
| rsg | 1.30 | 6.35 | 2.66 | 1.54 | 0.90 | 2.14 | 0.53 |
| tgrlink | 1.00 | 4.95 | 2.15 | 1.33 | 0.69 | 1.31 | 0.38 |
| geddump | 1.25 | 6.33 | 2.43 | 2.36 | 1.00 | 1.69 | 0.50 |
| fib | 1.11 | 7.72 | 2.56 | 3.50 | 0.39 | 2.28 | 0.06 |
| loop | 0.89 | 3.01 | 1.29 | 0.59 | 0.15 | 1.52 | 0.19 |
| susp | 0.76 | 3.08 | 1.36 | 0.48 | 0.20 | 1.60 | 0.12 |
| scan | 1.47 | 8.04 | 3.13 | 3.35 | 1.29 | 2.51 | 0.24 |
| recgen | 1.12 | 1.56 | 1.38 | 0.94 | 0.38 | 1.75 | 0.25 |

## Notes

- tgrlink:  (10 runs)
- geddump:  (10 runs)
