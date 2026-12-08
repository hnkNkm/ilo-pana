package sensitive

import "testing"

func TestIsSensitiveHeader(t *testing.T) {
	sensitive := []string{
		"Authorization", "authorization", "Proxy-Authorization", "Cookie", "Set-Cookie",
		"X-Api-Key", "X-Auth-Token", "X-Access-Token", "X-Secret-Key", "X-CSRF-Token",
		"X-Refresh-Token", "X-Service-Api-Key", "X-Client-Secret", "X-DB-PASSWORD",
	}
	for _, name := range sensitive {
		if !IsSensitiveHeader(name) {
			t.Errorf("IsSensitiveHeader(%q) = false, want true", name)
		}
	}
	plain := []string{"Content-Type", "Accept", "User-Agent", "X-Request-Id", "Token-Count", "Cache-Control"}
	for _, name := range plain {
		if IsSensitiveHeader(name) {
			t.Errorf("IsSensitiveHeader(%q) = true, want false", name)
		}
	}
}

func TestShouldStripOnRedirect(t *testing.T) {
	strip := []string{
		"Authorization", "Cookie", "X-Api-Key", "X-Custom-Token", "X-Session-Id", "X-Tenant-Secret",
		"Idempotency-Key", "X-Auth-Context", "SESSION", "x-Cookie-Jar",
	}
	for _, name := range strip {
		if !ShouldStripOnRedirect(name) {
			t.Errorf("ShouldStripOnRedirect(%q) = false, want true", name)
		}
	}
	keep := []string{"Content-Type", "Accept", "User-Agent", "X-Request-Id", "X-Trace-Id", "Accept-Language"}
	for _, name := range keep {
		if ShouldStripOnRedirect(name) {
			t.Errorf("ShouldStripOnRedirect(%q) = true, want false", name)
		}
	}
}
