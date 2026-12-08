// Package response handles HTTP response processing and formatting
package response

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"ilo-pana/internal/sensitive"
)

// ResponseData is a structured response for GUI consumption
type ResponseData struct {
	StatusCode int               `json:"statusCode"`
	Status     string            `json:"status"`
	Headers    map[string]string `json:"headers"`
	Body       string            `json:"body"`
	ElapsedMs  int64             `json:"elapsedMs"`
	Warning    string            `json:"warning,omitempty"`
}

// Handler processes and displays HTTP responses
type Handler struct {
	Verbose bool
}

// New creates a new response handler
func New(verbose bool) *Handler {
	return &Handler{Verbose: verbose}
}

// MaxResponseSize is the maximum response body size (10MB)
const MaxResponseSize = 10 * 1024 * 1024

// BuildData converts a received response into the structured form used by
// the GUI. Header values are masked unless the handler is verbose, a JSON
// body is pretty-printed, and a body that was cut at MaxResponseSize
// (truncated) is replaced by an explanatory message.
func (h *Handler) BuildData(statusCode int, status string, header http.Header, body []byte, truncated bool, elapsed time.Duration) *ResponseData {
	// Collect headers with masking
	headers := make(map[string]string)
	for key, values := range header {
		masked := make([]string, len(values))
		for i, v := range values {
			masked[i] = h.maskSensitiveValue(key, v)
		}
		headers[key] = strings.Join(masked, ", ")
	}

	bodyStr := ""
	contentType := header.Get("Content-Type")
	if truncated {
		// The reader stops one byte past the limit, which is the size
		// reported here.
		actualSize := len(body) + 1
		if strings.Contains(contentType, "application/json") {
			// For JSON, don't show truncated content as it would be invalid
			bodyStr = fmt.Sprintf(
				"{\n"+
					"  \"error\": \"RESPONSE_TOO_LARGE\",\n"+
					"  \"message\": \"Response size exceeds %d MB limit\",\n"+
					"  \"actual_size_bytes\": %d,\n"+
					"  \"limit_bytes\": %d,\n"+
					"  \"suggestion\": \"Consider using pagination or filtering on the API side\"\n"+
					"}",
				MaxResponseSize/(1024*1024), actualSize, MaxResponseSize)
		} else {
			// For non-JSON, show truncated content with clear markers
			bodyStr = fmt.Sprintf(
				"[TRUNCATED RESPONSE - showing first %d MB of %d bytes total]\n\n%s\n\n[... %d bytes truncated ...]",
				MaxResponseSize/(1024*1024),
				actualSize,
				string(body[:MaxResponseSize]),
				actualSize-MaxResponseSize)
		}
	} else if len(body) > 0 {
		if strings.Contains(contentType, "application/json") {
			bodyStr = formatJSONAsString(string(body))
		} else {
			bodyStr = string(body)
		}
	}

	return &ResponseData{
		StatusCode: statusCode,
		Status:     status,
		Headers:    headers,
		Body:       bodyStr,
		ElapsedMs:  elapsed.Milliseconds(),
	}
}

// formatJSONAsString pretty-prints JSON and returns as string
func formatJSONAsString(jsonStr string) string {
	var data interface{}
	if err := json.Unmarshal([]byte(jsonStr), &data); err != nil {
		return jsonStr
	}
	prettyJSON, err := json.MarshalIndent(data, "", "  ")
	if err != nil {
		return jsonStr
	}
	return string(prettyJSON)
}

// maskSensitiveValue masks sensitive header values unless verbose mode is enabled
func (h *Handler) maskSensitiveValue(key, value string) string {
	if h.Verbose {
		return value
	}
	return MaskValue(key, value)
}

// MaskValue masks the value of a sensitive header: the first 6 characters
// followed by ***MASKED***, or just ***MASKED*** for values of 10 characters
// or fewer. Other headers are returned unchanged.
func MaskValue(key, value string) string {
	if sensitive.IsSensitiveHeader(key) {
		if len(value) > 10 {
			return value[:6] + "***MASKED***"
		}
		return "***MASKED***"
	}
	return value
}
