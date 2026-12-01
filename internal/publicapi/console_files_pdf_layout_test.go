package publicapi

import (
	"bytes"
	"compress/zlib"
	"context"
	"fmt"
	"math"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/corezoid/simulator-ai/internal/third_party/pdf"
)

// streamObject is a content stream object; a content that starts with << is one already.
func streamObject(content string) string {
	if strings.HasPrefix(content, "<<") {
		return content
	}
	return fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(content), content)
}

// buildPDF is a PDF of the given page content streams sharing one font (/F1), xref counted.
func buildPDF(font []string, pages []string) []byte {
	fontRef := 3 + 2*len(pages) // the font is the first object after the pages
	objects := []string{"<< /Type /Catalog /Pages 2 0 R >>", ""}
	var kids []string
	for i, content := range pages {
		page, stream := 3+2*i, 4+2*i
		kids = append(kids, fmt.Sprintf("%d 0 R", page))
		objects = append(objects,
			fmt.Sprintf("<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Contents %d 0 R /Resources << /Font << /F1 %d 0 R >> >> >>", stream, fontRef),
			streamObject(content))
	}
	objects[1] = fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pages))
	objects = append(objects, font...)
	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objects))
	for i, o := range objects {
		offsets[i] = b.Len()
		fmt.Fprintf(&b, "%d 0 obj\n%s\nendobj\n", i+1, o)
	}
	xref := b.Len()
	fmt.Fprintf(&b, "xref\n0 %d\n0000000000 65535 f \n", len(objects)+1)
	for _, off := range offsets {
		fmt.Fprintf(&b, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&b, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objects)+1, xref)
	return b.Bytes()
}

// A simple font with widths (Helvetica's: digits 556, space 278, i/l/j 222, t/f 278).
func simpleFont() []string {
	widths := make([]string, 0, 95)
	for c := 32; c <= 126; c++ {
		w := 556
		switch {
		case c == ' ':
			w = 278
		case c == '.' || c == ',' || c == 't' || c == 'f':
			w = 278
		case c == 'i' || c == 'l' || c == 'j':
			w = 222
		case c >= 'A' && c <= 'Z':
			w = 667
		}
		widths = append(widths, fmt.Sprint(w))
	}
	return []string{"<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica /Encoding /WinAnsiEncoding /FirstChar 32 /LastChar 126 /Widths [" + strings.Join(widths, " ") + "] >>"}
}

// type0Font is an embedded-style Identity-H font: two-byte codes, widths in W, text by ToUnicode
// (code = Unicode for ASCII here). Its objects follow the font dictionary.
func type0Font(fontRef int) []string {
	cmap := "/CIDInit /ProcSet findresource begin 12 dict begin begincmap 1 begincodespacerange <0000> <FFFF> endcodespacerange 1 beginbfrange <0020> <007E> <0020> endbfrange endcmap CMapName currentdict /CMap defineresource pop end end"
	return []string{
		fmt.Sprintf("<< /Type /Font /Subtype /Type0 /BaseFont /ABCDEF+Arial /Encoding /Identity-H /DescendantFonts [%d 0 R] /ToUnicode %d 0 R >>", fontRef+1, fontRef+2),
		"<< /Type /Font /Subtype /CIDFontType2 /BaseFont /ABCDEF+Arial /DW 1000 /W [32 [278] 44 46 278 48 57 556 65 90 667 97 122 500] >>",
		fmt.Sprintf("<< /Length %d >>\nstream\n%s\nendstream", len(cmap), cmap),
	}
}

func hex2(s string) string {
	var b strings.Builder
	b.WriteByte('<')
	for _, r := range s {
		fmt.Fprintf(&b, "%04X", r)
	}
	b.WriteByte('>')
	return b.String()
}

type statementRow struct{ date, text, amount, balance string }

func statementRows(pages, perPage int) [][]statementRow {
	out := make([][]statementRow, pages)
	balance := 100000
	for p := range out {
		for i := 0; i < perPage; i++ {
			n := p*perPage + i
			amount := (n*7919)%50000 - 25000
			balance += amount
			out[p] = append(out[p], statementRow{
				date:    fmt.Sprintf("%02d.%02d.2025", 1+n%28, 1+n/28%12),
				text:    fmt.Sprintf("Payment REF%05d Counterparty %d", n, n%37),
				amount:  money(amount),
				balance: money(balance),
			})
		}
	}
	return out
}

func money(cents int) string {
	sign := ""
	if cents < 0 {
		sign = "-"
	}
	return fmt.Sprintf("%s%d.%02d", sign, abs(cents)/100, abs(cents)%100)
}

