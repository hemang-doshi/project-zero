"""Build the Project Zero UI UX design specification from its Markdown source."""

from __future__ import annotations

import re
import sys
from pathlib import Path

from docx import Document
from docx.enum.section import WD_SECTION
from docx.enum.style import WD_STYLE_TYPE
from docx.enum.table import WD_ALIGN_VERTICAL, WD_TABLE_ALIGNMENT
from docx.enum.text import WD_ALIGN_PARAGRAPH
from docx.oxml import OxmlElement
from docx.oxml.ns import qn
from docx.shared import Inches, Pt, RGBColor


ROOT = Path(__file__).resolve().parent
SOURCE = ROOT / "PROJECT_ZERO_UI_UX_DESIGN_SPEC_v0.2.md"
OUTPUT = ROOT / "Project_Zero_UI_UX_Design_Specification_v0.2.docx"

NAVY = "193B5A"
INK = RGBColor(0x00, 0x00, 0x00)
SLATE = RGBColor(0x48, 0x55, 0x62)
PALE = "F3F7FA"
GRID = "D9D9D9"
PAGE_WIDTH = Inches(7.0)


def set_run_font(run, name: str, size: float, color: RGBColor = INK, bold: bool = False) -> None:
    run.font.name = name
    run._element.rPr.rFonts.set(qn("w:ascii"), name)
    run._element.rPr.rFonts.set(qn("w:hAnsi"), name)
    run.font.size = Pt(size)
    run.font.color.rgb = color
    run.bold = bold


def set_cell_shading(cell, fill: str) -> None:
    tc_pr = cell._tc.get_or_add_tcPr()
    shd = tc_pr.find(qn("w:shd"))
    if shd is None:
        shd = OxmlElement("w:shd")
        tc_pr.append(shd)
    shd.set(qn("w:fill"), fill)


def set_cell_margins(cell, top: int = 85, start: int = 105, bottom: int = 85, end: int = 105) -> None:
    tc_pr = cell._tc.get_or_add_tcPr()
    tc_mar = tc_pr.first_child_found_in("w:tcMar")
    if tc_mar is None:
        tc_mar = OxmlElement("w:tcMar")
        tc_pr.append(tc_mar)
    for side, value in (("top", top), ("start", start), ("bottom", bottom), ("end", end)):
        node = tc_mar.find(qn(f"w:{side}"))
        if node is None:
            node = OxmlElement(f"w:{side}")
            tc_mar.append(node)
        node.set(qn("w:w"), str(value))
        node.set(qn("w:type"), "dxa")


def set_cell_borders(cell, color: str = GRID) -> None:
    tc_pr = cell._tc.get_or_add_tcPr()
    borders = tc_pr.first_child_found_in("w:tcBorders")
    if borders is None:
        borders = OxmlElement("w:tcBorders")
        tc_pr.append(borders)
    for edge in ("top", "left", "bottom", "right", "insideH", "insideV"):
        tag = qn(f"w:{edge}")
        node = borders.find(tag)
        if node is None:
            node = OxmlElement(f"w:{edge}")
            borders.append(node)
        node.set(qn("w:val"), "single")
        node.set(qn("w:sz"), "6")
        node.set(qn("w:space"), "0")
        node.set(qn("w:color"), color)


def repeat_header(row) -> None:
    tr_pr = row._tr.get_or_add_trPr()
    header = OxmlElement("w:tblHeader")
    header.set(qn("w:val"), "true")
    tr_pr.append(header)


def prevent_row_split(row) -> None:
    tr_pr = row._tr.get_or_add_trPr()
    cant_split = OxmlElement("w:cantSplit")
    tr_pr.append(cant_split)


def add_inline(paragraph, text: str, *, size: float = 11, color: RGBColor = INK) -> None:
    parts = re.split(r"(\*\*[^*]+\*\*)", text)
    for part in parts:
        if not part:
            continue
        if part.startswith("**") and part.endswith("**"):
            run = paragraph.add_run(part[2:-2])
            set_run_font(run, "Aptos", size, color, bold=True)
        else:
            run = paragraph.add_run(part)
            set_run_font(run, "Aptos", size, color)


