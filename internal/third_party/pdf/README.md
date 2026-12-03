# pdf (fork)

Fork of [github.com/ledongthuc/pdf](https://github.com/ledongthuc/pdf) at
v0.0.0-20261020125853-5e46805f718e (BSD-3-Clause, see LICENSE), the non-test sources only, kept
in upstream's layout (so `cmd/check-source` does not apply its module-size rule here).

simulator-ai changes, each marked `simulator-ai` in the code:

- `limits.go`: `Limits` (bytes and deadline) and `NewReaderLimited`; every stream read counts the
  output of each filter layer against one budget per file and checks the deadline, panicking with
  `ErrLimit` past either.
- `read.go`: the reader keeps its limits; xref stream `Size`, `W` widths, object numbers and the
  PNG predictor's `Columns`, which size allocations, are bounded.
- `page.go`: a page read stopped by a limit reports `ErrLimit` itself, not its text.
- `lex.go`: spaces or tabs between the `stream` keyword and its end of line are accepted (some
  writers put them there; the stream then read as malformed and its page gave no text).
- `read.go`: the header and `startxref` may be followed by a space or a tab, not only an end of line,
  and any `%PDF-` version is read (a writer that puts «%PDF-1.2 » and «startxref » there gave no text).
- `glyphs.go`: `Page.Glyphs`, each character code with its position, advance, size and baseline angle, for a layout
  that keeps rows and columns: codes split by the font (two bytes for Type0), widths from `Widths`,
  a Type0 font's `W`/`DW` or a Type3 `FontMatrix`, the full text state (Tc, Tw, Tz, Ts, TL, Td/TD/Tm/T*,
  cm with q/Q nested at most 64 deep), each font decoded and measured once per page (W ranges sorted and
  searched), at most 2^18 glyphs a page.
