package main

import (
	"bytes"
	_ "embed"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/go-pdf/fpdf"
)

// replyPDF lays out one reply's markdown for the rM2's screen: the page has
// the tablet's proportions, so it opens full size with no zooming. Only the
// common markdown is drawn; anything else (LaTeX, HTML) stays as plain text.

//go:embed fonts/Outfit-Regular.ttf
var outfitRegular []byte

//go:embed fonts/Outfit-Bold.ttf
var outfitBold []byte

const (
	pageW, pageH = 157.8, 210.4 // mm, the rM2 screen
	margin       = 14.0
	bodySize     = 11.5
	lineH        = 6.0
)

func replyPDF(title, markdown string, when time.Time) ([]byte, error) {
	pdf := fpdf.NewCustom(&fpdf.InitType{UnitStr: "mm", Size: fpdf.SizeType{Wd: pageW, Ht: pageH}})
	pdf.AddUTF8FontFromBytes("Outfit", "", outfitRegular)
	pdf.AddUTF8FontFromBytes("Outfit", "B", outfitBold)
	pdf.SetMargins(margin, margin, margin)
	pdf.SetAutoPageBreak(true, margin)
	pdf.SetTitle(title, true)
	pdf.SetCreator("Claude reMarkable", true)
	pdf.SetFooterFunc(func() {
		pdf.SetY(-10)
		pdf.SetFont("Outfit", "", 8)
		pdf.CellFormat(0, 4, strconv.Itoa(pdf.PageNo()), "", 0, "C", false, 0, "")
	})
	pdf.AddPage()

	pdf.SetFont("Outfit", "B", 17)
	pdf.MultiCell(0, 8, title, "", "L", false)
	pdf.SetFont("Outfit", "", 9)
	pdf.MultiCell(0, 5, "Claude · "+when.In(budapest).Format("2006-01-02 15:04"), "", "L", false)
	pdf.SetLineWidth(0.8)
	pdf.Line(margin, pdf.GetY()+2, pageW*0.55, pdf.GetY()+2)
	pdf.Ln(7)

	r := &mdRenderer{pdf: pdf}
	r.render(markdown)
	if err := pdf.Error(); err != nil {
		return nil, err
	}
	var out bytes.Buffer
	if err := pdf.Output(&out); err != nil {
		return nil, err
	}
	return out.Bytes(), nil
}

type mdRenderer struct {
	pdf *fpdf.Fpdf
}

var (
	reHeading  = regexp.MustCompile(`^(#{1,6})\s+(.*)$`)
	reBullet   = regexp.MustCompile(`^(\s*)[-*+]\s+(.*)$`)
	reNumber   = regexp.MustCompile(`^(\s*)(\d+)[.)]\s+(.*)$`)
	reRule     = regexp.MustCompile(`^\s*([-*_])(\s*[-*_]){2,}\s*$`)
	reTableSep = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
	reLink     = regexp.MustCompile(`\[([^\]]+)\]\(([^)]+)\)`)
	reItalic   = regexp.MustCompile(`(^|[^*\w])[*_]([^*_\s][^*_]*?)[*_]($|[^*\w])`)
)

