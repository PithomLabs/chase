// Package pdftext handles CHASE's text-native PDF generation and page-preserving
// extraction. It deliberately does not perform OCR.
package pdftext

import (
	"bytes"
	"compress/zlib"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
)

// BuildPDF creates a small text-native PDF with one page per string in pages.
// It is intentionally simple: Helvetica text operators only, no images/OCR.
func BuildPDF(title string, pages []string) []byte {
	if len(pages) == 0 {
		pages = []string{title}
	}
	var objs []string
	add := func(body string) int {
		objs = append(objs, body)
		return len(objs)
	}
	fontID := add("<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>")
	pageIDs := make([]int, 0, len(pages))
	for _, page := range pages {
		var sb strings.Builder
		sb.WriteString("BT\n/F1 11 Tf\n72 740 Td\n")
		lines := strings.Split(page, "\n")
		for i, line := range lines {
			if i > 0 {
				sb.WriteString("0 -14 Td\n")
			}
			sb.WriteString("(")
			sb.WriteString(escapePDFText(line))
			sb.WriteString(") Tj\n")
		}
		sb.WriteString("ET\n")
		content := sb.String()
		contentID := add(fmt.Sprintf("<< /Length %d >>\nstream\n%sendstream", len(content), content))
		pageID := add(fmt.Sprintf("<< /Type /Page /Parent 0 0 R /MediaBox [0 0 612 792] /Resources << /Font << /F1 %d 0 R >> >> /Contents %d 0 R >>", fontID, contentID))
		pageIDs = append(pageIDs, pageID)
	}
	pagesID := len(objs) + 1
	for _, id := range pageIDs {
		idx := id - 1
		objs[idx] = strings.Replace(objs[idx], "/Parent 0 0 R", fmt.Sprintf("/Parent %d 0 R", pagesID), 1)
	}
	kids := make([]string, len(pageIDs))
	for i, id := range pageIDs {
		kids[i] = fmt.Sprintf("%d 0 R", id)
	}
	add(fmt.Sprintf("<< /Type /Pages /Kids [%s] /Count %d >>", strings.Join(kids, " "), len(pageIDs)))
	catalogID := add(fmt.Sprintf("<< /Type /Catalog /Pages %d 0 R >>", pagesID))
	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, len(objs))
	for i, body := range objs {
		offsets[i] = out.Len()
		fmt.Fprintf(&out, "%d 0 obj\n%s\nendobj\n", i+1, body)
	}
	xref := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n0000000000 65535 f \n", len(objs)+1)
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root %d 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(objs)+1, catalogID, xref)
	return out.Bytes()
}

func escapePDFText(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "(", `\(`)
	s = strings.ReplaceAll(s, ")", `\)`)
	return s
}

var (
	objRe      = regexp.MustCompile(`(?s)(\d+)\s+0\s+obj\b(.*?)endobj`)
	pageRe     = regexp.MustCompile(`/Type\s*/Page\b`)
	contentsRe = regexp.MustCompile(`/Contents\s+(\d+)\s+0\s+R`)
	streamRe   = regexp.MustCompile(`(?s)stream\r?\n(.*?)\r?\nendstream`)
)

// ExtractPages returns text per page for simple text-native PDFs (uncompressed
// or FlateDecode content streams with literal Tj/TJ strings). It fails closed
// on unparseable/non-text PDFs rather than inventing content.
func ExtractPages(raw []byte) ([]string, error) {
	if !bytes.HasPrefix(bytes.TrimSpace(raw), []byte("%PDF-")) {
		return nil, errors.New("evidence: not a PDF")
	}
	objects := map[int]string{}
	for _, m := range objRe.FindAllSubmatch(raw, -1) {
		id, err := strconv.Atoi(string(m[1]))
		if err != nil {
			continue
		}
		objects[id] = string(m[2])
	}
	type pageRef struct{ contentID int }
	var pages []pageRef
	for id := 1; id <= len(objects); id++ {
		body, ok := objects[id]
		if !ok {
			continue
		}
		if !pageRe.MatchString(body) || strings.Contains(body, "/Type /Pages") {
			continue
		}
		cm := contentsRe.FindStringSubmatch(body)
		if cm == nil {
			continue
		}
		cid, _ := strconv.Atoi(cm[1])
		pages = append(pages, pageRef{contentID: cid})
	}
	if len(pages) == 0 {
		return nil, errors.New("evidence: PDF has no text page content")
	}
	out := make([]string, 0, len(pages))
	for _, p := range pages {
		body, ok := objects[p.contentID]
		if !ok {
			return nil, fmt.Errorf("evidence: PDF content object %d missing", p.contentID)
		}
		stream := body
		if sm := streamRe.FindStringSubmatch(body); sm != nil {
			stream = sm[1]
		}
		if strings.Contains(body, "/FlateDecode") {
			zr, err := zlib.NewReader(strings.NewReader(stream))
			if err != nil {
				return nil, fmt.Errorf("evidence: PDF stream inflate: %w", err)
			}
			inflated, err := io.ReadAll(io.LimitReader(zr, 4<<20))
			_ = zr.Close()
			if err != nil {
				return nil, fmt.Errorf("evidence: PDF stream read: %w", err)
			}
			stream = string(inflated)
		}
		text, err := extractShowStrings(stream)
		if err != nil {
			return nil, err
		}
		out = append(out, text)
	}
	return out, nil
}

var (
	showRe = regexp.MustCompile(`(?s)\((.*?)\)\s*Tj`)
	arrRe  = regexp.MustCompile(`(?s)\[(.*?)\]\s*TJ`)
	strRe  = regexp.MustCompile(`\((.*?)\)`)
)

func extractShowStrings(stream string) (string, error) {
	var parts []string
	for _, m := range showRe.FindAllStringSubmatch(stream, -1) {
		parts = append(parts, unescapePDF(m[1]))
	}
	for _, m := range arrRe.FindAllStringSubmatch(stream, -1) {
		var line strings.Builder
		for _, s := range strRe.FindAllStringSubmatch(m[1], -1) {
			line.WriteString(unescapePDF(s[1]))
		}
		if line.Len() > 0 {
			parts = append(parts, line.String())
		}
	}
	if len(parts) == 0 {
		return "", nil
	}
	return strings.Join(parts, "\n"), nil
}

func unescapePDF(s string) string {
	s = strings.ReplaceAll(s, `\(`, "(")
	s = strings.ReplaceAll(s, `\)`, ")")
	s = strings.ReplaceAll(s, `\\`, `\`)
	return s
}

// Normalize collapses whitespace for deterministic passage checks.
func Normalize(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

// VerifyPassage proves the claimed passage exists on the claimed page, and
// that the claimed section (when supplied) is present on that same page.
func VerifyPassage(pages []string, page int, section, passage string) error {
	if page < 1 || page > len(pages) {
		return fmt.Errorf("pdftext: page %d out of range (pages=%d)", page, len(pages))
	}
	pageText := Normalize(pages[page-1])
	want := Normalize(passage)
	if want == "" {
		return errors.New("pdftext: empty passage")
	}
	if !strings.Contains(pageText, want) {
		return fmt.Errorf("pdftext: passage not found on page %d", page)
	}
	if strings.TrimSpace(section) != "" && !strings.Contains(pageText, Normalize(section)) {
		return fmt.Errorf("pdftext: section %q not found on page %d", section, page)
	}
	return nil
}
