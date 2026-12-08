package commands

import (
	"bytes"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"ilo-pana/internal/session"
)

func TestConfirmClear(t *testing.T) {
	tests := []struct {
		name      string
		force     bool
		input     string
		wantClear bool
	}{
		{
			name:      "force_skips_prompt",
			force:     true,
			wantClear: true,
		},
		{
			name:      "lowercase_y_confirms",
			force:     false,
			input:     "y\n",
			wantClear: true,
		},
		{
			name:      "uppercase_Y_confirms",
			force:     false,
			input:     "Y\n",
			wantClear: true,
		},
		{
			name:      "n_cancels",
			force:     false,
			input:     "n\n",
			wantClear: false,
		},
		{
			name:      "empty_input_cancels",
			force:     false,
			input:     "\n",
			wantClear: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if tt.input != "" {
				oldStdin := os.Stdin
				r, w, err := os.Pipe()
				if err != nil {
					t.Fatal(err)
				}
				if _, err := w.WriteString(tt.input); err != nil {
					t.Fatal(err)
				}
				if err := w.Close(); err != nil {
					t.Fatal(err)
				}
				os.Stdin = r
				defer func() { os.Stdin = oldStdin }()
			}

			// Capture stdout to avoid noise
			oldStdout := os.Stdout
			rOut, wOut, _ := os.Pipe()
			os.Stdout = wOut

			got := confirmClear("test-session", tt.force)

			if err := wOut.Close(); err != nil {
				t.Fatal(err)
			}
			os.Stdout = oldStdout

			// Drain prompt output
			var sb strings.Builder
			buf := make([]byte, 1024)
			for {
				n, err := rOut.Read(buf)
				sb.Write(buf[:n])
				if err != nil {
					break
				}
			}

			if got != tt.wantClear {
				t.Errorf("confirmClear(%v) = %v, want %v", tt.force, got, tt.wantClear)
			}
		})
	}
}

func TestParseClearArgs(t *testing.T) {
	for _, flagArg := range []string{"-f", "-y", "--force", "-force"} {
		name, force, err := parseClearArgs([]string{flagArg, "dev"}, io.Discard)
		if err != nil || name != "dev" || !force {
			t.Errorf("parseClearArgs(%s dev) = %q, %v, %v; want dev, true, nil", flagArg, name, force, err)
		}
	}
	name, force, err := parseClearArgs([]string{"dev"}, io.Discard)
	if err != nil || name != "dev" || force {
		t.Errorf("parseClearArgs(dev) = %q, %v, %v; want dev, false, nil", name, force, err)
	}
	if _, _, err := parseClearArgs([]string{"-f"}, io.Discard); err == nil {
		t.Error("parseClearArgs without name should fail")
	}
}

func TestListSessions_DoesNotCreateDirAndReportsErrors(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "sessions")
	storage := session.NewFileStorage(dir)

	var out bytes.Buffer
	if err := listSessions(&out, storage); err != nil {
		t.Fatalf("listSessions() error = %v", err)
	}
	if !strings.Contains(out.String(), "No sessions found") {
		t.Errorf("output = %q, want 'No sessions found'", out.String())
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("listSessions created %s (stat err = %v)", dir, err)
	}

	good := &session.Session{Name: "good", Updated: time.Date(2026, 1, 2, 3, 4, 0, 0, time.UTC)}
	if err := storage.Save("good", good); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bad.json"), []byte("{broken"), 0600); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	if err := listSessions(&out, storage); err != nil {
		t.Fatalf("listSessions() error = %v", err)
	}
	got := out.String()
	if !strings.Contains(got, "good (cookies: 0, headers: 0, updated: 2026-01-02 03:04)") {
		t.Errorf("missing good session summary in %q", got)
	}
	if strings.Contains(got, "(error loading)") || !strings.Contains(got, "bad (error: ") || !strings.Contains(got, "decode") {
		t.Errorf("bad session should show its error cause, got %q", got)
	}
}
