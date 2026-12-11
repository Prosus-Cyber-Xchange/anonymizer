package fileanalysis

import "errors"

// Sentinel errors returned by the file extractors.
var (
	// ErrUnsupportedFormat is returned when the MIME type is not in the allowlist.
	ErrUnsupportedFormat = errors.New("unsupported file format")
	// ErrHashMismatch is returned when the declared sha256 does not match the content.
	ErrHashMismatch = errors.New("file hash does not match declared sha256")
)