def add_paragraph(doc: Document, text: str, style: str = "Normal") -> None:
    paragraph = doc.add_paragraph(style=style)
    add_inline(paragraph, text)


def add_bullet(doc: Document, text: str, numbered: bool = False) -> None:
    if numbered:
        paragraph = doc.add_paragraph(style="Normal")
        paragraph.paragraph_format.left_indent = Inches(0.3)
        paragraph.paragraph_format.first_line_indent = Inches(-0.3)
        paragraph.paragraph_format.space_after = Pt(3)
        add_inline(paragraph, text)
        return
    paragraph = doc.add_paragraph(style="List Bullet")
    add_inline(paragraph, text)


def add_table(doc: Document, rows: list[list[str]]) -> None:
    column_count = len(rows[0])
    table = doc.add_table(rows=0, cols=column_count)
    table.alignment = WD_TABLE_ALIGNMENT.CENTER
    table.autofit = False
    widths = [PAGE_WIDTH / column_count for _ in range(column_count)]
    if column_count == 2:
        widths = [Inches(2.15), Inches(4.85)]
    elif column_count == 3:
        widths = [Inches(1.65), Inches(2.75), Inches(2.6)]
    for row_index, source_row in enumerate(rows):
        row = table.add_row()
        prevent_row_split(row)
        if row_index == 0:
            repeat_header(row)
        for index, value in enumerate(source_row):
            cell = row.cells[index]
            cell.width = widths[index]
            cell.vertical_alignment = WD_ALIGN_VERTICAL.CENTER
            set_cell_margins(cell)
            set_cell_borders(cell)
            if row_index == 0:
                set_cell_shading(cell, NAVY)
            elif row_index % 2 == 0:
                set_cell_shading(cell, PALE)
            paragraph = cell.paragraphs[0]
            paragraph.paragraph_format.space_after = Pt(1)
            paragraph.paragraph_format.space_before = Pt(1)
            add_inline(
                paragraph,
                value,
                size=9.5,
                color=RGBColor(0xFF, 0xFF, 0xFF) if row_index == 0 else INK,
            )
            for run in paragraph.runs:
                run.bold = row_index == 0 or run.bold
    doc.add_paragraph().paragraph_format.space_after = Pt(2)


def configure_styles(doc: Document) -> None:
    normal = doc.styles["Normal"]
    normal.font.name = "Aptos"
    normal._element.rPr.rFonts.set(qn("w:ascii"), "Aptos")
    normal._element.rPr.rFonts.set(qn("w:hAnsi"), "Aptos")
    normal.font.size = Pt(11)
    normal.font.color.rgb = INK
    normal.paragraph_format.space_after = Pt(7)
    normal.paragraph_format.line_spacing = 1.12

    for name, size, before, after in (
        ("Title", 26, 0, 14),
        ("Heading 1", 17, 17, 7),
        ("Heading 2", 14, 14, 5),
        ("Heading 3", 12, 11, 4),
    ):
        style = doc.styles[name]
        style.font.name = "Aptos Display" if name == "Title" else "Aptos"
        style._element.rPr.rFonts.set(qn("w:ascii"), style.font.name)
        style._element.rPr.rFonts.set(qn("w:hAnsi"), style.font.name)
        style.font.size = Pt(size)
        style.font.color.rgb = INK
        style.font.bold = True
        style.paragraph_format.space_before = Pt(before)
        style.paragraph_format.space_after = Pt(after)
        style.paragraph_format.keep_with_next = True

    title_style = doc.styles["Title"]
    title_ppr = title_style.element.get_or_add_pPr()
    title_border = title_ppr.find(qn("w:pBdr"))
    if title_border is not None:
        title_ppr.remove(title_border)

    for name in ("List Bullet", "List Number"):
        style = doc.styles[name]
        style.font.name = "Aptos"
        style._element.rPr.rFonts.set(qn("w:ascii"), "Aptos")
        style._element.rPr.rFonts.set(qn("w:hAnsi"), "Aptos")
        style.font.size = Pt(11)
        style.paragraph_format.space_after = Pt(3)
        style.paragraph_format.line_spacing = 1.08

    caption = doc.styles.add_style("Spec Metadata", WD_STYLE_TYPE.PARAGRAPH)
    caption.font.name = "Aptos"
    caption._element.rPr.rFonts.set(qn("w:ascii"), "Aptos")
    caption._element.rPr.rFonts.set(qn("w:hAnsi"), "Aptos")
    caption.font.size = Pt(10)
    caption.font.color.rgb = SLATE
    caption.paragraph_format.space_after = Pt(2)


