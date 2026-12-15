package filter

import (
	"bytes"
	"fmt"
	"io"
	"math"
	"strings"

	"github.com/pdfcpu/pdfcpu/pkg/api"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/model"
	"github.com/pdfcpu/pdfcpu/pkg/pdfcpu/types"
	"github.com/valentin-kaiser/go-core/apperror"
)

const (
	pointsPerMM         = 72.0 / 25.4
	maxHeaderWidthMM    = 105
	headerSideMarginMM  = 20
	headerRightOffsetMM = 10
	headerTopOffsetMM   = 3.175
	minHeaderWidth      = 5
	halfTurnDegrees     = 180
	// headerFontSize is in points; Courier glyphs are 0.6 em wide.
	headerFontSize      = 8
	courierGlyphWidth   = headerFontSize * 0.6
	headerLineHeight    = 11
	headerBottomPadding = 4
	// headerFirstBaseline is the distance from the stamp top to the first baseline.
	headerFirstBaseline = 10
	printableASCIIFirst = 0x20
	printableASCIILast  = 0x7E
	latin1Last          = 0xFF
)

// prependPDF overlays metadata on the first page without changing the source.
func prependPDF(m *Metadata, r io.Reader, w io.Writer) error {
	api.DisableConfigDir()

	original, err := io.ReadAll(r)
	if err != nil {
		return apperror.NewError("reading PDF input failed").AddError(err)
	}

	ctx, err := api.ReadAndValidate(bytes.NewReader(original), model.NewDefaultConfiguration())
	if err != nil {
		return apperror.NewError("reading PDF page geometry failed").AddError(err)
	}
	_, _, attrs, err := ctx.PageDict(1, false)
	if err != nil {
		return apperror.NewError("reading first PDF page failed").AddError(err)
	}
	box := attrs.MediaBox
	if attrs.CropBox != nil {
		box = attrs.CropBox
	}
	width, height := box.Width(), box.Height()
	if attrs.Rotate%halfTurnDegrees != 0 {
		width, height = height, width
	}
	headerWidth := int(math.Floor(math.Min(maxHeaderWidthMM*pointsPerMM, width-headerSideMarginMM*pointsPerMM)))
	if headerWidth < minHeaderWidth {
		return apperror.NewError("page is too narrow for the metadata header")
	}
	header, headerHeight, err := buildHeaderPDF(m, headerWidth)
	if err != nil {
		return err
	}
	if float64(headerHeight)+headerTopOffsetMM*pointsPerMM > height {
		return apperror.NewError("metadata header does not fit on the first page")
	}
	stamp, err := api.PDFWatermarkForReadSeeker(bytes.NewReader(header), 1,
		fmt.Sprintf("pos:tr, off:-%d -%g, scale:1 abs, rot:0", headerRightOffsetMM, headerTopOffsetMM), true, false, types.MILLIMETRES)
	if err != nil {
		return apperror.NewError("creating metadata header failed").AddError(err)
	}
	if err := api.AddWatermarks(bytes.NewReader(original), w, []string{"1"}, stamp, nil); err != nil {
		return apperror.NewError("adding metadata header failed").AddError(err)
	}
	return nil
}

// buildHeaderPDF produces a small PDF stamp, rather than a full-size page.
// The stamp is placed over the existing page content, not added as a page.
func buildHeaderPDF(m *Metadata, width int) ([]byte, int, error) {
	maxLineRunes := int(math.Floor(float64(width) / courierGlyphWidth))
	text, err := textForLanguage(m.Language)
	if err != nil {
		return nil, 0, err
	}
	pathLabel := text.path + ": "
	if m.PathStatus == PathPossible {
		pathLabel = text.possiblePath + ": "
	}
	values := []string{
		text.filename + ": " + m.Filename,
		pathLabel + text.pathValue(m),
	}
	if m.PathStatus == PathPossible {
		values = append(values, text.confidence)
	}
	var lines []string
	for _, value := range values {
		lines = append(lines, wrapHeaderLine(value, maxLineRunes)...)
	}
	height := len(lines)*headerLineHeight + headerBottomPadding
	return buildTextPDF(lines, width, height, 0), height, nil
}

func buildTextPDF(lines []string, width, height, topInset int) []byte {
	var content strings.Builder
	fmt.Fprintf(&content, "BT\n/F1 %d Tf\n", headerFontSize)
	for i, line := range lines {
		fmt.Fprintf(&content, "1 0 0 1 0 %d Tm\n%s Tj\n", height-topInset-headerFirstBaseline-i*headerLineHeight, pdfString(line))
	}
	content.WriteString("ET")
	stream := content.String()

	var b bytes.Buffer
	b.WriteString("%PDF-1.4\n%\xE2\xE3\xCF\xD3\n")
	var off [6]int
	off[1] = b.Len()
	b.WriteString("1 0 obj\n<</Type /Catalog /Pages 2 0 R>>\nendobj\n")
	off[2] = b.Len()
	b.WriteString("2 0 obj\n<</Type /Pages /Kids [3 0 R] /Count 1>>\nendobj\n")
	off[3] = b.Len()
	fmt.Fprintf(&b, "3 0 obj\n<</Type /Page /Parent 2 0 R /MediaBox [0 0 %d %d] /Contents 4 0 R /Resources <</Font <</F1 5 0 R>>>>>>\nendobj\n", width, height)
	off[4] = b.Len()
	fmt.Fprintf(&b, "4 0 obj\n<</Length %d>>\nstream\n%s\nendstream\nendobj\n", len(stream), stream)
	off[5] = b.Len()
	b.WriteString("5 0 obj\n<</Type /Font /Subtype /Type1 /BaseFont /Courier /Encoding /WinAnsiEncoding>>\nendobj\n")
	xrefStart := b.Len()
	b.WriteString("xref\n0 6\n0000000000 65535 f \n")
	for i := 1; i <= 5; i++ {
		fmt.Fprintf(&b, "%010d 00000 n \n", off[i])
	}
	fmt.Fprintf(&b, "trailer\n<</Size 6 /Root 1 0 R>>\nstartxref\n%d\n%%%%EOF\n", xrefStart)
	return b.Bytes()
}

func pdfString(s string) string {
	var b strings.Builder
	b.WriteByte('(')
	for _, r := range s {
		switch {
		case r == '(':
			b.WriteString(`\(`)
		case r == ')':
			b.WriteString(`\)`)
		case r == '\\':
			b.WriteString(`\\`)
		case r >= printableASCIIFirst && r <= printableASCIILast:
			b.WriteRune(r)
		case r > printableASCIILast && r <= latin1Last:
			fmt.Fprintf(&b, `\%03o`, r)
		default:
			b.WriteByte('_')
		}
	}
	b.WriteByte(')')
	return b.String()
}
