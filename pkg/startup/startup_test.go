package startup_test

import (
	"testing"

	"github.com/AntonSkrub/meta-printer/pkg/startup"
)

func TestBeginProceedsWithoutHelpOrVersion(t *testing.T) {
	if !startup.Begin("metad", "daemon") {
		t.Fatal("Begin() = false, want true when neither help nor version is requested")
	}
}
