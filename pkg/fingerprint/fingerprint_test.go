package fingerprint_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/AntonSkrub/meta-printer/pkg/fingerprint"
)

const (
	sampleContent = "document"
	// sampleHash is the SHA-256 of sampleContent.
	sampleHash = "43cc23fa52b87b4cc1d02b5b114154151d6adddb17c9fddc06b027fa99e24008"
)

func TestHashReaderMatchesHashFile(t *testing.T) {
	t.Parallel()

	path := filepath.Join(t.TempDir(), "doc.pdf")
	if err := os.WriteFile(path, []byte(sampleContent), 0o600); err != nil {
		t.Fatalf("writing test file failed: %v", err)
	}

	fromReader, err := fingerprint.HashReader(strings.NewReader(sampleContent))
	if err != nil {
		t.Fatalf("HashReader() error = %v", err)
	}
	fromFile, err := fingerprint.HashFile(path)
	if err != nil {
		t.Fatalf("HashFile() error = %v", err)
	}
	if fromReader != fromFile {
		t.Fatalf("HashReader() = %q, HashFile() = %q, want equal", fromReader, fromFile)
	}
	if fromReader != sampleHash {
		t.Fatalf("HashReader() = %q, want %q", fromReader, sampleHash)
	}
}

func TestHashFileMissing(t *testing.T) {
	t.Parallel()

	if _, err := fingerprint.HashFile(filepath.Join(t.TempDir(), "missing.pdf")); err == nil {
		t.Fatal("HashFile() = nil error for a missing file")
	}
}
