# Timings

Written by `bench/seq -md`, which says how they are taken; do not edit.

- When: 2026-12-15 14:26
- Commit: 1dacc90
- Machine: Apple M1 Pro, Darwin 25.6.0
- Go: go1.27.5; icont: Icon Version 9.5.25a, September 7, 2025  (macintosh 32/64, Sep  7 2025)
- Runs: CPU seconds (user + system), the least of 3 runs

The runners: seq interprets icon-in-icon's IR; walk and fwalk interpret the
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
| concord | 0.55 | 2.53 | 1.06 | 0.93 | 0.41 | 0.75 | 0.12 | 0.30 |
| deal | 1.66 | 4.54 | 2.54 | 2.21 | 1.32 | 1.91 | 1.18 | 1.07 |
| ipxref | 1.07 | 5.07 | 1.83 | 1.62 | 0.71 | 2.20 | 0.37 | 4.66 |
| queens | 1.21 | 4.68 | 2.27 | 1.08 | 0.51 | 1.35 | 0.42 | 0.89 |
| rsg | 1.19 | 5.80 | 2.45 | 1.40 | 0.81 | 1.94 | 0.50 | 0.91 |
| tgrlink | 1.29 | 6.37 | 2.78 | 1.70 | 0.87 | 1.69 | 0.50 | 1.28 |
| geddump | 1.31 | 6.65 | 2.56 | 2.49 | 1.04 | 1.77 | 0.60 | 1.05 |
| fib | 0.20 | 1.40 | 0.45 | 0.64 | 0.07 | 0.41 | 0.05 | 0.18 |
| loop | 0.85 | 2.90 | 1.24 | 0.55 | 0.14 | 1.46 | 0.18 | 0.96 |
| susp | 0.19 | 0.77 | 0.33 | 0.12 | 0.05 | 0.40 | 0.05 | 0.25 |
| scan | 1.03 | 5.48 | 2.10 | 2.29 | 0.86 | 1.71 | 0.16 | 0.68 |
| recgen | 0.18 | 0.25 | 0.22 | 0.16 | 0.06 | 0.28 | 0.06 | 0.16 |

## As a multiple of icont's

Below 1 is faster than icont.

| Program | seq | walk | fwalk | irgo | firgo | goconx | go |
|---|--:|--:|--:|--:|--:|--:|--:|
| concord | 1.83 | 8.43 | 3.53 | 3.10 | 1.37 | 2.50 | 0.40 |
| deal | 1.55 | 4.24 | 2.37 | 2.07 | 1.23 | 1.79 | 1.10 |
| ipxref | 0.23 | 1.09 | 0.39 | 0.35 | 0.15 | 0.47 | 0.08 |
| queens | 1.36 | 5.26 | 2.55 | 1.21 | 0.57 | 1.52 | 0.47 |
| rsg | 1.31 | 6.37 | 2.69 | 1.54 | 0.89 | 2.13 | 0.55 |
| tgrlink | 1.01 | 4.98 | 2.17 | 1.33 | 0.68 | 1.32 | 0.39 |
| geddump | 1.25 | 6.33 | 2.44 | 2.37 | 0.99 | 1.69 | 0.57 |
| fib | 1.11 | 7.78 | 2.50 | 3.56 | 0.39 | 2.28 | 0.28 |
| loop | 0.89 | 3.02 | 1.29 | 0.57 | 0.15 | 1.52 | 0.19 |
| susp | 0.76 | 3.08 | 1.32 | 0.48 | 0.20 | 1.60 | 0.20 |
| scan | 1.51 | 8.06 | 3.09 | 3.37 | 1.26 | 2.51 | 0.24 |
| recgen | 1.12 | 1.56 | 1.38 | 1.00 | 0.38 | 1.75 | 0.38 |

## Notes

- tgrlink:  (10 runs)
- geddump:  (10 runs)