def configure_section(doc: Document) -> None:
    section = doc.sections[0]
    section.top_margin = Inches(0.72)
    section.bottom_margin = Inches(0.72)
    section.left_margin = Inches(0.75)
    section.right_margin = Inches(0.75)
    section.header_distance = Inches(0.32)
    section.footer_distance = Inches(0.32)

    header = section.header.paragraphs[0]
    header.alignment = WD_ALIGN_PARAGRAPH.RIGHT
    header.paragraph_format.space_after = Pt(0)
    run = header.add_run("PROJECT ZERO  /  UI UX DESIGN  /  V0.2")
    set_run_font(run, "Aptos", 8.5, INK, bold=True)

    footer = section.footer.paragraphs[0]
    footer.alignment = WD_ALIGN_PARAGRAPH.CENTER
    footer.paragraph_format.space_after = Pt(0)
    run = footer.add_run("Project Zero UI UX Design Specification")
    set_run_font(run, "Aptos", 8.5, RGBColor(0x55, 0x55, 0x55))


def parse_table(lines: list[str], start: int) -> tuple[list[list[str]], int]:
    rows: list[list[str]] = []
    index = start
    while index < len(lines) and lines[index].startswith("|"):
        cells = [cell.strip() for cell in lines[index].strip().strip("|").split("|")]
        if not all(re.fullmatch(r":?-{3,}:?", cell) for cell in cells):
            rows.append(cells)
        index += 1
    return rows, index


def build() -> None:
    lines = SOURCE.read_text(encoding="utf-8").splitlines()
    doc = Document()
    configure_styles(doc)
    configure_section(doc)
    doc.core_properties.title = "Project Zero UI UX Design Specification"
    doc.core_properties.subject = "Proposed design lock"
    doc.core_properties.author = "Project Zero"

    index = 0
    title_written = False
    while index < len(lines):
        raw = lines[index].rstrip()
        stripped = raw.strip()
        if not stripped:
            index += 1
            continue
        if stripped.startswith("|"):
            rows, index = parse_table(lines, index)
            add_table(doc, rows)
            continue
        if stripped.startswith("# "):
            paragraph = doc.add_paragraph(style="Title")
            add_inline(paragraph, stripped[2:], size=26)
            title_written = True
            index += 1
            continue
        if stripped.startswith("## "):
            paragraph = doc.add_paragraph(style="Heading 1")
            add_inline(paragraph, stripped[3:], size=17)
            index += 1
            continue
        if stripped.startswith("### "):
            paragraph = doc.add_paragraph(style="Heading 2")
            add_inline(paragraph, stripped[4:], size=14)
            index += 1
            continue
        if stripped.startswith("#### "):
            paragraph = doc.add_paragraph(style="Heading 3")
            add_inline(paragraph, stripped[5:], size=12)
            index += 1
            continue
        if stripped.startswith("**") and stripped.endswith("  "):
            paragraph = doc.add_paragraph(style="Spec Metadata")
            add_inline(paragraph, stripped[:-2], size=10, color=SLATE)
            index += 1
            continue
        if stripped.startswith("- "):
            add_bullet(doc, stripped[2:])
            index += 1
            continue
        if re.match(r"^\d+\. ", stripped):
            add_bullet(doc, stripped, numbered=True)
            index += 1
            continue

        paragraph = doc.add_paragraph(style="Normal")
        add_inline(paragraph, stripped)
        index += 1

    if not title_written:
        raise RuntimeError("Source document has no title")
    doc.save(OUTPUT)
    print(OUTPUT)


if __name__ == "__main__":
    build()