func abs(n int) int {
	if n < 0 {
		return -n
	}
	return n
}

// statementPage draws a header and the rows as a table: date at x 40, text at 110, amount
// right-aligned at 430, balance right-aligned at 540. oneBlock draws the whole page in one BT with
// Tm per cell (a single line before layout); show encodes a string for the font.
func statementPage(rows []statementRow, page int, oneBlock bool, show func(string) string, width func(string) float64) string {
	var b strings.Builder
	cell := func(x, y float64, s string) {
		if oneBlock {
			fmt.Fprintf(&b, "1 0 0 1 %.2f %.2f Tm %s Tj\n", x, y, show(s))
			return
		}
		fmt.Fprintf(&b, "BT /F1 9 Tf %.2f %.2f Td %s Tj ET\n", x, y, show(s))
	}
	if oneBlock {
		b.WriteString("BT /F1 9 Tf\n")
	}
	cell(40, 800, fmt.Sprintf("Statement page %d", page))
	cell(40, 780, "Date")
	cell(110, 780, "Description")
	cell(430-width("Amount"), 780, "Amount")
	cell(540-width("Balance"), 780, "Balance")
	for i, r := range rows {
		y := 765 - float64(i)*14
		cell(40, y, r.date)
		cell(110, y, r.text)
		cell(430-width(r.amount), y, r.amount)
		cell(540-width(r.balance), y, r.balance)
	}
	if oneBlock {
		b.WriteString("ET\n")
	}
	return b.String()
}

func simpleWidth(s string) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case r == ' ' || r == '.' || r == ',' || r == 't' || r == 'f':
			w += 278
		case r == 'i' || r == 'l' || r == 'j':
			w += 222
		case r >= 'A' && r <= 'Z':
			w += 667
		default:
			w += 556
		}
	}
	return w / 1000 * 9
}

func pdfLiteral(s string) string { return "(" + s + ")" }

var rowLine = regexp.MustCompile(`^\s*(\d\d\.\d\d\.2025)\s+(Payment REF\d{5} Counterparty \d+)\s{2,}(-?\d+\.\d\d)\s{2,}(-?\d+\.\d\d)$`)

// checkStatement finds every row of rows on a line of its own, its four cells apart, in order,
// and the amount and balance columns right-aligned (to a column).
func checkStatement(t *testing.T, text string, rows [][]statementRow) {
	t.Helper()
	var got []statementRow
	amountEnd, balanceEnd := -1, -1
	for _, line := range strings.Split(text, "\n") {
		m := rowLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		got = append(got, statementRow{m[1], m[2], m[3], m[4]})
		a := strings.LastIndex(line, m[3]+" ") + len(m[3])
		if amountEnd == -1 {
			amountEnd, balanceEnd = a, len(line)
		}
		// Within a column: a cell's column rounds its start, so a right-aligned number may move by one.
		if abs(a-amountEnd) > 1 || abs(len(line)-balanceEnd) > 1 {
			t.Fatalf("columns not aligned (%d/%d, want %d/%d): %q", a, len(line), amountEnd, balanceEnd, line)
		}
	}
	var want []statementRow
	for _, page := range rows {
		want = append(want, page...)
	}
	if len(got) != len(want) {
		t.Fatalf("%d rows on their own lines, want %d; text starts %q", len(got), len(want), text[:min(len(text), 2000)])
	}
	for i := range want {
		if got[i] != want[i] {
			t.Fatalf("row %d: %+v, want %+v", i, got[i], want[i])
		}
	}
}

// A bank statement-like PDF reads as its table: one row per line, cells apart and aligned, in a
// simple font and in an Identity-H one, drawn cell by cell or in one text block.
func TestPDFTextKeepsTheTable(t *testing.T) {
	rows := statementRows(2, 40)
	fonts := map[string]struct {
		font  []string
		show  func(string) string
		width func(string) float64
	}{
		"simple": {simpleFont(), pdfLiteral, simpleWidth},
		"type0":  {type0Font(7), hex2, type0Width},
	}
	for name, f := range fonts {
		for _, oneBlock := range []bool{false, true} {
			t.Run(fmt.Sprintf("%s oneBlock=%v", name, oneBlock), func(t *testing.T) {
				var pages []string
				for i, r := range rows {
					pages = append(pages, statementPage(r, i+1, oneBlock, f.show, f.width))
				}
				text, cut, unread := pdfText(buildPDF(f.font, pages))
				if cut || unread != "" {
					t.Fatal(cut, unread)
				}
				checkStatement(t, text, rows)
				if !strings.Contains(text, "Date") || !regexp.MustCompile(`Description\s{2,}Amount\s{2,}Balance`).MatchString(text) {
					t.Fatalf("header: %q", text[:300])
				}
			})
		}
	}
}

