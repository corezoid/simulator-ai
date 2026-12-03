package publicapi

import (
	"bytes"
	"errors"
	"fmt"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/corezoid/simulator-ai/internal/third_party/pdf"
)

// The text of a PDF, read by the pure-Go parser forked into internal/third_party/pdf with limits:
// every byte any stream filter layer produces counts against maxPDFInflate for the whole file, and
// every stream read and every read of the file checks the deadline, so a filter bomb or a parse
// that would not end stops where the limit is, wherever the PDF hides it. Text is read page by
// page, at most maxPDFPages pages and maxDocText of text.

const (
	maxPDFTextBytes = 10 << 20 // a larger PDF is not parsed for its text
	maxPDFInflate   = 32 << 20 // all of its streams decoded together (the tokenizer allocates ~10x)
	maxPDFPages     = 200
)

var (
	pagesRead  = fmt.Sprintf("only the first %d pages are read", maxPDFPages)
	textBudget = fmt.Sprintf("its text is read up to %d MiB", maxDocText>>20)
)

// pdfTimeout bounds the parse; a variable so a test can shorten it.
var pdfTimeout = 10 * time.Second

// pdfText is the PDF's text laid out page by page (layoutPage), pages apart by a blank line; cut
// when pages or text were left unread (past maxPDFPages or maxDocText); unread says why the text
// stopped short or was not read ("" with no text and no reason: the PDF is a scan).
func pdfText(body []byte) (text string, cut bool, unread string) {
	if len(body) > maxPDFTextBytes {
		return "", false, "the PDF is larger than 10 MiB, so its text is not read"
	}
	if i := bytes.Index(body[:min(len(body), 1024)], []byte("%PDF-")); i > 0 {
		if j := bytes.LastIndex(body, []byte("%%EOF")); j > i {
			body = body[i : j+5] // a PDF inside a signature envelope (CMS): the PDF itself
		}
	}
	limits := &pdf.Limits{Bytes: maxPDFInflate, Deadline: time.Now().Add(pdfTimeout)}
	r, pages, err := openPDF(body, limits)
	if err != nil {
		return "", false, limitReason(err)
	}
	if pages > maxPDFPages {
		pages, cut, unread = maxPDFPages, true, pagesRead
	}
	var b strings.Builder
	for i := 1; i <= pages; i++ {
		t, short, err := pageText(r, i, maxDocText-b.Len())
		if errors.Is(err, pdf.ErrLimit) {
			cut, unread = true, limitReason(err)
			break
		}
		if strings.TrimSpace(t) != "" {
			if b.Len() > 0 {
				b.WriteString("\n\n")
			}
			b.WriteString(strings.TrimRight(strings.TrimLeft(t, "\n"), " \n")) // the first line keeps its indent
		}
		if short != "" {
			cut, unread = true, short
		}
		if b.Len() > maxDocText || short == textBudget {
			cut, unread = true, textBudget
			break
		}
	}
	if b.Len() == 0 && unread == pagesRead {
		return "", false, "" // a scan longer than the pages read: no text either way
	}
	return strings.ToValidUTF8(b.String(), ""), cut, unread
}

// openPDF opens the file within the limits and counts its pages; a malformed
// file is an error, never a panic: the page tree is resolved here, under recover.
func openPDF(body []byte, limits *pdf.Limits) (r *pdf.Reader, pages int, err error) {
	defer func() {
		if x := recover(); x != nil {
			r, pages, err = nil, 0, panicError(x)
		}
	}()
	if r, err = pdf.NewReaderLimited(deadlineReader{bytes.NewReader(body), limits}, int64(len(body)), limits); err != nil {
		return nil, 0, err
	}
	return r, r.NumPage(), nil
}

// pageText is one page's text, at most about limit bytes, laid out by its glyphs' positions, else
// (no glyphs placed) the text in the order it is drawn; short says why the page's text stops
// short (textBudget, or more glyphs than are read). A page that cannot be read gives none, and a
// spent limit stops.
func pageText(r *pdf.Reader, i, limit int) (text, short string, err error) {
	defer func() {
		if x := recover(); x != nil {
			text, short, err = "", "", panicError(x)
		}
	}()
	p := r.Page(i)
	if p.V.IsNull() {
		return "", "", nil
	}
	glyphs, err := p.Glyphs()
	if errors.Is(err, pdf.ErrLimit) {
		return "", "", err
	}
	if len(glyphs) >= pdf.MaxPageGlyphs {
		short = fmt.Sprintf("page %d has more than %d characters: the rest of it is not read", i, pdf.MaxPageGlyphs)
	}
	text, cut := layoutPage(glyphs, limit)
	if cut {
		short = textBudget
	}
	if text != "" || err == nil && len(glyphs) > 0 {
		return text, short, nil
	}
	text, err = p.GetPlainText(nil)
	if err != nil && !errors.Is(err, pdf.ErrLimit) {
		return "", "", nil // a malformed page: the next one may still read
	}
	if len(text) > limit {
		end := max(limit, 0)
		for end > 0 && !utf8.RuneStart(text[end]) {
			end--
		}
		text, short = text[:end], textBudget
	}
	return text, short, err
}

func panicError(x any) error {
	if e, ok := x.(error); ok {
		return e
	}
	return errors.New("malformed PDF")
}

func limitReason(err error) string {
	if errors.Is(err, pdf.ErrLimit) {
		return "the PDF's streams unpack past 32 MiB or reading it took too long, so its text is not read further"
	}
	return ""
}

// deadlineReader checks the deadline on every read of the file, so the parser's own loops over the
// file (not only its streams) stop too.
type deadlineReader struct {
	r      *bytes.Reader
	limits *pdf.Limits
}

func (d deadlineReader) ReadAt(p []byte, off int64) (int, error) {
	if !d.limits.Deadline.IsZero() && time.Now().After(d.limits.Deadline) {
		panic(pdf.ErrLimit)
	}
	return d.r.ReadAt(p, off)
}
