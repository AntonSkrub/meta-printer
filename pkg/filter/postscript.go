package filter

import (
	"fmt"
	"io"
	"strings"

	"github.com/valentin-kaiser/go-core/apperror"
)

const (
	coverFontSize   = 14
	coverLeftX      = 50
	coverTopY       = 720
	coverLineHeight = 20
	coverBlankGap   = 10
)

// prependPostScript prepends a PostScript cover page containing metadata to
// the PostScript document read from r, and writes the combined result to w.
//
// The cover page is a minimal valid PostScript program that renders the
// metadata text and then ejects the page before the original document begins.
func prependPostScript(m *Metadata, r io.Reader, w io.Writer) error {
	cover, err := buildPSCoverPage(m)
	if err != nil {
		return err
	}
	if _, err := fmt.Fprint(w, cover); err != nil {
		return apperror.NewError("writing cover page failed").AddError(err)
	}
	if _, err := io.Copy(w, r); err != nil {
		return apperror.NewError("copying original document failed").AddError(err)
	}
	return nil
}

// buildPSCoverPage returns a PostScript program that renders one cover page
// with the document metadata.
func buildPSCoverPage(m *Metadata) (string, error) {
	var sb strings.Builder
	lines, err := headerLines(m)
	if err != nil {
		return "", err
	}
	sb.WriteString("%!PS-Adobe-3.0\n")
	sb.WriteString("%%Pages: (atend)\n")
	sb.WriteString("%%EndComments\n")
	sb.WriteString("%%Page: cover 1\n")
	fmt.Fprintf(&sb, "/Helvetica findfont %d scalefont setfont\n", coverFontSize)
	y := coverTopY
	for _, l := range lines {
		if l == "" {
			y -= coverBlankGap
			continue
		}
		if y < coverFontSize {
			return "", apperror.NewError("metadata does not fit on the cover page")
		}
		fmt.Fprintf(&sb, "%d %d moveto (%s) show\n", coverLeftX, y, psEscapeString(l))
		y -= coverLineHeight
	}
	sb.WriteString("showpage\n")
	sb.WriteString("%%EndPage\n")
	return sb.String(), nil
}

// psEscapeString escapes special characters in a PostScript string literal.
func psEscapeString(s string) string {
	var out []byte
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch c {
		case '(':
			out = append(out, '\\', '(')
		case ')':
			out = append(out, '\\', ')')
		case '\\':
			out = append(out, '\\', '\\')
		default:
			out = append(out, c)
		}
	}
	return string(out)
}
