package specifications

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"os"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

type fileAnalyzeResponse struct {
	Status           string   `json:"status"`
	DetectedEntities []string `json:"detected_entities"`
	PIIEntities      []string `json:"pii_entities"`
	ContentSHA256    string   `json:"content_sha256"`
	MIMEType         string   `json:"mime_type"`
}

type fileAnalyzeErrorResponse struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}

// FileAnalyzeTextPlainSuccess detects CPF and EMAIL in plain-text content.
func FileAnalyzeTextPlainSuccess(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		body := fileAnalyzeBody("Customer CPF: 123.456.789-09 email: user@example.com", "text/plain", "CPF_NUMBER", "EMAIL")

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		result := decodeFileAnalyze(t, resp.Body)
		assert.Equal(t, "ANALYZED", result.Status)
		assert.Equal(t, "text/plain", result.MIMEType)
		assert.NotEmpty(t, result.ContentSHA256)
		assert.Contains(t, result.DetectedEntities, "CPF_NUMBER")
		assert.Contains(t, result.DetectedEntities, "EMAIL")
		assert.Equal(t, result.DetectedEntities, result.PIIEntities)
	}
}

// FileAnalyzeNoPIIFound returns an empty detected entity list.
func FileAnalyzeNoPIIFound(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		body := fileAnalyzeBody("Hello world, nothing sensitive here.", "text/plain", "EMAIL")

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		result := decodeFileAnalyze(t, resp.Body)
		assert.Empty(t, result.DetectedEntities)
	}
}

// FileAnalyzeCSV detects entities in CSV content.
func FileAnalyzeCSV(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		body := fileAnalyzeBody("name,email,cpf\nAlice,alice@example.com,123.456.789-09", "text/csv", "CPF_NUMBER", "EMAIL")

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		result := decodeFileAnalyze(t, resp.Body)
		assert.Contains(t, result.DetectedEntities, "EMAIL")
	}
}

// FileAnalyzePDF detects entities in a base64-encoded PDF document.
func FileAnalyzePDF(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		content, err := loadTestdata("sample.pdf")
		if err != nil {
			t.Skip("sample.pdf not available in e2e context")
		}
		body := fileAnalyzeBase64Body(content, "application/pdf", "CPF_NUMBER", "EMAIL")

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		result := decodeFileAnalyze(t, resp.Body)
		assert.Contains(t, result.DetectedEntities, "CPF_NUMBER")
		assert.Contains(t, result.DetectedEntities, "EMAIL")
	}
}

// FileAnalyzeDOCX detects entities in a base64-encoded DOCX document.
func FileAnalyzeDOCX(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		content, err := loadTestdata("sample.docx")
		if err != nil {
			t.Skip("sample.docx not available in e2e context")
		}
		body := fileAnalyzeBase64Body(content, "application/vnd.openxmlformats-officedocument.wordprocessingml.document", "CPF_NUMBER", "EMAIL")

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		result := decodeFileAnalyze(t, resp.Body)
		assert.Contains(t, result.DetectedEntities, "CPF_NUMBER")
		assert.Contains(t, result.DetectedEntities, "EMAIL")
	}
}

// FileAnalyzePPTX detects entities in a base64-encoded PPTX document.
func FileAnalyzePPTX(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		content, err := loadTestdata("sample.pptx")
		if err != nil {
			t.Skip("sample.pptx not available in e2e context")
		}
		body := fileAnalyzeBase64Body(content, "application/vnd.openxmlformats-officedocument.presentationml.presentation", "CPF_NUMBER", "EMAIL")

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusOK, resp.StatusCode)

		result := decodeFileAnalyze(t, resp.Body)
		assert.Contains(t, result.DetectedEntities, "CPF_NUMBER")
		assert.Contains(t, result.DetectedEntities, "EMAIL")
	}
}

