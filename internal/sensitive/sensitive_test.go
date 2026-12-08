package sensitive

import (
	"strings"
	"testing"
)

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

func TestGetRulesMatchesIsSensitiveHeader(t *testing.T) {
	rules := GetRules()
	apply := func(name string) bool {
		lower := strings.ToLower(name)
		for _, e := range rules.Exact {
			if lower == e {
				return true
			}
		}
		for _, suffix := range rules.Suffixes {
			if strings.HasSuffix(lower, suffix) {
				return true
			}
		}
		return false
	}
	for _, name := range []string{"Authorization", "COOKIE", "Set-Cookie", "X-Api-Key", "X-Refresh-Token", "X-Service-Api-Key", "X-My-Secret", "Content-Type", "Accept", "X-Request-Id", "Keyboard"} {
		if apply(name) != IsSensitiveHeader(name) {
			t.Errorf("rules disagree with IsSensitiveHeader for %q", name)
		}
	}
	if len(rules.Exact) == 0 || len(rules.Suffixes) == 0 {
		t.Errorf("rules are empty: %+v", rules)
	}
}
