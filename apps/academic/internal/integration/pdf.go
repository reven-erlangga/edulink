package integration

import (
	"bytes"
	"fmt"
	"strings"
)

// RenderReportPDF creates a small, valid single-page PDF snapshot of a report
// card payload without external dependencies.
func RenderReportPDF(schoolName, studentName, yearLabel string, payload map[string]any) []byte {
	lines := []string{
		schoolName,
		"Rapor Peserta Didik",
		"",
		"Nama: " + studentName,
		"Tahun Ajaran: " + yearLabel,
	}
	if overall, ok := payload["overall_average"]; ok {
		lines = append(lines, fmt.Sprintf("Rata-rata: %v", overall))
	}
	lines = append(lines, "")
	lines = append(lines, "Mata Pelajaran                 Nilai  Predikat  KKM")
	if subjects, ok := payload["subjects"].([]any); ok {
		for _, raw := range subjects {
			subject, ok := raw.(map[string]any)
			if !ok {
				continue
			}
			name := truncate(fmt.Sprint(subject["subject_name"]), 30)
			lines = append(lines, fmt.Sprintf("%-30s %5v %8v %4v",
				name, subject["final_score"], subject["predicate"], subject["passing_grade"]))
		}
	}
	if len(lines) > 46 {
		lines = lines[:46]
	}

	var content strings.Builder
	content.WriteString("BT\n/F1 11 Tf\n")
	y := 800
	for _, line := range lines {
		fmt.Fprintf(&content, "1 0 0 1 50 %d Tm (%s) Tj\n", y, pdfEscape(line))
		y -= 16
		if y < 40 {
			break
		}
	}
	content.WriteString("ET\n")
	stream := content.String()

	var out bytes.Buffer
	out.WriteString("%PDF-1.4\n")
	offsets := make([]int, 0, 5)
	writeObj := func(body string) {
		offsets = append(offsets, out.Len())
		out.WriteString(body)
	}
	writeObj("1 0 obj\n<< /Type /Catalog /Pages 2 0 R >>\nendobj\n")
	writeObj("2 0 obj\n<< /Type /Pages /Kids [3 0 R] /Count 1 >>\nendobj\n")
	writeObj("3 0 obj\n<< /Type /Page /Parent 2 0 R /MediaBox [0 0 595 842] /Resources << /Font << /F1 5 0 R >> >> /Contents 4 0 R >>\nendobj\n")
	offsets = append(offsets, out.Len())
	fmt.Fprintf(&out, "4 0 obj\n<< /Length %d >>\nstream\n%sendstream\nendobj\n", len(stream), stream)
	writeObj("5 0 obj\n<< /Type /Font /Subtype /Type1 /BaseFont /Helvetica >>\nendobj\n")

	xrefOffset := out.Len()
	fmt.Fprintf(&out, "xref\n0 %d\n", len(offsets)+1)
	out.WriteString("0000000000 65535 f \n")
	for _, off := range offsets {
		fmt.Fprintf(&out, "%010d 00000 n \n", off)
	}
	fmt.Fprintf(&out, "trailer\n<< /Size %d /Root 1 0 R >>\nstartxref\n%d\n%%%%EOF\n", len(offsets)+1, xrefOffset)
	return out.Bytes()
}

func truncate(s string, max int) string {
	runes := []rune(s)
	if len(runes) <= max {
		return s
	}
	return string(runes[:max])
}

func pdfEscape(s string) string {
	s = strings.ReplaceAll(s, `\`, `\\`)
	s = strings.ReplaceAll(s, "(", `\(`)
	s = strings.ReplaceAll(s, ")", `\)`)
	s = strings.ReplaceAll(s, "\r", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	return s
}
