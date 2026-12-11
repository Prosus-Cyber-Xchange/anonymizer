package fileanalysis

import "strings"

// maxFileBytes is the maximum content size accepted for analysis — 20 MB.
const maxFileBytes = 20 * 1024 * 1024

// MIME types for Office Open XML formats.
const (
	mimeDocx = "application/vnd.openxmlformats-officedocument.wordprocessingml.document"
	mimePptx = "application/vnd.openxmlformats-officedocument.presentationml.presentation"
)

// allowedMIMETypes is the explicit allowlist of accepted MIME types.
var allowedMIMETypes = map[string]bool{
	"text/plain":      true,
	"text/csv":        true,
	"application/pdf": true,
	mimeDocx:          true,
	mimePptx:          true,
}

// normalizeMIME strips parameters such as "; charset=utf-8".
func normalizeMIME(mimeType string) string {
	base, _, _ := strings.Cut(mimeType, ";")
	return strings.TrimSpace(base)
}
