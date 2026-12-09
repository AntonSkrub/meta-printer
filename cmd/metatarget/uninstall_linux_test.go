//go:build linux

//nolint:testpackage // The installer script is tested alongside metatarget.
package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

func TestUninstallScript(t *testing.T) {
	for _, tc := range []struct {
		name        string
		stdin       string
		wantPurge   bool
		args        []string
		queueExists bool
		owned       bool
		stopped     bool
		wantErr     bool
		wantRemove  bool
	}{
		{"declined", "n\n", false, nil, true, true, false, false, false},
		{"declined empty", "\n", false, nil, true, true, false, false, false},
		{"declined eof", "", false, nil, true, true, false, false, false},
		{"custom queue", "y\nn\n", false, []string{"--printer-name", "Custom"}, true, true, false, false, true},
		{"foreign queue", "y\ny\n", false, nil, true, false, false, true, false},
		{"invalid queue", "y\ny\n", false, []string{"--printer-name", "../other"}, true, true, false, true, false},
		{"missing queue", "y\nn\n", false, nil, false, true, false, false, false},
		{"purge y", "y\ny\n", true, nil, true, true, false, false, true},
		{"purge Y", "Y\nY\n", true, nil, true, true, false, false, true},
		{"keep n", "y\nn\n", false, nil, true, true, false, false, true},
		{"keep empty", "y\n\n", false, nil, true, true, false, false, true},
		{"keep eof", "y\n", false, nil, true, true, false, false, true},
		{"stopped scheduler", "y\ny\n", false, nil, true, true, true, true, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			logPath := filepath.Join(dir, "calls")
			scripts := map[string]string{
				"lpstat": "#!/bin/sh\nif [ \"$1\" = -r ]; then [ \"$STOPPED\" = 1 ] && echo 'scheduler is not running' || echo 'scheduler is running'; exit 0; fi\n[ \"$QUEUE_EXISTS\" = 1 ]\n",
				"sudo": "#!/bin/sh\necho \"$*\" >> \"$CALLS\"\n" +
					"[ \"$1\" = test ] && exit 1\n[ \"$1\" = grep ] && [ \"$OWNED\" != 1 ] && exit 1\nexit 0\n",
			}
			for name, script := range scripts {
				if err := os.WriteFile(filepath.Join(dir, name), []byte(script), 0o700); err != nil {
					t.Fatal(err)
				}
			}
			userConfig := filepath.Join(dir, ".local", "share", "metad", "meta-printer.yaml")
			if err := os.MkdirAll(filepath.Dir(userConfig), 0o700); err != nil {
				t.Fatal(err)
			}
			if err := os.WriteFile(userConfig, []byte("WatchDirs: []"), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command("bash", append([]string{"../../install/cups/uninstall.sh"}, tc.args...)...) // #nosec G204 -- arguments are test cases.
			cmd.Stdin = strings.NewReader(tc.stdin)
			cmd.Env = append(os.Environ(), "PATH="+dir+":"+os.Getenv("PATH"), "HOME="+dir, "CALLS="+logPath,
				"QUEUE_EXISTS="+boolDigit(tc.queueExists), "OWNED="+boolDigit(tc.owned), "STOPPED="+boolDigit(tc.stopped))
			output, err := cmd.CombinedOutput()
			if (err != nil) != tc.wantErr {
				t.Fatalf("error = %v, output = %s", err, output)
			}
			data, readErr := os.ReadFile(logPath) // #nosec G304 -- path is under t.TempDir().
			if readErr != nil && !os.IsNotExist(readErr) {
				t.Fatal(readErr)
			}
			calls := string(data)
			if strings.Contains(calls, "lpadmin -x ") != tc.wantRemove {
				t.Fatalf("unexpected queue removal calls: %s", calls)
			}
			if strings.Contains(calls, "metadata.db") != tc.wantPurge {
				t.Fatalf("unexpected purge calls: %s", calls)
			}
			if _, statErr := os.Stat(userConfig); os.IsNotExist(statErr) != tc.wantPurge {
				t.Fatalf("user config removed = %v, want %v", os.IsNotExist(statErr), tc.wantPurge)
			}
			if tc.wantErr && strings.Contains(calls, "rm -f") {
				t.Fatalf("removed components after preflight failure: %s", calls)
			}
		})
	}
}

func boolDigit(b bool) string {
	if b {
		return "1"
	}
	return "0"
}
