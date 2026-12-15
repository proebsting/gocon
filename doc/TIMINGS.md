# Timings

Written by `bench/seq -md`, which says how they are taken; do not edit.
The programs are those of the performance suite of icon-tests.

- seq interprets icon-in-icon's IR.
- walk and fastwalk interpret the syntax tree (internal/walk,
  internal/fastwalk), with the translating to it in their times.
- irgo and fastirgo are the Go that internal/irgo and internal/fastirgo
  compile the IR to.
- goconx interprets ucode.
- goconc is the Go that gocon translates the program to.
- icont is Icon 9's interpreter.

## When and where

- Commit: 1363b2d
- Go: go1.27.5; icont: Icon Version 9.5.25a, September 7, 2025  (macintosh 32/64, Sep  7 2025)
- When: 2026-12-15 15:10
- Machine: Apple M1 Pro, Darwin 25.6.0
- Times: CPU seconds (user + system), the least of 3 runs; tgrlink and geddump are run 10 times

## Seconds

| program | icont | seq | walk | fastwalk | irgo | fastirgo | goconx | goconc |
|---|--:|--:|--:|--:|--:|--:|--:|--:|
| concord | 0.32 | 0.60 | 2.75 | 1.14 | 0.97 | 0.43 | 0.80 | 0.12 |
| deal | 1.14 | 1.75 | 4.88 | 2.72 | 2.35 | 1.41 | 2.02 | 1.26 |
| ipxref | 4.94 | 1.13 | 5.15 | 1.90 | 1.70 | 0.74 | 2.33 | 0.39 |
| queens | 0.95 | 1.29 | 4.98 | 2.40 | 1.14 | 0.55 | 1.43 | 0.45 |
| rsg | 0.97 | 1.26 | 6.27 | 2.63 | 1.48 | 0.87 | 2.07 | 0.53 |
| tgrlink | 1.37 | 1.41 | 6.74 | 2.97 | 1.82 | 0.93 | 1.82 | 0.54 |
| geddump | 1.12 | 1.39 | 6.59 | 2.68 | 2.49 | 1.07 | 1.85 | 0.64 |
| fib | 0.19 | 0.22 | 1.49 | 0.48 | 0.68 | 0.08 | 0.45 | 0.05 |
| loop | 1.02 | 0.91 | 3.11 | 1.32 | 0.58 | 0.15 | 1.55 | 0.20 |
| susp | 0.26 | 0.21 | 0.82 | 0.36 | 0.12 | 0.05 | 0.42 | 0.05 |
| scan | 0.72 | 1.10 | 5.81 | 2.25 | 2.42 | 0.92 | 1.84 | 0.17 |
| recgen | 0.17 | 0.19 | 0.27 | 0.23 | 0.16 | 0.07 | 0.30 | 0.06 |

## As a multiple of the time of icont

Below 1 is faster than icont.

| program | seq | walk | fastwalk | irgo | fastirgo | goconx | goconc |
|---|--:|--:|--:|--:|--:|--:|--:|
| concord | 1.88 | 8.59 | 3.56 | 3.03 | 1.34 | 2.50 | 0.38 |
| deal | 1.54 | 4.28 | 2.39 | 2.06 | 1.24 | 1.77 | 1.11 |
| ipxref | 0.23 | 1.04 | 0.38 | 0.34 | 0.15 | 0.47 | 0.08 |
| queens | 1.36 | 5.24 | 2.53 | 1.20 | 0.58 | 1.51 | 0.47 |
| rsg | 1.30 | 6.46 | 2.71 | 1.53 | 0.90 | 2.13 | 0.55 |
| tgrlink | 1.03 | 4.92 | 2.17 | 1.33 | 0.68 | 1.33 | 0.39 |
| geddump | 1.24 | 5.88 | 2.39 | 2.22 | 0.96 | 1.65 | 0.57 |
| fib | 1.16 | 7.84 | 2.53 | 3.58 | 0.42 | 2.37 | 0.26 |
| loop | 0.89 | 3.05 | 1.29 | 0.57 | 0.15 | 1.52 | 0.20 |
| susp | 0.81 | 3.15 | 1.38 | 0.46 | 0.19 | 1.62 | 0.19 |
| scan | 1.53 | 8.07 | 3.12 | 3.36 | 1.28 | 2.56 | 0.24 |
| recgen | 1.12 | 1.59 | 1.35 | 0.94 | 0.41 | 1.76 | 0.35 |
