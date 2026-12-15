package config

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/valentin-kaiser/go-core/apperror"
)

const (
	languageEnglish = "en"
	languageGerman  = "de"
	// optionPrefix marks values that lpadmin and lpstat would read as options.
	optionPrefix       = "-"
	whitespaceChars    = " \t\r\n"
	queueNameForbidden = whitespaceChars + "/#:"
	uriSchemeSeparator = ":"
)

// DefaultTargetPath is the root-owned file read by metatarget at start.
const DefaultTargetPath = "/etc/meta-printer/target.json"

// DefaultMetaQueue is the CUPS queue that metafilter processes jobs for.
const DefaultMetaQueue = "MetaPrinter"

// Target selects the physical printer the MetaPrinter queue forwards to.
// Exactly one of Queue or URI must be set.
type Target struct {
	// MetaQueue is the virtual queue to retarget; defaults to DefaultMetaQueue.
	MetaQueue string `json:"metaQueue,omitempty"`
	// Queue is the CUPS queue name of the physical printer.
	Queue string `json:"queue,omitempty"`
	// URI is the device URI of the physical printer (ipp://, socket://, ...).
	URI string `json:"uri,omitempty"`
	// Language selects the metadata language; empty defaults to English.
	Language string `json:"language,omitempty"`
}

// LoadTarget reads and validates the target file at path.
func LoadTarget(path string) (Target, error) {
	var t Target

	data, err := os.ReadFile(path) // #nosec G304 -- path is an operator-provided flag
	if err != nil {
		return t, apperror.NewErrorf("reading target config %q failed", path).AddError(err)
	}

	dec := json.NewDecoder(strings.NewReader(string(data)))
	dec.DisallowUnknownFields()
	if err := dec.Decode(&t); err != nil {
		return t, apperror.NewErrorf("parsing target config %q failed", path).AddError(err)
	}

	if t.MetaQueue == "" {
		t.MetaQueue = DefaultMetaQueue
	}
	return t, t.Validate()
}

// Validate requires exactly one of Queue or URI and rejects values that could
// be mistaken for command-line options.
func (t Target) Validate() error {
	if t.Language != "" && t.Language != languageEnglish && t.Language != languageGerman {
		return apperror.NewErrorf("target config: unsupported language %q (use en or de)", t.Language)
	}
	if (t.Queue == "") == (t.URI == "") {
		return apperror.NewError("target config: set exactly one of \"queue\" or \"uri\"")
	}
	if err := validateQueueName(t.MetaQueue, "metaQueue"); err != nil {
		return err
	}
	if t.Queue != "" {
		if err := validateQueueName(t.Queue, "queue"); err != nil {
			return err
		}
		if t.Queue == t.MetaQueue {
			return apperror.NewError("target config: \"queue\" must not be the MetaPrinter queue itself")
		}
	}
	if t.URI != "" && (!strings.Contains(t.URI, uriSchemeSeparator) || strings.HasPrefix(t.URI, optionPrefix) || strings.ContainsAny(t.URI, whitespaceChars)) {
		return apperror.NewErrorf("target config: invalid uri %q", t.URI)
	}
	return nil
}

func validateQueueName(name, field string) error {
	if name == "" || strings.HasPrefix(name, optionPrefix) || strings.ContainsAny(name, queueNameForbidden) {
		return apperror.NewErrorf("target config: invalid %s %q", field, name)
	}
	return nil
}
