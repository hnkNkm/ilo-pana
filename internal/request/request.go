// Package request handles HTTP request building and validation
package request

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"mime/multipart"
	"net/http"
	"net/textproto"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"ilo-pana/internal/config"
)

// ValidMethods defines all valid HTTP methods (see config.Methods).
var ValidMethods = func() map[string]bool {
	m := make(map[string]bool, len(config.Methods))
	for _, method := range config.Methods {
		m[method] = true
	}
	return m
}()

// Build creates an HTTP request from the configuration
func Build(cfg *config.Config) (*http.Request, error) {
	warnings := io.Writer(os.Stderr)
	if cfg.Silent {
		warnings = io.Discard
	}
	if err := validateURL(cfg.URL, warnings); err != nil {
		return nil, fmt.Errorf("invalid URL: %w", err)
	}

	if err := ValidateMethod(cfg.Method); err != nil {
		return nil, err
	}

	var body io.Reader
	var bodyFormat string
	var err error
	if !cfg.BodyFormat.Valid() {
		return nil, fmt.Errorf("unknown body format %q", cfg.BodyFormat)
	}
	switch cfg.BodyFormat {
	case config.BodyFormatMultipart:
		body, bodyFormat, err = buildMultipartBody(cfg)
		if err != nil {
			return nil, fmt.Errorf("failed to build multipart body: %w", err)
		}
	case config.BodyFormatURLEncoded:
		body, bodyFormat = buildURLEncodedBody(cfg)
	default:
		if cfg.Data != "" {
			body = bytes.NewBufferString(cfg.Data)
		}
	}

	req, err := http.NewRequest(cfg.Method, cfg.URL, body)
	if err != nil {
		return nil, fmt.Errorf("failed to create request: %w", err)
	}

	// Set headers in sorted key order so that names differing only in case
	// resolve deterministically (the later key in sorted order wins). Go
	// sends the Host header from req.Host, not from the header map.
	keys := make([]string, 0, len(cfg.Headers))
	for key := range cfg.Headers {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		value := cfg.Headers[key]
		if http.CanonicalHeaderKey(key) == "Host" {
			req.Host = value
			continue
		}
		req.Header.Set(key, value)
	}

	// Auto-set Content-Type for JSON data if not already set
	if cfg.Data != "" && req.Header.Get("Content-Type") == "" {
		if IsJSON(cfg.Data) {
			req.Header.Set("Content-Type", "application/json")
		}
	}

	// Form bodies require an exact Content-Type (multipart includes the boundary)
	if bodyFormat != "" {
		req.Header.Set("Content-Type", bodyFormat)
	}

	return req, nil
}

// ValidateURL performs security and format validation on the URL. A local
// address only produces a warning on stderr.
func ValidateURL(targetURL string) error {
	return validateURL(targetURL, os.Stderr)
}

func validateURL(targetURL string, warnings io.Writer) error {
	if targetURL == "" {
		return errors.New("URL cannot be empty")
	}

	u, err := url.Parse(targetURL)
	if err != nil {
		return fmt.Errorf("failed to parse URL: %w", err)
	}

	if u.Scheme != "http" && u.Scheme != "https" {
		return fmt.Errorf("unsupported URL scheme %q, only http and https are allowed", u.Scheme)
	}

	if u.Host == "" {
		return errors.New("URL must include a host")
	}

	// Warn about localhost connections
	lowerHost := strings.ToLower(u.Hostname())
	blockedHosts := []string{"localhost", "127.0.0.1", "0.0.0.0", "::1"}
	for _, blocked := range blockedHosts {
		if lowerHost == blocked {
			// Best effort: a broken warning stream must not fail validation.
			_, _ = fmt.Fprintf(warnings, "Warning: Connecting to local address %q\n", lowerHost)
			break
		}
	}

	return nil
}

// ValidateMethod checks if the HTTP method is valid
func ValidateMethod(method string) error {
	if !ValidMethods[method] {
		return fmt.Errorf("invalid HTTP method %q", method)
	}
	return nil
}

// IsJSON attempts to detect if a string is JSON
func IsJSON(s string) bool {
	s = strings.TrimSpace(s)
	return (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) ||
		(strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]"))
}

// buildMultipartBody encodes form fields as multipart/form-data and returns
// the body along with the Content-Type header value (including boundary).
func buildMultipartBody(cfg *config.Config) (io.Reader, string, error) {
	var buf bytes.Buffer
	writer := multipart.NewWriter(&buf)

	for _, f := range cfg.FormFields {
		if f.Key == "" {
			continue
		}
		if f.IsFile {
			h := make(textproto.MIMEHeader)
			h.Set("Content-Disposition", fmt.Sprintf(
				`form-data; name="%s"; filename="%s"`,
				escapeQuotes(f.Key), escapeQuotes(filepath.Base(f.FileName))))
			contentType := f.ContentType
			if contentType == "" {
				contentType = "application/octet-stream"
			}
			h.Set("Content-Type", contentType)
			part, err := writer.CreatePart(h)
			if err != nil {
				return nil, "", fmt.Errorf("create part %q: %w", f.Key, err)
			}
			if _, err := part.Write(f.FileContent); err != nil {
				return nil, "", fmt.Errorf("write file content for %q: %w", f.Key, err)
			}
		} else {
			if err := writer.WriteField(f.Key, f.Value); err != nil {
				return nil, "", fmt.Errorf("write field %q: %w", f.Key, err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		return nil, "", fmt.Errorf("close multipart writer: %w", err)
	}
	return &buf, writer.FormDataContentType(), nil
}

// buildURLEncodedBody encodes form fields as application/x-www-form-urlencoded.
func buildURLEncodedBody(cfg *config.Config) (io.Reader, string) {
	form := url.Values{}
	for _, f := range cfg.FormFields {
		if f.Key != "" && !f.IsFile {
			form.Add(f.Key, f.Value)
		}
	}
	return strings.NewReader(form.Encode()), "application/x-www-form-urlencoded"
}

// escapeQuotes escapes quotes and newlines in multipart header values.
// Lone \r or \n must also be stripped: they are not part of \r\n but still
// allow injecting into the Content-Disposition MIME header.
func escapeQuotes(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, `"`, `\"`)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}
