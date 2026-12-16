// Package filter injects document metadata (filename and filepath)
// into print jobs intercepted by the MetaPrinter CUPS filter.
//
// Supported input MIME types are PDF and PostScript. PDF metadata is overlaid
// on the first page, while PostScript jobs receive a cover page.
package filter

import (
	"bufio"
	"bytes"
	"errors"
	"io"
	"strings"
	"time"

	"github.com/valentin-kaiser/go-core/apperror"
)

const (
	languageEnglish     = "en"
	languageGerman      = "de"
	postScriptSignature = "%!"
	pdfSignature        = "%PDF-"
	// PDF headers may appear within the first bytes of the stream.
	pdfSearchWindow = 1024
	headerWrapRunes = 35
	headerRule      = "========================================"
)

// PathStatus describes how trustworthy the path of a print job is.
type PathStatus int

const (
	// PathLookupError is the zero value: no trustworthy path is available.
	PathLookupError PathStatus = iota
	// PathKnown means Filepath is the path of the matched file.
	PathKnown
	// PathPossible means Filepath is a guess from an ambiguous match.
	PathPossible
	// PathNoMatch means no recorded file matches the job.
	PathNoMatch
	// PathAmbiguous means several files match and no candidate is available.
	PathAmbiguous
)

// Metadata holds the information printed with the document.
type Metadata struct {
	Filename string
	// Filepath is only used for PathKnown and PathPossible.
	Filepath   string
	PathStatus PathStatus
	PrintTime  time.Time
	Language   string
}

type headerText struct {
	document, filename, path, possiblePath, confidence string
	noMatch, lookupError, ambiguous                    string
}

func textForLanguage(language string) (headerText, error) {
	switch language {
	case "", languageEnglish:
		return headerText{
			document:     "Document Metadata",
			filename:     "Filename",
			path:         "Path",
			possiblePath: "Possible path",
			confidence:   "Confidence: low",
			noMatch:      "unavailable - no match",
			lookupError:  "unavailable - lookup error",
			ambiguous:    "unavailable - ambiguous match",
		}, nil
	case languageGerman:
		return headerText{
			document:     "Dokumentdaten",
			filename:     "Dateiname",
			path:         "Pfad",
			possiblePath: "Vermuteter Pfad",
			confidence:   "Sicherheit: niedrig",
			noMatch:      "nicht ermittelt - kein Treffer",
			lookupError:  "nicht ermittelt - Suchfehler",
			ambiguous:    "nicht ermittelt - mehrdeutiger Treffer",
		}, nil
	default:
		return headerText{}, apperror.NewErrorf("unsupported metadata language %q", language)
	}
}

func (t headerText) pathValue(m *Metadata) string {
	switch m.PathStatus {
	case PathKnown, PathPossible:
		return m.Filepath
	case PathNoMatch:
		return t.noMatch
	case PathAmbiguous:
		return t.ambiguous
	default:
		// PathLookupError and any unknown status.
		return t.lookupError
	}
}

// Prepend detects the current stream format and adds metadata to the document.
// contentType describes the original CUPS job and may differ after conversion.
// Callers must call api.DisableConfigDir of pdfcpu once at startup, because it
// changes a process-wide setting and must not run while jobs are processed.
func Prepend(contentType string, m *Metadata, r io.Reader, w io.Writer) error {
	if _, err := textForLanguage(m.Language); err != nil {
		return err
	}
	input := bufio.NewReaderSize(r, pdfSearchWindow)
	header, err := input.Peek(len(pdfSignature))
	if err != nil && !errors.Is(err, io.EOF) {
		return apperror.NewError("reading input signature failed").AddError(err)
	}

	if bytes.HasPrefix(header, []byte(postScriptSignature)) {
		return prependPostScript(m, input, w)
	}
	if bytes.HasPrefix(header, []byte(pdfSignature)) {
		return prependPDF(m, input, w)
	}

	header, err = input.Peek(pdfSearchWindow)
	if err != nil && !errors.Is(err, io.EOF) {
		return apperror.NewError("reading input signature failed").AddError(err)
	}
	if bytes.Contains(header, []byte(pdfSignature)) {
		return prependPDF(m, input, w)
	}
	return apperror.NewErrorf("unsupported or unrecognized input format (CUPS content type %q)", contentType)
}

// headerLines returns the metadata lines used in text-based headers.
func headerLines(m *Metadata) ([]string, error) {
	text, err := textForLanguage(m.Language)
	if err != nil {
		return nil, err
	}
	lines := []string{
		headerRule,
		"  " + text.document,
		headerRule,
	}
	pathLabel := "  Path     : "
	filenameLabel := "  Filename : "
	if m.Language == languageGerman {
		pathLabel = "  Pfad     : "
		filenameLabel = "  Dateiname: "
	}
	if m.PathStatus == PathPossible {
		pathLabel = "  " + text.possiblePath + ": "
	}
	values := []string{filenameLabel + m.Filename, pathLabel + text.pathValue(m)}
	if m.PathStatus == PathPossible {
		values = append(values, "  "+text.confidence)
	}
	for _, value := range values {
		lines = append(lines, wrapHeaderLine(value, headerWrapRunes)...)
	}
	return append(lines, headerRule, ""), nil
}

func wrapHeaderLine(value string, maxRunes int) []string {
	value = strings.NewReplacer("\n", " ", "\r", " ", "\t", " ").Replace(value)
	runes := []rune(value)
	var lines []string
	for len(runes) > maxRunes {
		end := maxRunes
		for i := maxRunes - 1; i >= 0; i-- {
			if runes[i] == ' ' || runes[i] == '-' || runes[i] == '/' {
				end = i + 1
				break
			}
		}
		lines = append(lines, string(runes[:end]))
		runes = runes[end:]
	}
	return append(lines, string(runes))
}
