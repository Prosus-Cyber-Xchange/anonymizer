package fileanalysis_test

import (
	"os"
	"strings"
	"testing"

	"github.com/Prosus-Cyber-Xchange/anonymizer/internal/fileanalysis"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestExtract_PlainText(t *testing.T) {
	t.Parallel()

	text, err := fileanalysis.Extract(strings.NewReader("hello world"), "text/plain")
	require.NoError(t, err)
	assert.Equal(t, "hello world", text)
}

func TestExtract_TextWithCharsetParam(t *testing.T) {
	t.Parallel()

	text, err := fileanalysis.Extract(strings.NewReader("hello"), "text/plain; charset=utf-8")
	require.NoError(t, err)
	assert.Equal(t, "hello", text)
}

func TestExtract_CSV(t *testing.T) {
	t.Parallel()

	text, err := fileanalysis.Extract(strings.NewReader("name,email\nAlice,alice@example.com"), "text/csv")
	require.NoError(t, err)
	assert.Contains(t, text, "alice@example.com")
}

func TestExtract_PDF(t *testing.T) {
	t.Parallel()

	f, err := os.Open("testdata/sample.pdf")
	require.NoError(t, err)
	defer f.Close()

	text, err := fileanalysis.Extract(f, "application/pdf")
	require.NoError(t, err)
	assert.Contains(t, text, "123.456.789-09")
	assert.Contains(t, text, "user@example.com")
}

func TestExtract_PDFInvalidBytes(t *testing.T) {
	t.Parallel()

	_, err := fileanalysis.Extract(strings.NewReader("not a pdf"), "application/pdf")
	assert.Error(t, err)
}

func TestExtract_DOCX(t *testing.T) {
	t.Parallel()

	f, err := os.Open("testdata/sample.docx")
	require.NoError(t, err)
	defer f.Close()

	text, err := fileanalysis.Extract(f, "application/vnd.openxmlformats-officedocument.wordprocessingml.document")
	require.NoError(t, err)
	assert.Contains(t, text, "123.456.789-09")
	assert.Contains(t, text, "user@example.com")
}

func TestExtract_PPTX(t *testing.T) {
	t.Parallel()

	f, err := os.Open("testdata/sample.pptx")
	require.NoError(t, err)
	defer f.Close()

	text, err := fileanalysis.Extract(f, "application/vnd.openxmlformats-officedocument.presentationml.presentation")
	require.NoError(t, err)
	assert.Contains(t, text, "123.456.789-09")
	assert.Contains(t, text, "user@example.com")
}

func TestExtract_UnsupportedFormat(t *testing.T) {
	t.Parallel()

	_, err := fileanalysis.Extract(strings.NewReader("<html>"), "text/html")
	assert.ErrorIs(t, err, fileanalysis.ErrUnsupportedFormat)
}