func type0Width(s string) float64 {
	w := 0.0
	for _, r := range s {
		switch {
		case r == ' ' || r == '.' || r == ',' || r == '-':
			w += 278
		case r >= '0' && r <= '9':
			w += 556
		case r >= 'A' && r <= 'Z':
			w += 667
		default:
			w += 500
		}
	}
	return w / 1000 * 9
}

// A 45-page statement reads to its last row in parts: each part ends at a line end, the parts
// joined are the whole text, and every row is on its own line.
func TestAttachmentReadsALongStatementInParts(t *testing.T) {
	rows := statementRows(45, 50)
	var pages []string
	for i, r := range rows {
		pages = append(pages, statementPage(r, i+1, true, hex2, type0Width))
	}
	doc := buildPDF(type0Font(3+2*len(pages)), pages)
	api := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/pdf")
		_, _ = w.Write(doc)
	}))
	defer api.Close()
	c, _ := New(Config{Origin: api.URL, Workspace: "ws", Profile: "console", Authorization: "Simulator run"})
	var whole strings.Builder
	offset, parts := 0, 0
	for {
		got, err := c.ReadAttachment(context.Background(), AttachmentReadInput{FileName: "statement.pdf", Offset: offset})
		if err != nil || got.Kind != "pdf" || got.Offset != offset || len(got.Text) > maxReadText || got.Truncated {
			t.Fatal(err, got.Kind, got.Offset, len(got.Text), got.Truncated)
		}
		whole.WriteString(got.Text)
		if parts++; !got.HasMore {
			if whole.Len() != got.TextLength || got.NextOffset != 0 {
				t.Fatal(whole.Len(), got.TextLength, got.NextOffset)
			}
			break
		}
		if !strings.HasSuffix(got.Text, "\n") || got.NextOffset != offset+len(got.Text) {
			t.Fatalf("part %d ends %q, next %d", parts, got.Text[max(0, len(got.Text)-40):], got.NextOffset)
		}
		offset = got.NextOffset
	}
	if parts < 3 {
		t.Fatalf("%d parts: the statement should need several", parts)
	}
	checkStatement(t, whole.String(), rows)
	last := rows[44][49]
	if !strings.Contains(whole.String(), last.text) {
		t.Fatal("the last row is missing")
	}
	if _, err := c.ReadAttachment(context.Background(), AttachmentReadInput{FileName: "statement.pdf", Offset: whole.Len()}); err == nil || !strings.Contains(err.Error(), "past the end") {
		t.Fatal("an offset at the end:", err)
	}
}

// A hostile font and page stay bounded: W ranges over every code and a width array past the
// table's bound are not expanded, and a page of 400,000 glyphs (deflated) keeps 2^18 of them, cut.
func TestPDFGlyphsAreBounded(t *testing.T) {
	var widths strings.Builder
	for i := 0; i < 70000; i++ {
		widths.WriteString("500 ")
	}
	font := type0Font(5)
	font[1] = "<< /Type /Font /Subtype /CIDFontType2 /BaseFont /X /DW 99999999 /W [0 2147483647 500 0 [" + widths.String() + "]] >>"
	content := "BT /F1 9 Tf 40 800 Td " + strings.Repeat("<00410042004300440045> Tj ", 80000) + "ET"
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	_, _ = w.Write([]byte(content))
	_ = w.Close()
	page := fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", z.Len(), z.String())
	doc := buildPDF(font, []string{page})
	var text, unread string
	var cut bool
	bounded(t, 5*time.Second, 512<<20, func() { text, cut, unread = pdfText(doc) })
	if !cut || !strings.Contains(unread, "the rest of it is not read") || !strings.HasPrefix(strings.TrimSpace(text), "ABCDEABCDE") || strings.Count(text, "A") != 1<<18/5+1 {
		t.Fatalf("%d bytes, cut %v", len(text), cut)
	}
}

// pageOf lays out one page drawn in the simple font.
func pageOf(t *testing.T, content string) string {
	t.Helper()
	text, cut, unread := pdfText(buildPDF(simpleFont(), []string{content}))
	if cut || unread != "" {
		t.Fatal(cut, unread)
	}
	return text
}

