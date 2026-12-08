package response

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"strings"
	"testing"
	"time"
)

func TestMaskValue(t *testing.T) {
	tests := []struct{ key, value, want string }{
		{"Authorization", "Bearer secret-token-123456789", "Bearer***MASKED***"},
		{"X-API-Key", "sk_live_123456789abcdef", "sk_liv***MASKED***"},
		{"Set-Cookie", "session=abcdef123456", "sessio***MASKED***"},
		{"X-Api-Key", "short", "***MASKED***"},
		{"Content-Type", "application/json", "application/json"},
		{"Accept", "application/json", "application/json"},
	}
	for _, tt := range tests {
		if got := MaskValue(tt.key, tt.value); got != tt.want {
			t.Errorf("MaskValue(%q, %q) = %q, want %q", tt.key, tt.value, got, tt.want)
		}
	}
}

func TestBuildKeepsTheResponseExactlyAsReceived(t *testing.T) {
	// Key order, big integers, spacing and characters that encoding/json
	// would escape (<, >, &) must survive untouched.
	raw := "{\"b\": 1,\n \"a\":[1 , 2], \"id\":12345678901234567890, \"html\":\"<b>&\"}"
	data := Build(Parts{
		StatusCode:  200,
		Status:      "200 OK",
		Proto:       "HTTP/2.0",
		URL:         "https://example.com/final",
		ContentType: "application/json",
		Body:        []byte(raw),
		Elapsed:     1500 * time.Millisecond,
		Headers: []Header{
			{Name: "Content-Type", Value: "application/json"},
			{Name: "Set-Cookie", Value: "a=1; Path=/"},
			{Name: "Set-Cookie", Value: "b=2; Path=/"},
			{Name: "X-Api-Key", Value: "secret-key-value"},
		},
	})

	if data.Body != raw {
		t.Errorf("Body = %q, want the raw text %q", data.Body, raw)
	}
	if data.StatusCode != 200 || data.Status != "200 OK" || data.Proto != "HTTP/2.0" || data.URL != "https://example.com/final" || data.ElapsedMs != 1500 {
		t.Errorf("metadata = %+v", data)
	}
	if data.SizeBytes != int64(len(raw)) || data.Truncated || data.IsBinary || data.BodyBase64 != "" {
		t.Errorf("size/truncated/binary = %d %v %v %q", data.SizeBytes, data.Truncated, data.IsBinary, data.BodyBase64)
	}
	if len(data.Headers) != 4 || data.Headers[1].Value != "a=1; Path=/" || data.Headers[2].Value != "b=2; Path=/" {
		t.Errorf("repeated headers must stay separate: %+v", data.Headers)
	}
	if data.Headers[3].Value != "secret-key-value" {
		t.Errorf("header values are not masked for the GUI: %+v", data.Headers[3])
	}
}

func TestBuildTruncatedBodyIsKeptAndFlagged(t *testing.T) {
	body := bytes.Repeat([]byte("x"), MaxResponseSize)
	data := Build(Parts{StatusCode: 200, ContentType: "application/json", Body: body, Truncated: true})
	if !data.Truncated || data.SizeBytes != MaxResponseSize || data.Body != string(body) {
		t.Errorf("truncated data: truncated=%v size=%d len(body)=%d", data.Truncated, data.SizeBytes, len(data.Body))
	}
	if strings.Contains(data.Body, "RESPONSE_TOO_LARGE") || strings.Contains(data.Body, "TRUNCATED") {
		t.Error("the body must not contain synthetic truncation markers")
	}
}

func TestBuildBinaryBodies(t *testing.T) {
	png := []byte("\x89PNG\r\n\x1a\n\x00\x00\x00\rIHDR")
	data := Build(Parts{StatusCode: 200, ContentType: "image/png", Body: png})
	if !data.IsBinary || data.Body != "" || data.SizeBytes != int64(len(png)) {
		t.Fatalf("binary data = %+v", data)
	}
	if got, err := base64.StdEncoding.DecodeString(data.BodyBase64); err != nil || !bytes.Equal(got, png) {
		t.Errorf("BodyBase64 does not round-trip: %v", err)
	}

	for name, body := range map[string][]byte{
		"invalid utf-8": {0xff, 0xfe, 'a'},
		"NUL byte":      []byte("text\x00more"),
	} {
		if d := Build(Parts{Body: body}); !d.IsBinary {
			t.Errorf("%s should be binary", name)
		}
	}
	for name, body := range map[string][]byte{
		"empty":   nil,
		"unicode": []byte("日本語 émoji 😀"),
		"json":    []byte(`{"a":"ü"}`),
	} {
		if d := Build(Parts{Body: body}); d.IsBinary || d.Body != string(body) {
			t.Errorf("%s should be text: %+v", name, d)
		}
	}
}

func TestBuildTruncatedInsideACharacterIsStillText(t *testing.T) {
	// "€" is e2 82 ac; cut after two bytes, as a size limit can.
	body := append([]byte("abc"), 0xe2, 0x82)
	if d := Build(Parts{Body: body, Truncated: true}); d.IsBinary {
		t.Error("a body cut in the middle of a character is not binary")
	}
	if d := Build(Parts{Body: body, Truncated: false}); !d.IsBinary {
		t.Error("the same bytes in a complete body are invalid UTF-8")
	}
	// A long run of invalid bytes stays binary even when truncated.
	if d := Build(Parts{Body: []byte{0xff, 0xff, 0xff, 0xff, 0xff}, Truncated: true}); !d.IsBinary {
		t.Error("invalid bytes are binary even when truncated")
	}
}

func TestResponseDataJSONShape(t *testing.T) {
	out, err := json.Marshal(Build(Parts{StatusCode: 204, Status: "204 No Content"}))
	if err != nil {
		t.Fatal(err)
	}
	for _, key := range []string{`"statusCode":204`, `"status":"204 No Content"`, `"proto":`, `"url":`, `"headers":[]`, `"contentType":`, `"sizeBytes":0`, `"truncated":false`, `"body":""`, `"isBinary":false`, `"elapsedMs":0`} {
		if !strings.Contains(string(out), key) {
			t.Errorf("JSON %s lacks %s", out, key)
		}
	}
	if strings.Contains(string(out), "bodyBase64") || strings.Contains(string(out), "warning") {
		t.Errorf("empty optional fields should be omitted: %s", out)
	}
}
