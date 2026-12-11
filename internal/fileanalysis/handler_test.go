package fileanalysis

import (
	"encoding/base64"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestDecodeContent_Raw(t *testing.T) {
	t.Parallel()

	got, err := decodeContent("hello world", "")
	require.NoError(t, err)
	assert.Equal(t, []byte("hello world"), got)
}

func TestDecodeContent_Base64(t *testing.T) {
	t.Parallel()

	input := base64.StdEncoding.EncodeToString([]byte("hello world"))
	got, err := decodeContent(input, "base64")
	require.NoError(t, err)
	assert.Equal(t, []byte("hello world"), got)
}

func TestDecodeContent_Base64Invalid(t *testing.T) {
	t.Parallel()

	_, err := decodeContent("not-valid-base64!", "base64")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "not valid base64")
}

func TestDecodeContent_UnsupportedEncoding(t *testing.T) {
	t.Parallel()

	_, err := decodeContent("whatever", "gzip")
	require.Error(t, err)
	assert.Contains(t, err.Error(), "unsupported content_encoding")
}