// Narrow letters repeated (ll, tt, ff, 11, 00) are text, not overprint; a glyph drawn again over
// itself is written once; a condensed font (Tz 50) keeps its digits.
func TestPDFLayoutKeepsRepeatedGlyphs(t *testing.T) {
	if got := pageOf(t, "BT /F1 9 Tf 40 700 Td (Bill Dollar Coffee Settlement 1...2) Tj ET"); got != "Bill Dollar Coffee Settlement 1...2" {
		t.Fatalf("%q", got)
	}
	if got := pageOf(t, "BT /F1 9 Tf 50 Tz 40 700 Td (1000 2011) Tj ET"); got != "1000 2011" {
		t.Fatalf("Tz 50: %q", got)
	}
	bold := "BT /F1 9 Tf 40 700 Td (Total) Tj ET BT /F1 9 Tf 40.3 700 Td (Total) Tj ET"
	if got := pageOf(t, bold); got != "Total" {
		t.Fatalf("overprinted: %q", got)
	}
}

// Rotated text reads along its baseline; a big glyph does not pull the rows under it together;
// a line past column 400 keeps single spaces between its words.
func TestPDFLayoutDirectionsAndSizes(t *testing.T) {
	rotated := "BT /F1 9 Tf 0 1 -1 0 300 100 Tm (Rotated statement 2025) Tj 0 1 -1 0 312 100 Tm (second line) Tj ET"
	if got := pageOf(t, rotated); got != "Rotated statement 2025\nsecond line" {
		t.Fatalf("rotated: %q", got)
	}
	var skewed strings.Builder // an OCR layer: each row on its own small angle, in order
	for i, deg := range []float64{0.3, 0.7, 1.2, 0.2, 0.8, 1.6} {
		sin, cos := math.Sincos(deg * math.Pi / 180)
		fmt.Fprintf(&skewed, "BT /F1 9 Tf %.5f %.5f %.5f %.5f 40 %d Tm (Row %d) Tj ET ", cos, sin, -sin, cos, 700-14*i, i)
	}
	if got := pageOf(t, skewed.String()); got != "Row 0\nRow 1\nRow 2\nRow 3\nRow 4\nRow 5" {
		t.Fatalf("skewed rows: %q", got)
	}
	var tilted strings.Builder // a page scanned 1.2 degrees off: its rows run uphill, each whole
	sin, cos := math.Sincos(1.2 * math.Pi / 180)
	for i := 0; i < 4; i++ {
		x0, y0 := 40.0, 700.0-14*float64(i)
		for _, c := range []struct {
			dx   float64
			text string
		}{{0, fmt.Sprintf("0%d.01.2025", i+1)}, {70, fmt.Sprintf("Payment %d", i)}, {460, "-12.00"}, {520, "100.00"}} {
			fmt.Fprintf(&tilted, "BT /F1 9 Tf %.5f %.5f %.5f %.5f %.3f %.3f Tm (%s) Tj ET ", cos, sin, -sin, cos, x0+c.dx*cos, y0+c.dx*sin, c.text)
		}
	}
	for i, line := range strings.Split(pageOf(t, tilted.String()), "\n") {
		if !regexp.MustCompile(fmt.Sprintf(`^0%d\.01\.2025\s+Payment %d\s{2,}-12\.00\s{2,}100\.00$`, i+1, i)).MatchString(line) {
			t.Fatalf("tilted row %d: %q", i, line)
		}
	}
	sides := "BT /F1 9 Tf 0 1 -1 0 40 300 Tm (LEFT) Tj ET BT /F1 9 Tf 0 -1 1 0 560 300 Tm (RGHT) Tj ET"
	for range 20 {
		if got := pageOf(t, sides); got != "LEFT\n\nRGHT" {
			t.Fatalf("two sides: %q", got)
		}
	}
	mixed := "BT /F1 9 Tf 40 700 Td (Upright row) Tj ET BT /F1 9 Tf 0 1 -1 0 560 100 Tm (Stamp) Tj ET"
	if got := pageOf(t, mixed); got != "Upright row\n\nStamp" {
		t.Fatalf("mixed: %q", got)
	}
	rows := "BT /F1 60 Tf 300 712 Td (W) Tj ET BT /F1 9 Tf 40 700 Td (01.01.2025 Row 01) Tj ET BT /F1 9 Tf 40 686 Td (02.01.2025 Row 02) Tj ET"
	if got := pageOf(t, rows); !strings.Contains(got, "01.01.2025 Row 01") || !strings.Contains(got, "\n02.01.2025 Row 02") {
		t.Fatalf("rows under a big glyph: %q", got)
	}
	long := strings.TrimSpace(strings.Repeat("word ", 120))
	if got := pageOf(t, "BT /F1 9 Tf 0.5 Tz 40 700 Td ("+long+") Tj ET"); got != long {
		t.Fatalf("a long line: %.200q", got)
	}
}

