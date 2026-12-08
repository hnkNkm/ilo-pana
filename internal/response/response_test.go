package response

import (
	"bytes"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestMaskSensitiveValue(t *testing.T) {
	tests := []struct {
		name    string
		key     string
		value   string
		verbose bool
		want    string
	}{
		{
			name:    "authorization_header_masked",
			key:     "Authorization",
			value:   "Bearer secret-token-123456789",
			verbose: false,
			want:    "Bearer***MASKED***",
		},
		{
			name:    "authorization_header_verbose",
			key:     "Authorization",
			value:   "Bearer secret-token-123456789",
			verbose: true,
			want:    "Bearer secret-token-123456789",
		},
		{
			name:    "api_key_header_masked",
			key:     "X-API-Key",
			value:   "sk_live_123456789abcdef",
			verbose: false,
			want:    "sk_liv***MASKED***",
		},
		{
			name:    "short_sensitive_value",
			key:     "X-Auth-Token",
			value:   "short",
			verbose: false,
			want:    "***MASKED***",
		},
		{
			name:    "set_cookie_masked",
			key:     "Set-Cookie",
			value:   "session=abcdef123456; Path=/; HttpOnly",
			verbose: false,
			want:    "sessio***MASKED***",
		},
		{
			name:    "suffix_pattern_token_masked",
			key:     "X-Refresh-Token",
			value:   "refresh-token-value-123",
			verbose: false,
			want:    "refres***MASKED***",
		},
		{
			name:    "non_sensitive_header",
			key:     "Content-Type",
			value:   "application/json",
			verbose: false,
			want:    "application/json",
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := &Handler{Verbose: tt.verbose}
			got := h.maskSensitiveValue(tt.key, tt.value)
			if got != tt.want {
				t.Errorf("maskSensitiveValue(%q, %q) = %q, want %q", tt.key, tt.value, got, tt.want)
			}
		})
	}
}

func TestMaskValue(t *testing.T) {
	if got := MaskValue("Set-Cookie", "session=abcdef123456"); got != "sessio***MASKED***" {
		t.Errorf("MaskValue(Set-Cookie) = %q", got)
	}
	if got := MaskValue("X-Api-Key", "short"); got != "***MASKED***" {
		t.Errorf("MaskValue(short) = %q", got)
	}
	if got := MaskValue("Accept", "application/json"); got != "application/json" {
		t.Errorf("MaskValue(Accept) = %q", got)
	}
}

func TestBuildData(t *testing.T) {
	header := http.Header{
		"Content-Type": {"application/json"},
		"Set-Cookie":   {"a=1; Path=/", "b=2; Path=/"},
		"X-Api-Key":    {"secret-key-value"},
	}
	data := New(false).BuildData(200, "200 OK", header, []byte(`{"b":1,"a":[1,2]}`), false, 1500*time.Millisecond)

	if data.StatusCode != 200 || data.Status != "200 OK" || data.ElapsedMs != 1500 {
		t.Errorf("status/elapsed = %d %q %d", data.StatusCode, data.Status, data.ElapsedMs)
	}
	if want := "{\n  \"a\": [\n    1,\n    2\n  ],\n  \"b\": 1\n}"; data.Body != want {
		t.Errorf("Body = %q, want pretty JSON %q", data.Body, want)
	}
	if got := data.Headers["Set-Cookie"]; got != "a=1; P***MASKED***, b=2; P***MASKED***" {
		t.Errorf("Set-Cookie = %q, want masked values joined with a comma", got)
	}
	if got := data.Headers["X-Api-Key"]; got != "secret***MASKED***" {
		t.Errorf("X-Api-Key = %q", got)
	}

	verbose := New(true).BuildData(200, "200 OK", header, nil, false, 0)
	if verbose.Headers["X-Api-Key"] != "secret-key-value" || verbose.Body != "" {
		t.Errorf("verbose data = %+v", verbose)
	}
}

func TestBuildDataTruncated(t *testing.T) {
	body := bytes.Repeat([]byte("x"), MaxResponseSize)

	jsonData := New(false).BuildData(200, "200 OK", http.Header{"Content-Type": {"application/json"}}, body, true, 0)
	if !strings.Contains(jsonData.Body, "RESPONSE_TOO_LARGE") || !strings.Contains(jsonData.Body, "\"limit_bytes\": 10485760") {
		t.Errorf("JSON truncation body = %q", jsonData.Body)
	}
	textData := New(false).BuildData(200, "200 OK", http.Header{"Content-Type": {"text/plain"}}, body, true, 0)
	if !strings.HasPrefix(textData.Body, "[TRUNCATED RESPONSE - showing first 10 MB") || !strings.HasSuffix(textData.Body, "[... 1 bytes truncated ...]") {
		t.Errorf("text truncation body has unexpected framing: %q ... %q", textData.Body[:60], textData.Body[len(textData.Body)-40:])
	}
}

func BenchmarkMaskSensitiveValue(b *testing.B) {
	testCases := []struct {
		key   string
		value string
	}{
		{"Authorization", "Bearer very-long-secret-token-123456789"},
		{"Content-Type", "application/json"},
		{"X-API-Key", "sk_live_abcdef123456"},
		{"Accept", "text/html"},
	}

	h := &Handler{Verbose: false}

	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		for _, tc := range testCases {
			_ = h.maskSensitiveValue(tc.key, tc.value)
		}
	}
}
