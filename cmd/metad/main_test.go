//nolint:testpackage // Tests cover the daemon's internal startup.
package main

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/AntonSkrub/meta-printer/pkg/config"
)

func TestRunReturnsStartupErrors(t *testing.T) {
	t.Parallel()

	blocker := filepath.Join(t.TempDir(), "blocker")
	if err := os.WriteFile(blocker, []byte("file"), 0o600); err != nil {
		t.Fatalf("writing blocker file failed: %v", err)
	}

	tests := []struct {
		name string
		cfg  config.Config
	}{
		{
			name: "no watch directories",
			cfg: config.Config{
				DatabaseDir: t.TempDir(),
			},
		},
		{
			name: "database directory below a regular file",
			cfg: config.Config{
				WatchDirs:   []string{t.TempDir()},
				DatabaseDir: filepath.Join(blocker, "db"),
			},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			t.Parallel()

			if err := run(tt.cfg); err == nil {
				t.Fatal("run() = nil, want startup error")
			}
		})
	}
}
