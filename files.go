package main

import (
	"encoding/base64"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"unicode/utf8"

	"github.com/wailsapp/wails/v2/pkg/runtime"
)

// ImportedFile is a file chosen in the native "open" dialog.
type ImportedFile struct {
	Name    string `json:"name"`
	Content string `json:"content"`
}

// maxImportSize bounds what the open dialog may read into memory.
const maxImportSize = 10 << 20

// importKind describes what the open dialog may select for one import type.
type importKind struct {
	title      string
	filterName string
	extensions []string // lower case, with the dot
}

var importKinds = map[string]importKind{
	"collection": {title: "Import collection", filterName: "Collection (*.json)", extensions: []string{".json"}},
	"openapi":    {title: "Import OpenAPI spec", filterName: "OpenAPI (*.yaml, *.yml, *.json)", extensions: []string{".yaml", ".yml", ".json"}},
	"curl":       {title: "Import cURL command", filterName: "cURL command (*.sh, *.txt, *.curl)", extensions: []string{".sh", ".txt", ".curl"}},
}

func (k importKind) pattern() string {
	patterns := make([]string, len(k.extensions))
	for i, ext := range k.extensions {
		patterns[i] = "*" + ext
	}
	return strings.Join(patterns, ";")
}

func (k importKind) allows(path string) bool {
	ext := strings.ToLower(filepath.Ext(path))
	for _, allowed := range k.extensions {
		if ext == allowed {
			return true
		}
	}
	return false
}

// readImportFile reads a text file chosen for an import of the given kind. It
// only accepts regular files with an extension that fits the kind, within
// maxImportSize, so a misbehaving selection cannot pull arbitrary data in.
func readImportFile(path string, kind importKind) (*ImportedFile, error) {
	if !kind.allows(path) {
		return nil, fmt.Errorf("%s: unsupported file type (expected %s)", filepath.Base(path), strings.Join(kind.extensions, ", "))
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("cannot open %s: %w", filepath.Base(path), err)
	}
	defer func() { _ = f.Close() }() // read-only: a close error cannot matter

	info, err := f.Stat()
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", filepath.Base(path), err)
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", filepath.Base(path))
	}
	if info.Size() > maxImportSize {
		return nil, fmt.Errorf("%s is too large (limit %d MB)", filepath.Base(path), maxImportSize>>20)
	}
	data, err := io.ReadAll(io.LimitReader(f, maxImportSize+1))
	if err != nil {
		return nil, fmt.Errorf("cannot read %s: %w", filepath.Base(path), err)
	}
	if len(data) > maxImportSize {
		return nil, fmt.Errorf("%s is too large (limit %d MB)", filepath.Base(path), maxImportSize>>20)
	}
	if !utf8.Valid(data) {
		return nil, fmt.Errorf("%s is not a text file", filepath.Base(path))
	}
	return &ImportedFile{Name: filepath.Base(path), Content: string(data)}, nil
}

// writeUserFile writes data to a path the user picked in a save dialog.
func writeUserFile(path string, data []byte) error {
	if path == "" {
		return fmt.Errorf("no file path")
	}
	if err := os.WriteFile(path, data, 0o644); err != nil {
		return fmt.Errorf("cannot write %s: %w", filepath.Base(path), err)
	}
	return nil
}

// suggestedFileName reduces a name supplied by the UI to a plain file name
// for the dialog's default, falling back when nothing usable remains.
// responseFileBytes is the content to save for a response body: the text as
// is, or the decoded bytes when the body is passed as base64.
func responseFileBytes(body string, isBase64 bool) ([]byte, error) {
	if !isBase64 {
		return []byte(body), nil
	}
	data, err := base64.StdEncoding.DecodeString(body)
	if err != nil {
		return nil, fmt.Errorf("the response body is not valid base64: %w", err)
	}
	return data, nil
}

func suggestedFileName(name, fallback string) string {
	name = strings.ReplaceAll(name, `\`, "/")
	name = filepath.Base(filepath.FromSlash(name))
	name = strings.Map(func(r rune) rune {
		if r < 0x20 || r == 0x7f || strings.ContainsRune(`<>:"|?*`, r) {
			return '_'
		}
		return r
	}, name)
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." || name == string(filepath.Separator) {
		return fallback
	}
	return name
}

// saveFilters returns the dialog filter for a suggested name's extension.
func saveFilters(name string) []runtime.FileFilter {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".json":
		return []runtime.FileFilter{{DisplayName: "JSON (*.json)", Pattern: "*.json"}}
	case ".html":
		return []runtime.FileFilter{{DisplayName: "HTML (*.html)", Pattern: "*.html"}}
	case ".xml":
		return []runtime.FileFilter{{DisplayName: "XML (*.xml)", Pattern: "*.xml"}}
	case ".txt":
		return []runtime.FileFilter{{DisplayName: "Text (*.txt)", Pattern: "*.txt"}}
	}
	return nil
}
