// Package filter injects document metadata (filename and filepath)
// into print jobs intercepted by the MetaPrinter CUPS filter.
//
// Supported input MIME types are PDF and PostScript. PDF metadata is overlaid
// on the first page, while PostScript jobs receive a cover page.
package filter

import (
	"bufio"
	"bytes"
	"fmt"
	"io"
	"strings"
	"time"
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

// Metadata holds the information printed with the document.
type Metadata struct {
	Filename string
	Filepath string
	// PathUncertain indicates Filepath is a guess from an ambiguous match.
	PathUncertain bool
	PrintTime     time.Time
	Language      string
}

type headerText struct {
	document, filename, path, possiblePath, confidence string
	noMatch, lookupError, ambiguous                    string
}

func textForLanguage(language string) (headerText, error) {
	switch language {
	case "", languageEnglish:
		return headerText{"Document Metadata", "Filename", "Path", "Possible path", "Confidence: low",
			"unavailable - no match", "unavailable - lookup error", "unavailable - ambiguous match"}, nil
	case languageGerman:
		return headerText{"Dokumentdaten", "Dateiname", "Pfad", "Vermuteter Pfad", "Sicherheit: niedrig",
			"nicht ermittelt - kein Treffer", "nicht ermittelt - Suchfehler", "nicht ermittelt - mehrdeutiger Treffer"}, nil
	default:
		return headerText{}, fmt.Errorf("filter: unsupported metadata language %q", language)
	}
}

func (t headerText) pathValue(m *Metadata) string {
	switch m.Filepath {
	case "unavailable - no match":
		return t.noMatch
	case "unavailable - lookup error":
		return t.lookupError
	case "unavailable - ambiguous match":
		return t.ambiguous
	default:
		return m.Filepath
	}
}

// Prepend detects the current stream format and adds metadata to the document.
// contentType describes the original CUPS job and may differ after conversion.
func Prepend(contentType string, m *Metadata, r io.Reader, w io.Writer) error {
	if _, err := textForLanguage(m.Language); err != nil {
		return err
	}
	input := bufio.NewReaderSize(r, pdfSearchWindow)
	header, err := input.Peek(len(pdfSignature))
	if err != nil && err != io.EOF {
		return fmt.Errorf("filter: read input signature: %w", err)
	}

	if bytes.HasPrefix(header, []byte(postScriptSignature)) {
		return prependPostScript(m, input, w)
	}
	if bytes.HasPrefix(header, []byte(pdfSignature)) {
		return prependPDF(m, input, w)
	}

	header, err = input.Peek(pdfSearchWindow)
	if err != nil && err != io.EOF {
		return fmt.Errorf("filter: read input signature: %w", err)
	}
	if bytes.Contains(header, []byte(pdfSignature)) {
		return prependPDF(m, input, w)
	}
	return fmt.Errorf("filter: unsupported or unrecognized input format (CUPS content type %q)", contentType)
}

// headerLines returns the metadata lines used in text-based headers.
func headerLines(m *Metadata) []string {
	text, _ := textForLanguage(m.Language)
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
	if m.PathUncertain {
		pathLabel = "  " + text.possiblePath + ": "
	}
	values := []string{filenameLabel + m.Filename, pathLabel + text.pathValue(m)}
	if m.PathUncertain {
		values = append(values, "  "+text.confidence)
	}
	for _, value := range values {
		lines = append(lines, wrapHeaderLine(value, headerWrapRunes)...)
	}
	return append(lines, headerRule, "")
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
