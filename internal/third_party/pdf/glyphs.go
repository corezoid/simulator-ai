package pdf

// simulator-ai addition: the glyphs of a page with their positions, for a layout that keeps rows
// and columns. Content (upstream) re-reads a font's charmap on every Tf, takes one byte per code
// and widths only from simple fonts, so the text of a Type0 (Identity-H) font, the usual embedded
// font, piles up at the start of each string. Glyphs splits codes by the font, takes each code's
// width (simple Widths, Type0 W/DW, Type3 FontMatrix), applies Tc, Tw, Tz, Ts, TL, the text and
// line matrices and cm with q/Q, and decodes and measures each font once per page.

import (
	"math"
	"sort"
)

// MaxPageGlyphs bounds the glyphs kept of one page; maxWidthEntries a font's width table;
// maxSavedStates the depth of q (a q past it is not saved, and its Q restores nothing).
const (
	MaxPageGlyphs   = 1 << 18
	maxWidthEntries = 1 << 16
	maxSavedStates  = 64
	unknownWidth    = 0.5 // of the font size: the advance of a code whose width the font does not give
)

type glyphFont struct {
	name    string
	enc     TextEncoding
	twoByte bool
	scale   float64 // glyph space to text space: 1/1000, or a Type3 font's FontMatrix
	first   int
	widths  []float64
	cid     map[int]float64
	ranges  []widthRange
	dw      float64 // a code without a width: DW of a Type0 font, MissingWidth of a simple one
	decoded map[string]string
}

type widthRange struct {
	lo, hi int
	w      float64
}

// width is the code's advance in text space for a font size of 1.
func (f *glyphFont) width(code int) float64 {
	w, ok := 0.0, false
	switch {
	case f.cid != nil || f.ranges != nil:
		if w, ok = f.cid[code]; !ok {
			// ranges are sorted by lo: the last one starting at or before code
			if i := sort.Search(len(f.ranges), func(i int) bool { return f.ranges[i].lo > code }) - 1; i >= 0 && code <= f.ranges[i].hi {
				w, ok = f.ranges[i].w, true
			}
		}
	case code >= f.first && code-f.first < len(f.widths):
		w, ok = f.widths[code-f.first], true
	}
	if !ok || w <= 0 {
		if f.dw > 0 {
			return f.dw * f.scale
		}
		return unknownWidth
	}
	return w * f.scale
}

func (f *glyphFont) decode(code string) string {
	if s, ok := f.decoded[code]; ok {
		return s
	}
	s := decodeText(f.enc, code)
	if len(f.decoded) < maxWidthEntries {
		f.decoded[code] = s
	}
	return s
}

func newGlyphFont(v Value) *glyphFont {
	font := Font{V: v}
	f := &glyphFont{name: v.Key("BaseFont").Name(), enc: font.Encoder(), scale: 0.001, decoded: map[string]string{}}
	switch v.Key("Subtype").Name() {
	case "Type0":
		f.twoByte = true
		if m, ok := f.enc.(*cmap); ok && len(m.space[1]) == 0 && len(m.space[0]) > 0 {
			f.twoByte = false // a ToUnicode map whose codes are all one byte
		}
		desc := v.Key("DescendantFonts").Index(0)
		f.dw = 1000
		if dw := desc.Key("DW"); dw.Kind() == Integer || dw.Kind() == Real {
			f.dw = dw.Float64()
		}
		f.cid = map[int]float64{}
		w := desc.Key("W")
		for i := 0; i < w.Len() && len(f.cid)+len(f.ranges) < maxWidthEntries; {
			c := int(w.Index(i).Int64())
			if next := w.Index(i + 1); next.Kind() == Array {
				for j := 0; j < next.Len() && len(f.cid) < maxWidthEntries; j++ {
					f.cid[c+j] = next.Index(j).Float64()
				}
				i += 2
				continue
			}
			f.ranges = append(f.ranges, widthRange{c, int(w.Index(i + 1).Int64()), w.Index(i + 2).Float64()})
			i += 3
		}
		sort.SliceStable(f.ranges, func(i, j int) bool { return f.ranges[i].lo < f.ranges[j].lo })
	default:
		if v.Key("Subtype").Name() == "Type3" {
			if m := v.Key("FontMatrix"); m.Len() > 0 && m.Index(0).Float64() > 0 {
				f.scale = m.Index(0).Float64()
			}
		}
		f.first = int(v.Key("FirstChar").Int64())
		ws := v.Key("Widths")
		for i := 0; i < ws.Len() && i < maxWidthEntries; i++ {
			f.widths = append(f.widths, ws.Index(i).Float64())
		}
		f.dw = v.Key("FontDescriptor").Key("MissingWidth").Float64()
	}
	return f
}

// A Glyph is a Text with the direction of its baseline on the page, in degrees counterclockwise
// (0: upright, 90: rotated to read bottom to top).
type Glyph struct {
	Text
	Angle float64
}

type textState struct {
	Tc, Tw, Th, Tl, Tfs, Trise float64
	Tm, Tlm, CTM               matrix
	font                       *glyphFont
}

