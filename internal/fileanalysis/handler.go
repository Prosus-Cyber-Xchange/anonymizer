package fileanalysis

import (
	"bytes"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/Prosus-Cyber-Xchange/anonymizer/internal/monitoring"
	"github.com/Prosus-Cyber-Xchange/anonymizer/pkg/config"
	"github.com/Prosus-Cyber-Xchange/anonymizer/pkg/privacy"

	"github.com/Prosus-Cyber-Xchange/leakspok/pattern"
)

// Content encodings accepted by the analyze endpoint.
const (
	contentEncodingRaw    = "" // text content sent as-is (UTF-8)
	contentEncodingBase64 = "base64"
)

// AnalyzeRequest is the JSON body for POST /api/v1/files/analyze.
// Content holds the raw file bytes as a UTF-8 string, or base64 when
// ContentEncoding is "base64" (required for binary formats like PDF).
type AnalyzeRequest struct {
	Content         string                   `json:"content"`
	ContentEncoding string                   `json:"content_encoding,omitempty"`
	MIMEType        string                   `json:"mime_type"`
	SHA256          string                   `json:"sha256,omitempty"`
	Entities        []privacy.EntitySettings `json:"entities"`
}

// AnalyzeResponse is returned by POST /api/v1/files/analyze.
// It reports the entities detected in the file; it does not return the
// anonymized content.
type AnalyzeResponse struct {
	Status           string   `json:"status"`
	DetectedEntities []string `json:"detected_entities"`
	PIIEntities      []string `json:"pii_entities"`
	ContentSHA256    string   `json:"content_sha256"`
	MIMEType         string   `json:"mime_type"`
}

type errorResponse struct {
	Code  string `json:"code"`
	Error string `json:"error"`
}

// Handler implements POST /api/v1/files/analyze.
type Handler struct {
	privacyService   *privacy.Service
	globalExceptions []privacy.ExceptionSettings
	logger           *slog.Logger
}

// NewHandler creates a file analysis handler that detects PII in documents.
func NewHandler(svc *privacy.Service, globalExceptions []privacy.ExceptionSettings, logger *slog.Logger) *Handler {
	return &Handler{
		privacyService:   svc,
		globalExceptions: globalExceptions,
		logger:           logger,
	}
}

// ServeHTTP extracts the text content of the uploaded document and reports
// which entities were detected. It never returns anonymized content.
func (h *Handler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	span, ctx := monitoring.StartSpan(r.Context(), "file_analysis_request")
	defer span.Finish()

	var req AnalyzeRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, maxFileBytes+4096)).Decode(&req); err != nil {
		h.logger.WarnContext(ctx, "Failed to decode request body", slog.String("error", err.Error()))
		respondError(w, http.StatusBadRequest, "INVALID_REQUEST", "request body is not valid JSON")
		return
	}
	defer r.Body.Close()

	if req.MIMEType == "" {
		respondError(w, http.StatusBadRequest, "INVALID_REQUEST", "mime_type is required")
		return
	}

	if len(req.Entities) == 0 {
		respondError(w, http.StatusBadRequest, "INVALID_SETTINGS", "entities field cannot be empty or null")
		return
	}

	if !allowedMIMETypes[normalizeMIME(req.MIMEType)] {
		respondError(w, http.StatusUnprocessableEntity, "UNSUPPORTED_FORMAT",
			fmt.Sprintf("mime type %q is not supported", req.MIMEType))
		return
	}

	content, err := decodeContent(req.Content, req.ContentEncoding)
	if err != nil {
		respondError(w, http.StatusBadRequest, "INVALID_REQUEST", err.Error())
		return
	}
	monitoring.SetTag(span, "file_analysis.content_size", len(content))

	// Compute hash once; validate if declared, always include in response.
	// The hash is computed over the original (decoded) bytes.
	sum := sha256.Sum256(content)
	contentHash := hex.EncodeToString(sum[:])

	if req.SHA256 != "" && !strings.EqualFold(contentHash, req.SHA256) {
		h.logger.WarnContext(ctx, "Hash mismatch", slog.String("declared", req.SHA256))
		monitoring.SetTag(span, "file_analysis.hash_mismatch", true)
		respondError(w, http.StatusBadRequest, "HASH_MISMATCH", "declared sha256 does not match content")
		return
	}

	// Extract is called only after the MIME allowlist check, so ErrUnsupportedFormat
	// cannot occur here and does not need a separate guard.
	text, err := Extract(bytes.NewReader(content), req.MIMEType)
	if err != nil {
		h.logger.ErrorContext(ctx, "Failed to extract text from file", slog.String("error", err.Error()))
		monitoring.SetError(span, err)
		respondError(w, http.StatusInternalServerError, "EXTRACTION_FAILED", "failed to extract text from file")
		return
	}

	settings := privacy.PrivacySettings{Entities: req.Entities}
	if err := config.ValidatePrivacyConfig(settings); err != nil {
		h.logger.WarnContext(ctx, "Invalid privacy settings", slog.String("error", err.Error()))
		monitoring.SetError(span, err)
		respondError(w, http.StatusBadRequest, "INVALID_SETTINGS", err.Error())
		return
	}

	rules, err := privacy.NewRuleBuilder(settings, privacy.WithGlobalExceptions(h.globalExceptions)).Build()
	if err != nil {
		h.logger.ErrorContext(ctx, "Failed to build rules from settings", slog.String("error", err.Error()))
		monitoring.SetError(span, err)
		respondError(w, http.StatusBadRequest, "INVALID_SETTINGS", err.Error())
		return
	}

	// io.Discard avoids allocating a buffer for output we intentionally do not use.
	output, err := h.privacyService.AnonymizeWithRules(ctx, rules, []byte(text), io.Discard)
	if err != nil {
		h.logger.ErrorContext(ctx, "Failed to analyze content", slog.String("error", err.Error()))
		monitoring.SetError(span, err)
		respondError(w, http.StatusInternalServerError, "ANALYSIS_FAILED", "PII analysis failed")
		return
	}

	detected := toSortedEntityNames(output.Details.DetectedEntities)
	monitoring.SetTag(span, "file_analysis.detected_entities", len(detected))

	respondJSON(w, http.StatusOK, AnalyzeResponse{
		Status:           "ANALYZED",
		DetectedEntities: detected,
		PIIEntities:      detected,
		ContentSHA256:    contentHash,
		MIMEType:         normalizeMIME(req.MIMEType),
	})
}

// decodeContent converts the request content into its original bytes.
// The empty encoding (default) treats content as raw UTF-8; "base64" decodes
// it as standard base64 (needed for binary formats like PDF).
func decodeContent(content, encoding string) ([]byte, error) {
	switch encoding {
	case contentEncodingRaw:
		return []byte(content), nil
	case contentEncodingBase64:
		decoded, err := base64.StdEncoding.DecodeString(content)
		if err != nil {
			return nil, fmt.Errorf("content is not valid base64: %w", err)
		}
		return decoded, nil
	default:
		return nil, fmt.Errorf("unsupported content_encoding %q", encoding)
	}
}

// toSortedEntityNames converts leakspok entities to uppercased, sorted names.
func toSortedEntityNames(entities []pattern.Entity) []string {
	names := make([]string, len(entities))
	for i, e := range entities {
		names[i] = strings.ToUpper(string(e))
	}
	sort.Strings(names)
	return names
}

func respondJSON(w http.ResponseWriter, statusCode int, body any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(body)
}

func respondError(w http.ResponseWriter, statusCode int, code string, message string) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(statusCode)
	json.NewEncoder(w).Encode(errorResponse{Code: code, Error: message})
}
