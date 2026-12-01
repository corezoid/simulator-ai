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
// baseline make one line, top to bottom; on a line each cell (text after a wide gap) goes to the
// character column its position on the page gives (the page's typical glyph width is one column),
// so the cells of a table stay one row per line, under each other, separated by two spaces or
// more, and words by one. A wide vertical gap keeps one blank line. Text running in another
// direction (a rotated page, a stamp) is laid out upright in its own frame, after the main text.

const (
	lineTolerance = 0.45 // of the smaller font size: glyphs this close vertically share a line
	wordGap       = 0.18 // of the font size: a horizontal gap wider than this separates words
	columnGap     = 1.0  // of the font size: wider than this separates cells (two spaces at least)
	paragraphGap  = 1.9  // of the line height: a wider gap between lines keeps a blank line
	overprint     = 0.05 // of the font size: the same glyph again this close is drawn over itself
	maxColumn     = 400  // a cell placed further right than this column follows its line's text
	snapAngle     = 10   // degrees: a baseline this close to a right angle is laid out along it
)

type placed struct {
	pdf.Text
	space bool // a space glyph: separates, is not written
}

// layoutPage is the page's text with one line per printed line, at most limit bytes (cut: more
// was left out).
func layoutPage(glyphs []pdf.Glyph, limit int) (text string, cut bool) {
	groups := map[float64][]pdf.Glyph{}
	for _, g := range glyphs {
		s := strings.Map(func(r rune) rune {
			if unicode.IsControl(r) {
				return -1
			}
			return r
		}, strings.ToValidUTF8(g.S, ""))
		sum := g.X + g.Y + g.W + g.FontSize + g.Angle
		if s == "" || g.FontSize <= 0 || math.IsNaN(sum) || math.IsInf(sum, 0) {
			continue
		}
		g.S = s
		key := direction(g.Angle)
		groups[key] = append(groups[key], g)
	}
	directions := map[float64][]placed{}
	for key, group := range groups {
		// Turn the group's baselines upright: positions in a frame rotated by its typical angle
		// (a page skewed as a whole loses its skew; each line's own few degrees stay).
		turns := make([]float64, len(group))
		for i, g := range group {
			turns[i] = math.Remainder(g.Angle-key, 360)
		}
		slices.Sort(turns)
		sin, cos := math.Sincos((key + turns[len(turns)/2]) * math.Pi / 180)
		for _, g := range group {
			g.X, g.Y = g.X*cos+g.Y*sin, -g.X*sin+g.Y*cos
			directions[key] = append(directions[key], placed{Text: g.Text, space: strings.TrimSpace(g.S) == ""})
		}
	}
	order := make([]float64, 0, len(directions))
	for angle := range directions {
		order = append(order, angle)
	}
	slices.SortFunc(order, func(a, b float64) int { // the most text first, then upright first
		if d := len(directions[b]) - len(directions[a]); d != 0 {
			return d
		}
		if d := math.Abs(a) - math.Abs(b); d != 0 {
			return int(math.Copysign(1, d))
		}
		return int(math.Copysign(1, b-a)) // 90 before -90: the same order on every read
	})
	var b strings.Builder
	for _, angle := range order {
		if b.Len() > 0 {
			b.WriteString("\n\n")
		}
		if cut = layoutDirection(&b, directions[angle], limit); cut {
			break
		}
	}
	return b.String(), cut
}

// direction is the frame a baseline angle is laid out in: within snapAngle of a right angle
// that right angle (a skewed scan's OCR layer gives each line its own small angle: they are one
// text), else the angle to the degree; -180 is 180.
func direction(angle float64) float64 {
	right := math.Round(angle/90) * 90
	if math.Abs(angle-right) > snapAngle {
		right = math.Round(angle)
	}
	if right <= -180 {
		right += 360
	}
	return right
}

// layoutDirection writes the lines of glyphs that run one way; true when limit stopped it.
func layoutDirection(b *strings.Builder, keep []placed, limit int) bool {
	cell, left := cellWidth(keep), math.Inf(1)
	for _, g := range keep {
		if !g.space {
			left = min(left, g.X)
		}
	}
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
		if b.Len() > limit {
			return true
		}
		prevY, prevSize = y, size
	}
	return false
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
		for end < len(glyphs) && top.Y-glyphs[end].Y <= lineTolerance*min(top.FontSize, glyphs[end].FontSize) {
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
		// A glyph drawn again over itself (a bold made by overprinting, a shadow) is written once.
		if col > 0 && g.S == last.S && math.Abs(g.X-last.X) < overprint*g.FontSize && math.Abs(g.Y-last.Y) < overprint*g.FontSize {
			continue
		}
		at := int(math.Round((g.X - left) / cell)) // the glyph's column by its position
		if at > maxColumn {
			at = 0
		}
		var target int
		switch apart := g.X - end; {
		case col == 0:
			target = at
		case apart > columnGap*max(size, g.FontSize):
			target = max(at, col+2)
		case apart > wordGap*max(size, g.FontSize) || gap:
			target = col + 1 // words of one cell: one space, whatever the font's size
		default:
			target = col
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
