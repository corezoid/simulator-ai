package publicapi

import (
	"math"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/corezoid/simulator-ai/internal/third_party/pdf"
)

// A page's text laid out as it is printed, like pdftotext -layout: the glyphs that share a
// baseline make one line, top to bottom; on a line each glyph goes to the character column its
// position on the page gives (the page's typical glyph width is one column), so the cells of a
// table stay one row per line, under each other, separated by two spaces or more, and words by
// one. A wide vertical gap keeps one blank line.

const (
	lineTolerance = 0.45 // of the font size: glyphs this close vertically share a line
	wordGap       = 0.18 // of the font size: a horizontal gap wider than this separates words
	columnGap     = 1.0  // of the font size: wider than this separates cells (two spaces at least)
	paragraphGap  = 1.9  // of the line height: a wider gap between lines keeps a blank line
	maxColumn     = 400  // a glyph placed further right than this column follows its line's text
)

type placed struct {
	pdf.Text
	space bool // a space glyph: separates, is not written
}

// layoutPage is the page's text with one line per printed line.
func layoutPage(glyphs []pdf.Text) string {
	var keep []placed
	for _, g := range glyphs {
		s := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, strings.ToValidUTF8(g.S, ""))
		if s == "" || g.FontSize <= 0 || math.IsNaN(g.X+g.Y+g.W+g.FontSize) || math.IsInf(g.X+g.Y+g.W+g.FontSize, 0) {
			continue
		}
		g.S = s
		keep = append(keep, placed{Text: g, space: strings.TrimSpace(s) == ""})
	}
	if len(keep) == 0 {
		return ""
	}
	cell, left := cellWidth(keep), math.Inf(1)
	for _, g := range keep {
		if !g.space {
			left = min(left, g.X)
		}
	}
	var b strings.Builder
	var prevY, prevSize float64
	for i, line := range printedLines(keep) {
		y, size := line[0].Y, line[0].FontSize
		if i > 0 {
			b.WriteByte('\n')
			if prevY-y > paragraphGap*max(size, prevSize) {
				b.WriteByte('\n')
			}
		}
		b.WriteString(layoutLine(line, left, cell))
		prevY, prevSize = y, size
	}
	return b.String()
}

// printedLines groups the glyphs by baseline, top to bottom, each line left to right (glyphs at one
// position keep the order they were drawn in).
func printedLines(glyphs []placed) [][]placed {
	slices.SortStableFunc(glyphs, func(a, b placed) int {
		switch {
		case a.Y > b.Y:
			return -1
		case a.Y < b.Y:
			return 1
		}
		return 0
	})
	var out [][]placed
	for start := 0; start < len(glyphs); {
		top := glyphs[start]
		end := start + 1
		for end < len(glyphs) && top.Y-glyphs[end].Y <= lineTolerance*max(top.FontSize, glyphs[end].FontSize) {
			end++
		}
		line := glyphs[start:end]
		slices.SortStableFunc(line, func(a, b placed) int {
			switch {
			case a.X < b.X:
				return -1
			case a.X > b.X:
				return 1
			}
			return 0
		})
		out, start = append(out, line), end
	}
	return out
}

// layoutLine writes one line: a cell (text after a gap wider than columnGap) at its column, two
// spaces after the text before it at least; a word one space after the word before it; a glyph
// that touches the one before it right after it.
func layoutLine(line []placed, left, cell float64) string {
	var b strings.Builder
	col, end, size, last, gap := 0, math.Inf(-1), 0.0, placed{}, false
	for _, g := range line {
		if g.space {
			gap = col > 0
			continue
		}
		// A glyph drawn twice over itself (a bold made by overprinting) is written once.
		if g.S == last.S && math.Abs(g.X-last.X) < 0.3*g.FontSize && col > 0 {
			continue
		}
		target := int(math.Round((g.X - left) / cell))
		switch apart := g.X - end; {
		case col == 0:
		case apart > columnGap*max(size, g.FontSize):
			target = max(target, col+2)
		case apart > wordGap*max(size, g.FontSize) || gap:
			target = col + 1 // words of one cell: one space, whatever the font's size
		default:
			target = col
		}
		if target > maxColumn {
			target = col + min(2, col)
		}
		for ; col < target; col++ {
			b.WriteByte(' ')
		}
		b.WriteString(g.S)
		col += utf8.RuneCountInString(g.S)
		w := g.W
		if w <= 0 {
			w = 0.5 * g.FontSize
		}
		end, size, last, gap = g.X+w, g.FontSize, g, false
	}
	return strings.TrimRight(b.String(), " ")
}

// cellWidth is the page's typical glyph advance: one character column.
func cellWidth(glyphs []placed) float64 {
	var widths []float64
	for _, g := range glyphs {
		if n := utf8.RuneCountInString(g.S); !g.space && g.W > 0 {
			widths = append(widths, g.W/float64(n))
		}
	}
	if len(widths) == 0 {
		for _, g := range glyphs {
			widths = append(widths, 0.5*g.FontSize)
		}
	}
	slices.Sort(widths)
	if w := widths[len(widths)/2]; w > 0.5 {
		return w
	}
	return 5
}
