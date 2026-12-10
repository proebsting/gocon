# The fonts of graphics

These are fonts of the X Window System, in its form for fonts (BDF),
cut down to the characters 0 to 255 and compressed.  Each file is
named family-weight-slant-size.bdf.gz, where the size is in pixels,
and graphics finds them by those names (`../font.go`).  They were made
with `mkfonts.go` from X.org's sources for them:

| Fonts | Source | What there is |
|-------|--------|---------------|
| `fixed-*` | https://gitlab.freedesktop.org/xorg/font/misc-misc (c4e2af0) | 5x7, 5x8, 6x9, 6x10, 6x12, 6x13 and its bold and oblique, 7x14 and bold, 9x15 and bold, 9x18 and bold, 10x20 |
| `courier-*`, `helvetica-*`, `times-*` | https://gitlab.freedesktop.org/xorg/font/adobe-75dpi (6189f2a) and adobe-100dpi (13f867e) | each roman, bold, and italic or oblique, at 8, 10, 12, 14, 18 and 24 points at 75 and 100 dots an inch: 8, 10, 11, 12, 14, 17, 18, 20, 24, 25 and 34 pixels |

To make them again, with those sources in directories of the same
names:

```
go run mkfonts.go misc-misc/{6x13,6x13B,6x13O,5x7,5x8,6x9,6x10,6x12,7x14,7x14B,9x15,9x15B,9x18,9x18B,10x20}.bdf \
	adobe-75dpi/{helv,tim,cour}*.bdf adobe-100dpi/{helv,tim,cour}*.bdf
```

(A size that both have is made from the first, of 75 dots an inch.)

## Licences

The fixed fonts are in the public domain: "Public domain font.  Share
and enjoy."

Adobe's fonts are under this notice, which is in each file too:

> Copyright 1984-1989, 1994 Adobe Systems Incorporated.
> Copyright 1988, 1994 Digital Equipment Corporation.
>
> Adobe is a trademark of Adobe Systems Incorporated which may be
> registered in certain jurisdictions.
> Permission to use these trademarks is hereby granted only in
> association with the images described in this file.
>
> Permission to use, copy, modify, distribute and sell this software
> and its documentation for any purpose and without fee is hereby
> granted, provided that the above copyright notices appear in all
> copies and that both those copyright notices and this permission
> notice appear in supporting documentation, and that the names of
> Adobe Systems and Digital Equipment Corporation not be used in
> advertising or publicity pertaining to distribution of the software
> without specific, written prior permission.  Adobe Systems and
> Digital Equipment Corporation make no representations about the
> suitability of this software for any purpose.  It is provided "as
> is" without express or implied warranty.

Helvetica and Times are trademarks of Linotype-Hell AG and/or its
subsidiaries.
