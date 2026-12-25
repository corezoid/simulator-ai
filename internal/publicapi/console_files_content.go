package publicapi

import (
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"strings"
	"unicode/utf8"
)

// What attachment_read gives the model of a file (legacy readAttachment, and more): a text file's
// text; an image itself, as an MCP image block, up to MaxInlineBytes; the text of a PDF, a .docx or
// a .xlsx, taken out without converters, and of a scanned PDF its page images; of any other file
// its type and size. Hermes passes image blocks to the model and nothing else binary (an embedded
// PDF it parks in a file the agent cannot read), so documents become text and images.

// MaxInlineBytes bounds an image sent along as a content block; maxPageImages the pages of a scan
// (Hermes passes up to four images of one tool result to the model).
const (
	MaxInlineBytes = 5 << 20
	maxPageImages  = 4
)

const (
	docxType = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	xlsxType = "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"
)

var inlineImages = map[string]bool{"image/png": true, "image/jpeg": true, "image/gif": true, "image/webp": true}

func readContent(name string, offset int, resp *http.Response) (AttachmentContent, error) {
	out := AttachmentContent{FileName: name, ContentType: resp.Header.Get("Content-Type"), Size: resp.ContentLength}
	media, _, _ := mime.ParseMediaType(out.ContentType)
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadBytes+1))
	if err != nil {
		return AttachmentContent{}, errors.New("cannot read the file")
	}
	out.Size, out.SizeAtLeast = min(int64(len(body)), maxDownloadBytes), len(body) > maxDownloadBytes
	whole := !out.SizeAtLeast
	var text string
	switch kind := kindOf(media, body); {
	case textual(out.ContentType):
		if text, out.Truncated = fileText(body); !utf8.ValidString(text) {
			out.Kind, out.Binary = "binary", true
			text = ""
		} else {
			out.Kind = "text"
		}
	case kind == "image":
		out.Kind = "image"
		out.Inline, out.TooLarge = whole && len(body) <= MaxInlineBytes, !whole || len(body) > MaxInlineBytes
		if out.Inline {
			out.ContentType, out.Data = imageType(body), body
		}
	case kind == "pdf" && whole:
		// Hermes hands the model an image block, never a PDF one: a PDF is its text, and a scan
		// without text its page images.
		out.Kind, out.ContentType = "pdf", "application/pdf"
		text, out.Truncated, out.Note = pdfText(body)
		if text == "" {
			out.Pages = scanPages(body, maxPageImages)
			out.Inline, out.Scanned = len(out.Pages) > 0, out.Note == ""
		}
	case (kind == "docx" || kind == "xlsx") && whole:
		t, cut, err := officeText(kind, body)
		if err != nil {
			out.Kind, out.Binary = "binary", true
			break
		}
		out.Kind, text, out.Truncated = kind, t, cut
	default:
		out.Kind, out.Binary = "binary", true
	}
	if err := out.part(text, offset); err != nil {
		return AttachmentContent{}, err
	}
	return out, nil
}

// fileText is a text file's text with its line ends made \n (a lone \r is one too), and whether
// the download stopped short of its end. Text that is not UTF-8 within its first part is binary;
// a bad byte further on becomes U+FFFD.
func fileText(body []byte) (string, bool) {
	cut := len(body) > maxDownloadBytes
	if cut {
		body = body[:maxDownloadBytes]
		for i := 0; i < 3 && !utf8.Valid(body); i++ {
			body = body[:len(body)-1] // the cut may split the last character
		}
	}
	head := body[:min(len(body), maxReadText)]
	for i := 0; i < 3 && len(head) < len(body) && !utf8.Valid(head); i++ {
		head = head[:len(head)-1]
	}
	if !utf8.Valid(head) {
		return string(head), cut // not UTF-8: the caller sees it invalid
	}
	return lineEnds.Replace(strings.ToValidUTF8(string(body), "\uFFFD")), cut
}