// A page of a million q (deflated: a few KB) keeps a bounded state stack; a page whose lines sit
// far right is laid out within maxDocText, the rest marked cut.
func TestPDFLayoutIsBoundedOnHostilePages(t *testing.T) {
	deflate := func(content string) string {
		var z bytes.Buffer
		w := zlib.NewWriter(&z)
		_, _ = w.Write([]byte(content))
		_ = w.Close()
		return fmt.Sprintf("<< /Length %d /Filter /FlateDecode >>\nstream\n%s\nendstream", z.Len(), z.String())
	}
	qs := deflate(strings.Repeat("q ", 1<<20) + "BT /F1 9 Tf 40 700 Td (deep) Tj ET")
	var text string
	bounded(t, 5*time.Second, 256<<20, func() { text, _, _ = pdfText(buildPDF(simpleFont(), []string{qs})) })
	if text != "deep" {
		t.Fatalf("%q", text)
	}
	var far strings.Builder
	far.WriteString("BT /F1 9 Tf ")
	for i := 0; i < 1<<17; i++ {
		fmt.Fprintf(&far, "1 0 0 1 %d %d Tm (x) Tj 1 0 0 1 2000 %d Tm (y) Tj ", 40+i%300*3, 800-i, 800-i)
	}
	far.WriteString("ET")
	var cut bool
	bounded(t, 8*time.Second, 1<<30, func() { text, cut, _ = pdfText(buildPDF(simpleFont(), []string{deflate(far.String())})) })
	if !cut || len(text) > maxDocText+maxColumn+64 {
		t.Fatalf("%d bytes, cut %v", len(text), cut)
	}
}

// A writer that puts a space between the stream keyword and its end of line (Libra's statements)
// still has its text read.
func TestPDFStreamKeywordWithTrailingSpace(t *testing.T) {
	content := "BT /F1 9 Tf 40 700 Td (Sold final 12.50) Tj ET"
	page := fmt.Sprintf("<< /Length %d >>\nstream \n%s\nendstream", len(content), content)
	if text, _, _ := pdfText(buildPDF(simpleFont(), []string{page})); text != "Sold final 12.50" {
		t.Fatalf("%q", text)
	}
}

// A page the glyph walk cannot read falls back to the draw-order text, cut at the budget and
// said so.
func TestPDFFallbackTextIsCutAndSaid(t *testing.T) {
	doc := buildPDF(simpleFont(), []string{"Tz BT /F1 9 Tf 40 700 Td (" + strings.Repeat("fallback ", 20) + ") Tj ET"})
	r, pages, err := openPDF(doc, &pdf.Limits{Bytes: maxPDFInflate, Deadline: time.Now().Add(pdfTimeout)})
	if err != nil || pages != 1 {
		t.Fatal(pages, err)
	}
	if text, short, err := pageText(r, 1, 1000); err != nil || short != "" || !strings.Contains(text, "fallback fallback") {
		t.Fatalf("whole: %q %q %v", text, short, err)
	}
	if text, short, err := pageText(r, 1, 30); err != nil || short != textBudget || len(text) > 30 || !strings.Contains(text, "fallback") {
		t.Fatalf("cut: %q %q %v", text, short, err)
	}
}

// Statements in the eval corpus that read as no text at all (CE-16314): a PDF inside a signature
// envelope (bytes before %PDF- and after %%EOF), and a writer that puts a space after the header and
// after startxref («%PDF-1.2 », «startxref »).
func TestPDFTextOfAnEnvelopedOrSpacedPDF(t *testing.T) {
	rows := statementRows(1, 12)
	page := statementPage(rows[0], 1, false, pdfLiteral, simpleWidth)
	plain := buildPDF(simpleFont(), []string{page})
	cases := map[string][]byte{
		"signature envelope": append(append([]byte("0\x82\x05\x01\x06\t*\x86H\x86\xf7\r\x01\x07\x02 signed data "), plain...),
			[]byte("\n\x00\x01trailing signature bytes")...),
		"spaces after the header and startxref": bytes.Replace(bytes.Replace(plain, []byte("%PDF-1.4\n"), []byte("%PDF-1.2 \n"), 1),
			[]byte("startxref\n"), []byte("startxref \n"), 1),
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			text, cut, unread := pdfText(body)
			if cut || unread != "" {
				t.Fatal(cut, unread)
			}
			checkStatement(t, text, rows[:1])
		})
	}
}
