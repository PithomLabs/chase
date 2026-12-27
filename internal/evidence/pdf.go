package evidence

import "github.com/pithomlabs/chase/internal/pdftext"

// BuildPDF and ExtractPages are re-exported so the evidence package keeps one
// public surface while providers use the same page-preserving implementation.
func BuildPDF(title string, pages []string) []byte { return pdftext.BuildPDF(title, pages) }

func ExtractPages(raw []byte) ([]string, error) { return pdftext.ExtractPages(raw) }
