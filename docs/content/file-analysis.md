# POST /api/v1/files/analyze

Detects PII inside a document by extracting its text content and running the configured entity rules against it. The endpoint only **reports** the entities found — it does not anonymize and never returns the file content.

## Request

**Method:** `POST`
**Path:** `/api/v1/files/analyze`
**Content-Type:** `application/json`

### Body

```json
{
  "content": "<file content>",
  "content_encoding": "base64",
  "mime_type": "<mime type>",
  "sha256": "<optional content hash>",
  "entities": [
    {
      "name": "<ENTITY_TYPE>",
      "redaction": { "replacement": "<PLACEHOLDER>" }
    }
  ]
}
```

| Field | Type | Required | Description |
|---|---|---|---|
| `content` | string | yes | File content. Raw UTF-8 for text formats, or base64 for binary formats |
| `content_encoding` | string | no | Set to `"base64"` when `content` is base64-encoded. Omit for raw text |
| `mime_type` | string | yes | One of the [supported MIME types](#supported-formats) |
| `sha256` | string | no | Expected SHA-256 of the decoded content. Validated (case-insensitive) when provided |
| `entities` | array | yes | Entity configurations to detect. Same shape as [`POST /api/v1/anonymize`](./anonymize.md) — at least one required |

For binary formats (PDF, DOCX, PPTX) the `content` **must** be base64-encoded and `content_encoding` set to `"base64"`. For `text/plain` and `text/csv`, send `content` as a raw UTF-8 string and omit `content_encoding`.

## Supported Formats

| MIME type | Format | Content encoding |
|---|---|---|
| `text/plain` | Plain text | Raw UTF-8 |
| `text/csv` | CSV | Raw UTF-8 |
| `application/pdf` | PDF | base64 |
| `application/vnd.openxmlformats-officedocument.wordprocessingml.document` | DOCX (Word) | base64 |
| `application/vnd.openxmlformats-officedocument.presentationml.presentation` | PPTX (PowerPoint) | base64 |

Content is limited to **20 MB**. The MIME type is matched against an explicit allowlist, so unexpected formats (for example `text/html`) are rejected with `422 UNSUPPORTED_FORMAT`.

> DOCX and PPTX text extraction reads only text runs (`<w:t>` / `<a:t>`). Macros, embedded objects, and images are ignored and never inspected.

## Response

**Content-Type:** `application/json`

```json
{
  "status": "ANALYZED",
  "detected_entities": ["CPF_NUMBER", "EMAIL"],
  "pii_entities": ["CPF_NUMBER", "EMAIL"],
  "content_sha256": "<sha256 of the decoded content>",
  "mime_type": "text/plain"
}
```

| Field | Type | Description |
|---|---|---|
| `status` | string | Always `"ANALYZED"` on success |
| `detected_entities` | array of strings | Entity types found in the extracted text (sorted alphabetically) |
| `pii_entities` | array of strings | Alias of `detected_entities`, provided for convenience |
| `content_sha256` | string | SHA-256 of the decoded (original) content, always returned |
| `mime_type` | string | The normalized MIME type that was processed |

When no PII is found, `detected_entities` and `pii_entities` are empty arrays.

## Error Responses

| HTTP Status | Code | Cause |
|---|---|---|
| `400` | `INVALID_REQUEST` | Malformed JSON, missing `mime_type`, invalid base64, or unsupported `content_encoding` |
| `400` | `INVALID_SETTINGS` | `entities` is empty or fails validation |
| `400` | `HASH_MISMATCH` | Declared `sha256` does not match the decoded content |
| `422` | `UNSUPPORTED_FORMAT` | `mime_type` is not in the allowlist |
| `500` | `EXTRACTION_FAILED` | Failed to extract text from the file |
| `500` | `ANALYSIS_FAILED` | PII analysis failed |

For the complete error code reference, see [errors.md](./errors.md).

## Examples

### Detect PII in plain text

```json
POST /api/v1/files/analyze
Content-Type: application/json

{
  "content": "Customer CPF: 123.456.789-09 email: user@example.com",
  "mime_type": "text/plain",
  "entities": [
    { "name": "CPF_NUMBER", "redaction": { "replacement": "<CPF_REDACTED>" } },
    { "name": "EMAIL", "redaction": { "replacement": "<EMAIL_REDACTED>" } }
  ]
}
```

```json
HTTP 200 OK

{
  "status": "ANALYZED",
  "detected_entities": ["CPF_NUMBER", "EMAIL"],
  "pii_entities": ["CPF_NUMBER", "EMAIL"],
  "content_sha256": "<sha256 of the content>",
  "mime_type": "text/plain"
}
```

### Detect PII in a PDF (base64 content)

```json
POST /api/v1/files/analyze
Content-Type: application/json

{
  "content": "<base64-encoded PDF bytes>",
  "content_encoding": "base64",
  "mime_type": "application/pdf",
  "sha256": "<optional SHA-256 of the PDF>",
  "entities": [
    { "name": "CPF_NUMBER", "redaction": { "replacement": "<CPF_REDACTED>" } }
  ]
}
```

### Unsupported format

```json
HTTP 422 Unprocessable Entity

{
  "code": "UNSUPPORTED_FORMAT",
  "error": "mime type \"text/html\" is not supported"
}
```
