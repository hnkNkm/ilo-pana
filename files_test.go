package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func writeTemp(t *testing.T, name string, data []byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestReadImportFile(t *testing.T) {
	t.Run("reads text files of an allowed type", func(t *testing.T) {
		path := writeTemp(t, "spec.YAML", []byte("openapi: 3.0.0\n日本語"))
		got, err := readImportFile(path, importKinds["openapi"])
		if err != nil {
			t.Fatalf("readImportFile() error = %v", err)
		}
		if got.Name != "spec.YAML" || got.Content != "openapi: 3.0.0\n日本語" {
			t.Errorf("readImportFile() = %+v", got)
		}
	})

	t.Run("rejects an extension that does not fit the kind", func(t *testing.T) {
		path := writeTemp(t, "id_rsa", []byte("secret"))
		if _, err := readImportFile(path, importKinds["collection"]); err == nil {
			t.Error("a file without an allowed extension must be rejected")
		}
		path = writeTemp(t, "notes.txt", []byte("x"))
		if _, err := readImportFile(path, importKinds["collection"]); err == nil {
			t.Error(".txt is not a collection file")
		}
		if _, err := readImportFile(path, importKinds["curl"]); err != nil {
			t.Errorf(".txt is a curl file: %v", err)
		}
	})

	t.Run("rejects directories, missing files, binary and oversized files", func(t *testing.T) {
		dir := filepath.Join(t.TempDir(), "dir.json")
		if err := os.Mkdir(dir, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := readImportFile(dir, importKinds["collection"]); err == nil {
			t.Error("a directory must be rejected")
		}
		if _, err := readImportFile(filepath.Join(t.TempDir(), "missing.json"), importKinds["collection"]); err == nil {
			t.Error("a missing file must be rejected")
		}
		bin := writeTemp(t, "bin.json", []byte{0xff, 0xfe, 0x00, 0x80})
		if _, err := readImportFile(bin, importKinds["collection"]); err == nil {
			t.Error("non-UTF-8 content must be rejected")
		}
		big := writeTemp(t, "big.json", []byte(strings.Repeat("a", maxImportSize+1)))
		if _, err := readImportFile(big, importKinds["collection"]); err == nil || !strings.Contains(err.Error(), "too large") {
			t.Errorf("oversized file error = %v, want too large", err)
		}
		exact := writeTemp(t, "exact.json", []byte(strings.Repeat("a", maxImportSize)))
		if _, err := readImportFile(exact, importKinds["collection"]); err != nil {
			t.Errorf("file at the limit should be accepted: %v", err)
		}
	})
}

func TestImportKindPattern(t *testing.T) {
	if got := importKinds["openapi"].pattern(); got != "*.yaml;*.yml;*.json" {
		t.Errorf("pattern = %q", got)
	}
}

func TestWriteUserFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "out.json")
	if err := writeUserFile(path, []byte(`{"a":1}`)); err != nil {
		t.Fatalf("writeUserFile() error = %v", err)
	}
	if data, _ := os.ReadFile(path); string(data) != `{"a":1}` {
		t.Errorf("file content = %q", data)
	}
	if err := writeUserFile(path, []byte("replaced")); err != nil {
		t.Fatal(err)
	}
	if data, _ := os.ReadFile(path); string(data) != "replaced" {
		t.Errorf("file not replaced: %q", data)
	}
	if err := writeUserFile("", []byte("x")); err == nil {
		t.Error("empty path must fail")
	}
	if err := writeUserFile(filepath.Join(t.TempDir(), "no", "such", "dir.txt"), []byte("x")); err == nil {
		t.Error("missing directory must fail")
	}
}

func TestSuggestedFileName(t *testing.T) {
	tests := []struct{ in, want string }{
		{"response-123.json", "response-123.json"},
		{"../../etc/passwd", "passwd"},
		{`..\..\windows\system.ini`, "system.ini"},
		{"/abs/path/x.txt", "x.txt"},
		{"a:b*c?.json", "a_b_c_.json"},
		{"", "fallback.txt"},
		{"..", "fallback.txt"},
		{"   ", "fallback.txt"},
		{"dir/", "dir"},
		{"my collection.json", "my collection.json"},
	}
	for _, tt := range tests {
		if got := suggestedFileName(tt.in, "fallback.txt"); got != tt.want {
			t.Errorf("suggestedFileName(%q) = %q, want %q", tt.in, got, tt.want)
		}
	}
}

func TestSaveFilters(t *testing.T) {
	if f := saveFilters("a.JSON"); len(f) != 1 || f[0].Pattern != "*.json" {
		t.Errorf("saveFilters(.JSON) = %+v", f)
	}
	if f := saveFilters("noext"); f != nil {
		t.Errorf("saveFilters(noext) = %+v, want nil", f)
	}
}

func TestResponseFileBytes(t *testing.T) {
	text, err := responseFileBytes("héllo", false)
	if err != nil || string(text) != "héllo" {
		t.Errorf("text = %q, %v", text, err)
	}
	// Bytes that are not valid UTF-8 survive the base64 round trip exactly.
	bin, err := responseFileBytes("/wCA/w==", true)
	if err != nil || !bytes.Equal(bin, []byte{0xff, 0x00, 0x80, 0xff}) {
		t.Errorf("binary = %v, %v", bin, err)
	}
	if _, err := responseFileBytes("not base64!", true); err == nil {
		t.Error("invalid base64 should be an error")
	}
}

func TestDialogMethodsWithoutRuntime(t *testing.T) {
	app := newTestApp(t)
	if _, err := app.SaveResponseToFile("body", false, "r.json"); err == nil {
		t.Error("SaveResponseToFile without a runtime context should fail")
	}
	if _, err := app.OpenImportFile("collection"); err == nil {
		t.Error("OpenImportFile without a runtime context should fail")
	}
	if _, err := app.OpenImportFile("../../etc/passwd"); err == nil || !strings.Contains(err.Error(), "unknown import kind") {
		t.Errorf("OpenImportFile(unknown kind) error = %v", err)
	}
	if _, err := app.ExportCollectionToFile("missing"); err == nil {
		t.Error("ExportCollectionToFile of an unknown collection should fail")
	}
}