var lineEnds = strings.NewReplacer("\r\n", "\n", "\r", "\n")

// part answers the text from offset (a byte; inside a character, from the next one) on, at most
// maxReadText: up to the last line end in it unless that would leave less than half, else on a
// character boundary, with NextOffset to read on. An offset at or past the end is an error.
func (a *AttachmentContent) part(text string, offset int) error {
	a.TextLength = len(text)
	if offset == 0 && text == "" {
		return nil
	}
	for offset < len(text) && !utf8.RuneStart(text[offset]) {
		offset++
	}
	if offset >= len(text) {
		return fmt.Errorf("offset %d is past the end of the text (%d bytes)", offset, len(text))
	}
	rest := text[offset:]
	if len(rest) > maxReadText {
		cut := maxReadText
		for cut > 0 && !utf8.RuneStart(rest[cut]) {
			cut--
		}
		if line := strings.LastIndexByte(rest[:cut], '\n'); line+1 >= cut/2 {
			cut = line + 1
		}
		rest, a.HasMore, a.NextOffset = rest[:cut], true, offset+cut
	}
	a.Text, a.Offset = rest, offset
	return nil
}

// kindOf names the file by its declared type, else by its first bytes (a store may answer
// application/octet-stream); an Office file is told apart by the parts inside its zip.
func kindOf(media string, body []byte) string {
	sniffed, _, _ := mime.ParseMediaType(http.DetectContentType(body))
	switch {
	// An image is one by its bytes too: a declared image/png that is not one is no image block.
	case inlineImages[sniffed] && (inlineImages[media] || media == "application/octet-stream" || media == ""):
		return "image"
	case media == "application/pdf" || sniffed == "application/pdf":
		return "pdf"
	case media == docxType:
		return "docx"
	case media == xlsxType:
		return "xlsx"
	case sniffed == "application/zip":
		return officeKind(body)
	}
	return "binary"
}

// imageType is the type the image's bytes say it is.
func imageType(body []byte) string {
	sniffed, _, _ := mime.ParseMediaType(http.DetectContentType(body))
	return sniffed
}

// AttachmentNote is the line the image blocks go with, what the model is told when nothing of the
// file could be sent, and, after a part of a longer text, to keep what it needs of it: Hermes
// compresses a long dialog and leaves a few thousand characters of each part, so an agent that wrote
// nothing down went back to the file after every compression (prod 2026-12-25: 10 reads of one file and
// 5 compressions in one turn).
func (a AttachmentContent) AttachmentNote() string {
	var note string
	switch {
	case a.Inline && a.Kind == "image":
		note = fmt.Sprintf("Image %q (%s, %d bytes) follows as an image block.", a.FileName, a.ContentType, a.Size)
	case a.Inline:
		why := "The PDF has no text layer (a scan)"
		if a.Note != "" {
			why = strings.ToUpper(a.Note[:1]) + a.Note[1:]
		}
		note = fmt.Sprintf("%s: its first %d page images follow as image blocks.", why, len(a.Pages))
	case a.TooLarge:
		note = fmt.Sprintf("The image is larger than the %d MiB inline limit, so it is not sent: ask the user to open it in Simulator or to share a smaller one.", MaxInlineBytes>>20)
	case a.Kind == "pdf" && a.Text == "":
		why := "The PDF has no text layer (a scan) and its pages are not JPEG images that can be sent"
		if a.Note != "" {
			why = strings.ToUpper(a.Note[:1]) + a.Note[1:]
		}
		note = why + ", so its content is not available: ask the user for a text version or to describe it."
	case a.HasMore:
		note = fmt.Sprintf("This is bytes %d–%d of %d. Before the next part (offset %d) write down what the task needs from this one: "+
			"a long dialog drops the text of the parts read earlier.", a.Offset, a.NextOffset, a.TextLength, a.NextOffset)
	}
	return note
}