// Glyphs is the text drawn on the page, one Glyph per character code: X and Y where it starts (in
// points, Y up), W its advance and FontSize its height on the page, S its text, Angle its
// baseline's direction; at most MaxPageGlyphs. Text of form XObjects is not read. A malformed page
// is an error; a spent limit is ErrLimit.
func (p Page) Glyphs() (out []Glyph, err error) {
	defer recoverTo(&err, func() { out = nil })
	if p.V.IsNull() || p.V.Key("Contents").Kind() == Null {
		return nil, nil
	}
	resources := p.Resources().Key("Font")
	fonts := map[string]*glyphFont{}
	none := &glyphFont{enc: &nopEncoder{}, scale: 0.001, decoded: map[string]string{}}
	s := textState{Th: 1, Tm: ident, Tlm: ident, CTM: ident, font: none}
	var saved []textState
	unsaved := 0 // q past maxSavedStates
	show := func(raw string) {
		f, n := s.font, 1
		if f.twoByte {
			n = 2
		}
		for i := 0; i < len(raw) && len(out) < MaxPageGlyphs; i += n {
			code := raw[i:min(i+n, len(raw))]
			c := 0
			for j := 0; j < len(code); j++ {
				c = c<<8 | int(code[j])
			}
			w0 := f.width(c)
			m := s.Tm.mul(s.CTM)
			trm := matrix{{s.Tfs * s.Th, 0, 0}, {0, s.Tfs, 0}, {0, s.Trise, 1}}.mul(m)
			out = append(out, Glyph{Text{
				Font: f.name, FontSize: math.Hypot(trm[1][0], trm[1][1]), X: trm[2][0], Y: trm[2][1],
				W: w0 * s.Tfs * s.Th * math.Hypot(m[0][0], m[0][1]), S: f.decode(code),
			}, math.Atan2(trm[0][1], trm[0][0]) * 180 / math.Pi})
			tx := w0*s.Tfs + s.Tc
			if n == 1 && code == " " {
				tx += s.Tw
			}
			s.Tm = matrix{{1, 0, 0}, {0, 1, 0}, {tx * s.Th, 0, 1}}.mul(s.Tm)
		}
	}
	nextLine := func() {
		s.Tlm = matrix{{1, 0, 0}, {0, 1, 0}, {0, -s.Tl, 1}}.mul(s.Tlm)
		s.Tm = s.Tlm
	}
	Interpret(p.V.Key("Contents"), func(stk *Stack, op string) {
		args := popArgs(stk)
		num := func(i int) float64 {
			if i >= len(args) {
				panic("missing operand of " + op)
			}
			return args[i].Float64()
		}
		six := func() matrix {
			return matrix{{num(0), num(1), 0}, {num(2), num(3), 0}, {num(4), num(5), 1}}
		}
		switch op {
		case "q":
			if len(saved) < maxSavedStates {
				saved = append(saved, s)
			} else {
				unsaved++
			}
		case "Q":
			if n := len(saved); unsaved > 0 {
				unsaved--
			} else if n > 0 {
				s, saved = saved[n-1], saved[:n-1]
			}
		case "cm":
			s.CTM = six().mul(s.CTM)
		case "BT":
			s.Tm, s.Tlm = ident, ident
		case "Tc":
			s.Tc = num(0)
		case "Tw":
			s.Tw = num(0)
		case "Tz":
			s.Th = num(0) / 100
		case "TL":
			s.Tl = num(0)
		case "Ts":
			s.Trise = num(0)
		case "Tf":
			name := ""
			if len(args) == 2 {
				name = args[0].Name()
			}
			if _, ok := fonts[name]; !ok {
				fonts[name] = none
				if v := resources.Key(name); v.Kind() == Dict {
					fonts[name] = newGlyphFont(v)
				}
			}
			s.font, s.Tfs = fonts[name], num(1)
		case "TD":
			s.Tl = -num(1)
			fallthrough
		case "Td":
			s.Tlm = matrix{{1, 0, 0}, {0, 1, 0}, {num(0), num(1), 1}}.mul(s.Tlm)
			s.Tm = s.Tlm
		case "Tm":
			s.Tm = six()
			s.Tlm = s.Tm
		case "T*":
			nextLine()
		case "\"":
			s.Tw, s.Tc = num(0), num(1)
			args = args[2:]
			fallthrough
		case "'":
			nextLine()
			fallthrough
		case "Tj":
			if len(args) != 1 {
				panic("bad " + op + " operator")
			}
			show(args[0].RawString())
		case "TJ":
			if len(args) != 1 {
				panic("bad TJ operator")
			}
			v := args[0]
			for i := 0; i < v.Len(); i++ {
				if x := v.Index(i); x.Kind() == String {
					show(x.RawString())
				} else {
					s.Tm = matrix{{1, 0, 0}, {0, 1, 0}, {-x.Float64() / 1000 * s.Tfs * s.Th, 0, 1}}.mul(s.Tm)
				}
			}
		}
	})
	return out, nil
}
