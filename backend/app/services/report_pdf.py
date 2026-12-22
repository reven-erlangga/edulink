"""Render PDF rapor dari payload snapshot rapor (immutable) — tanpa data baru.

Dipakai job/mutasi `generateReportCardPdf`: payload yang sudah tersimpan di
report_cards dirender apa adanya, jadi PDF selalu cocok dengan rapor
terbit meski config KKM/bobot berubah sesudahnya.
"""
from __future__ import annotations

import io
from typing import Any


def render_report_card_pdf(
    *,
    school_name: str,
    student_name: str,
    academic_year_label: str,
    payload: dict[str, Any],
) -> bytes:
    from reportlab.lib import colors
    from reportlab.lib.pagesizes import A4
    from reportlab.lib.styles import getSampleStyleSheet
    from reportlab.lib.units import mm
    from reportlab.platypus import Paragraph, SimpleDocTemplate, Spacer, Table, TableStyle

    buf = io.BytesIO()
    doc = SimpleDocTemplate(buf, pagesize=A4, leftMargin=18 * mm, rightMargin=18 * mm, topMargin=16 * mm, bottomMargin=16 * mm)
    styles = getSampleStyleSheet()
    story = [
        Paragraph(school_name, styles["Title"]),
        Paragraph("Laporan Hasil Belajar", styles["Heading2"]),
        Spacer(1, 4 * mm),
        Paragraph(f"<b>Nama siswa:</b> {student_name}", styles["Normal"]),
        Paragraph(f"<b>Tahun ajaran:</b> {academic_year_label}", styles["Normal"]),
        Spacer(1, 6 * mm),
    ]
    subjects = payload.get("subjects") or payload.get("subjects_out") or []
    rows = [[Paragraph("<b>Mata Pelajaran</b>", styles["Normal"]),
             Paragraph("<b>Nilai Akhir</b>", styles["Normal"]),
             Paragraph("<b>KKM</b>", styles["Normal"]),
             Paragraph("<b>Predikat</b>", styles["Normal"]),
             Paragraph("<b>Keterangan</b>", styles["Normal"])]]
    for s in subjects:
        rows.append([
            str(s.get("subject_name", "")),
            f"{float(s.get('final_score', 0)):.2f}",
            f"{float(s.get('passing_grade', 0)):.0f}",
            str(s.get("predicate", "")),
            "Tuntas" if s.get("passed") else "Belum tuntas",
        ])
    overall = payload.get("overall_average") or payload.get("overall") or payload.get("final_average") or 0
    rows.append(["<b>Rata-rata keseluruhan</b>", f"<b>{float(overall):.2f}</b>", "", "", ""])
    table = Table(rows, colWidths=[62 * mm, 28 * mm, 18 * mm, 28 * mm, 34 * mm], repeatRows=1)
    table.setStyle(TableStyle([
        ("BACKGROUND", (0, 0), (-1, 0), colors.HexColor("#3259c8")),
        ("TEXTCOLOR", (0, 0), (-1, 0), colors.white),
        ("GRID", (0, 0), (-1, -1), 0.4, colors.HexColor("#d4d4d8")),
        ("ROWBACKGROUNDS", (0, 1), (-1, -2), [colors.white, colors.HexColor("#f4f4f5")]),
        ("FONTNAME", (0, -1), (-1, -1), "Helvetica-Bold"),
        ("VALIGN", (0, 0), (-1, -1), "MIDDLE"),
        ("TOPPADDING", (0, 0), (-1, -1), 5),
        ("BOTTOMPADDING", (0, 0), (-1, -1), 5),
    ]))
    story.append(table)
    story.append(Spacer(1, 8 * mm))
    story.append(Paragraph(
        f"Dicetak otomatis oleh EduLink · Nilai rata-rata: {float(overall):.2f}",
        styles["Normal"],
    ))
    doc.build(story)
    return buf.getvalue()