// FileAnalyzeUnsupportedFormat returns 422 for a MIME type outside the allowlist.
func FileAnalyzeUnsupportedFormat(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		body := fileAnalyzeBody("<html>not a supported format</html>", "text/html", "EMAIL")

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusUnprocessableEntity, resp.StatusCode)

		result := decodeFileAnalyzeError(t, resp.Body)
		assert.Equal(t, "UNSUPPORTED_FORMAT", result.Code)
	}
}

// FileAnalyzeMissingEntities returns 400 when the entities list is empty.
func FileAnalyzeMissingEntities(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		body := `{"content":"hello","mime_type":"text/plain","entities":[]}`

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

		result := decodeFileAnalyzeError(t, resp.Body)
		assert.Equal(t, "INVALID_SETTINGS", result.Code)
	}
}

// FileAnalyzeHashMismatch returns 400 when the declared sha256 does not match.
func FileAnalyzeHashMismatch(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		body := `{"content":"hello","mime_type":"text/plain","sha256":"deadbeef","entities":[{"name":"EMAIL","redaction":{"replacement":"<X>"}}]}`

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

		result := decodeFileAnalyzeError(t, resp.Body)
		assert.Equal(t, "HASH_MISMATCH", result.Code)
	}
}

// FileAnalyzeMissingMIMEType returns 400 when mime_type is absent.
func FileAnalyzeMissingMIMEType(api AnonymizerClient) func(t *testing.T) {
	return func(t *testing.T) {
		body := `{"content":"hello","entities":[{"name":"EMAIL","redaction":{"replacement":"<X>"}}]}`

		resp, err := api.AnalyzeFile(context.Background(), body, jsonHeaders())
		require.NoError(t, err)
		assert.Equal(t, http.StatusBadRequest, resp.StatusCode)

		result := decodeFileAnalyzeError(t, resp.Body)
		assert.Equal(t, "INVALID_REQUEST", result.Code)
	}
}

func decodeFileAnalyze(t *testing.T, body string) fileAnalyzeResponse {
	t.Helper()
	var r fileAnalyzeResponse
	require.NoError(t, json.Unmarshal([]byte(body), &r))
	return r
}

func decodeFileAnalyzeError(t *testing.T, body string) fileAnalyzeErrorResponse {
	t.Helper()
	var r fileAnalyzeErrorResponse
	require.NoError(t, json.Unmarshal([]byte(body), &r))
	return r
}

// fileAnalyzeBody builds a JSON request body for the file analysis endpoint.
func fileAnalyzeBody(content, mimeType string, entityNames ...string) string {
	return fmt.Sprintf(`{"content":%q,"mime_type":%q,"entities":[%s]}`,
		content, mimeType, fileAnalyzeEntities(entityNames))
}

// fileAnalyzeBase64Body builds a JSON request body for binary content,
// sending the raw bytes base64-encoded with content_encoding set to "base64".
func fileAnalyzeBase64Body(content []byte, mimeType string, entityNames ...string) string {
	return fmt.Sprintf(`{"content":%q,"content_encoding":"base64","mime_type":%q,"entities":[%s]}`,
		base64.StdEncoding.EncodeToString(content), mimeType, fileAnalyzeEntities(entityNames))
}

func fileAnalyzeEntities(entityNames []string) string {
	entities := ""
	for i, name := range entityNames {
		if i > 0 {
			entities += ","
		}
		entities += fmt.Sprintf(`{"name":%q,"redaction":{"replacement":"<%s_REDACTED>"}}`, name, name)
	}
	return entities
}

// loadTestdata reads a file from the fileanalysis testdata directory, trying
// both the e2e-relative and repo-root-relative paths.
func loadTestdata(name string) ([]byte, error) {
	for _, base := range []string{"../internal/fileanalysis/testdata", "internal/fileanalysis/testdata"} {
		data, err := os.ReadFile(base + "/" + name)
		if err == nil {
			return data, nil
		}
	}
	return nil, fmt.Errorf("testdata/%s not found", name)
}