func (r *mdRenderer) render(md string) {
	lines := strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n")
	var para []string
	flush := func() {
		if len(para) > 0 {
			r.block(strings.Join(para, " "), 0, "", bodySize)
			r.pdf.Ln(2.5)
			para = nil
		}
	}
	for i := 0; i < len(lines); i++ {
		line := lines[i]
		trimmed := strings.TrimSpace(line)
		switch {
		case strings.HasPrefix(trimmed, "```"):
			flush()
			var code []string
			for i++; i < len(lines) && !strings.HasPrefix(strings.TrimSpace(lines[i]), "```"); i++ {
				code = append(code, lines[i])
			}
			r.code(code)
		case trimmed == "":
			flush()
		case reHeading.MatchString(trimmed):
			flush()
			m := reHeading.FindStringSubmatch(trimmed)
			size := map[int]float64{1: 16, 2: 14, 3: 12.5}[len(m[1])]
			if size == 0 {
				size = bodySize
			}
			r.pdf.Ln(2)
			r.pdf.SetFont("Outfit", "B", size)
			r.pdf.MultiCell(0, size*0.5, stripInline(m[2]), "", "L", false)
			r.pdf.Ln(1.5)
		case reRule.MatchString(trimmed):
			flush()
			y := r.pdf.GetY() + 2
			r.pdf.SetLineWidth(0.3)
			r.pdf.Line(margin, y, pageW-margin, y)
			r.pdf.Ln(5)
		case reBullet.MatchString(line):
			flush()
			m := reBullet.FindStringSubmatch(line)
			r.block(m[2], indentLevel(m[1]), "•", bodySize)
		case reNumber.MatchString(line):
			flush()
			m := reNumber.FindStringSubmatch(line)
			r.block(m[3], indentLevel(m[1]), m[2]+".", bodySize)
		case strings.HasPrefix(trimmed, ">"):
			flush()
			top := r.pdf.GetY()
			r.block(strings.TrimSpace(strings.TrimLeft(trimmed, ">")), 1, "", bodySize)
			r.pdf.SetLineWidth(0.6)
			r.pdf.Line(margin+2, top+1, margin+2, r.pdf.GetY()-1)
		case strings.HasPrefix(trimmed, "|"):
			flush()
			if !reTableSep.MatchString(trimmed) {
				cells := strings.Split(strings.Trim(trimmed, "|"), "|")
				for j := range cells {
					cells[j] = strings.TrimSpace(cells[j])
				}
				r.block(strings.Join(cells, "  ·  "), 0, "", bodySize-1)
			}
		default:
			para = append(para, trimmed)
		}
	}
	flush()
}

func indentLevel(space string) int {
	return len(strings.ReplaceAll(space, "\t", "  "))/2 + 1
}

// block writes one paragraph with **bold** and `code` spans, indented by
// level, with an optional marker hanging in front of it.
func (r *mdRenderer) block(text string, level int, marker string, size float64) {
	pdf := r.pdf
	left := margin + float64(level)*6
	if marker != "" {
		pdf.SetFont("Outfit", "", size)
		pdf.SetX(left - 5)
		pdf.Write(lineH, marker)
	}
	pdf.SetLeftMargin(left)
	pdf.SetX(left)
	for _, span := range spans(text) {
		style := ""
		if span.bold {
			style = "B"
		}
		pdf.SetFont("Outfit", style, size)
		pdf.Write(lineH, span.text)
	}
	pdf.Ln(lineH)
	pdf.SetLeftMargin(margin)
}

func (r *mdRenderer) code(lines []string) {
	pdf := r.pdf
	pdf.SetFont("Outfit", "", bodySize-1.5)
	pdf.SetFillColor(235, 235, 235)
	pdf.SetX(margin)
	pdf.MultiCell(0, 5, strings.ReplaceAll(strings.Join(lines, "\n"), "\t", "    "), "", "L", true)
	pdf.Ln(2.5)
}

type span struct {
	text string
	bold bool
}

// spans splits on ** and drops the other inline marks, keeping their text.
func spans(text string) []span {
	text = reLink.ReplaceAllString(text, "$1")
	text = strings.ReplaceAll(text, "`", "")
	parts := strings.Split(text, "**")
	out := make([]span, 0, len(parts))
	for i, p := range parts {
		p = reItalic.ReplaceAllString(p, "$1$2$3")
		if p == "" {
			continue
		}
		out = append(out, span{text: p, bold: i%2 == 1})
	}
	return out
}

func stripInline(text string) string {
	var b strings.Builder
	for _, s := range spans(text) {
		b.WriteString(s.text)
	}
	return b.String()
}
