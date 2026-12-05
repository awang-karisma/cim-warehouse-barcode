package opname

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"fmt"
	"strconv"
	"strings"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
)

// ExportMode selects whether to export all counted rows or only newly counted deltas.
type ExportMode string

const (
	ExportModeFull        ExportMode = "full"
	ExportModeIncremental ExportMode = "incremental"
)

// ExportRow represents one row in Accurate's stock-opname-result-list-id.xlsx template.
type ExportRow struct {
	LineID             int64
	TargetExportedQty  float64
	ItemName           string
	ItemNo             string
	UnitName           string
	Quantity           float64
	SerialActive       string
	IsProductionBatch  string
	SerialBatchNumbers string
	BatchQuantities    string
	Warning            string
}

// BuildExportRows converts session lines into Accurate Excel import rows,
// omitting counted_qty == 0 lines (Accurate displays '-' for omitted lines).
func BuildExportRows(lines []model.OpnameLine, mode ExportMode) ([]ExportRow, []string) {
	rows := make([]ExportRow, 0, len(lines))
	warnings := make([]string, 0)

	for _, line := range lines {
		if line.CountedQty <= 0 {
			continue
		}
		qty := line.CountedQty
		if mode == ExportModeIncremental {
			qty = line.CountedQty - line.ExportedQty
			if qty <= 0 {
				continue
			}
		}

		row := ExportRow{
			LineID:            line.ID,
			TargetExportedQty: line.CountedQty,
			ItemName:          line.ItemName,
			ItemNo:            line.ItemNo,
			UnitName:          line.UnitName,
			Quantity:          qty,
		}

		if len(line.Serials) > 0 {
			row.SerialActive = "YA"
			nums := make([]string, 0, len(line.Serials))
			qtys := make([]string, 0, len(line.Serials))
			totalSerialQty := 0.0
			for _, ser := range line.Serials {
				nums = append(nums, ser.SerialNumber)
				qtys = append(qtys, formatQty(ser.Quantity))
				totalSerialQty += ser.Quantity
			}
			row.SerialBatchNumbers = strings.Join(nums, ";")
			if strings.EqualFold(line.SerialNumberType, "BATCH") {
				row.IsProductionBatch = "YA"
				row.BatchQuantities = strings.Join(qtys, ";")
			}
			if totalSerialQty != qty {
				w := fmt.Sprintf("%s (%s): total SN/Batch (%s) differs from exported qty (%s)", line.ItemNo, line.UnitName, formatQty(totalSerialQty), formatQty(qty))
				row.Warning = w
				warnings = append(warnings, w)
			}
		} else if line.ManageSN && line.ForceSN {
			w := fmt.Sprintf("%s (%s): SN/Batch required by Accurate before saving Hasil Stok Opname (0/%s entered)", line.ItemNo, line.UnitName, formatQty(qty))
			row.Warning = w
			warnings = append(warnings, w)
		}

		rows = append(rows, row)
	}
	return rows, warnings
}

func formatQty(v float64) string {
	return strconv.FormatFloat(v, 'f', -1, 64)
}

var templateHeaders = [8]string{
	"Nama Barang",
	"Kode",
	"Unit",
	"Kuantitas",
	"No. Seri/Produksi Aktif",
	"Merupakan No. Produksi",
	"Nomor Unik/Produksi",
	"Kuantitas Nomor Produksi",
}

// GenerateExcel generates an .xlsx workbook compatible with Accurate Online's
// "Impor dari Excel" (docs/stock-opname-result-list-id.xlsx).
func GenerateExcel(rows []ExportRow) ([]byte, error) {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)

	files := map[string]string{
		"[Content_Types].xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Types xmlns="http://schemas.openxmlformats.org/package/2006/content-types">` +
			`<Default Extension="rels" ContentType="application/vnd.openxmlformats-package.relationships+xml"/>` +
			`<Default Extension="xml" ContentType="application/xml"/>` +
			`<Override PartName="/xl/workbook.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.sheet.main+xml"/>` +
			`<Override PartName="/xl/worksheets/sheet1.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.worksheet+xml"/>` +
			`<Override PartName="/xl/styles.xml" ContentType="application/vnd.openxmlformats-officedocument.spreadsheetml.styles+xml"/>` +
			`</Types>`,
		"_rels/.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/officeDocument" Target="xl/workbook.xml"/>` +
			`</Relationships>`,
		"xl/workbook.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<workbook xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main" xmlns:r="http://schemas.openxmlformats.org/officeDocument/2006/relationships">` +
			`<sheets><sheet name="Hasil Stok Opname" sheetId="1" r:id="rId1"/></sheets>` +
			`</workbook>`,
		"xl/_rels/workbook.xml.rels": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<Relationships xmlns="http://schemas.openxmlformats.org/package/2006/relationships">` +
			`<Relationship Id="rId1" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/worksheet" Target="worksheets/sheet1.xml"/>` +
			`<Relationship Id="rId2" Type="http://schemas.openxmlformats.org/officeDocument/2006/relationships/styles" Target="styles.xml"/>` +
			`</Relationships>`,
		"xl/styles.xml": `<?xml version="1.0" encoding="UTF-8" standalone="yes"?>` +
			`<styleSheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main">` +
			`<fonts count="2"><font><sz val="11"/><name val="Calibri"/></font><font><b/><sz val="11"/><name val="Calibri"/></font></fonts>` +
			`<fills count="2"><fill><patternFill patternType="none"/></fill><fill><patternFill patternType="gray125"/></fill></fills>` +
			`<borders count="1"><border><left/><right/><top/><bottom/><diagonal/></border></borders>` +
			`<cellStyleXfs count="1"><xf numFmtId="0" fontId="0" fillId="0" borderId="0"/></cellStyleXfs>` +
			`<cellXfs count="2"><xf numFmtId="0" fontId="0" fillId="0" borderId="0" xfId="0"/><xf numFmtId="0" fontId="1" fillId="0" borderId="0" xfId="0" applyFont="1"/></cellXfs>` +
			`</styleSheet>`,
	}

	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			return nil, err
		}
		if _, err := w.Write([]byte(content)); err != nil {
			return nil, err
		}
	}

	sheetXML, err := buildSheetXML(rows)
	if err != nil {
		return nil, err
	}
	sw, err := zw.Create("xl/worksheets/sheet1.xml")
	if err != nil {
		return nil, err
	}
	if _, err := sw.Write(sheetXML); err != nil {
		return nil, err
	}
	if err := zw.Close(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func escapeXML(s string) string {
	var b strings.Builder
	_ = xml.EscapeText(&b, []byte(s))
	return b.String()
}

func inlineCell(col rune, row int, val string, style int) string {
	if val == "" {
		return ""
	}
	ref := fmt.Sprintf("%c%d", col, row)
	if style > 0 {
		return fmt.Sprintf(`<c r="%s" s="%d" t="inlineStr"><is><t>%s</t></is></c>`, ref, style, escapeXML(val))
	}
	return fmt.Sprintf(`<c r="%s" t="inlineStr"><is><t>%s</t></is></c>`, ref, escapeXML(val))
}

func numCell(col rune, row int, val float64) string {
	ref := fmt.Sprintf("%c%d", col, row)
	return fmt.Sprintf(`<c r="%s"><v>%s</v></c>`, ref, formatQty(val))
}

func buildSheetXML(rows []ExportRow) ([]byte, error) {
	var b strings.Builder
	b.WriteString(`<?xml version="1.0" encoding="UTF-8" standalone="yes"?>`)
	b.WriteString(fmt.Sprintf(`<worksheet xmlns="http://schemas.openxmlformats.org/spreadsheetml/2006/main"><dimension ref="A1:H%d"/><sheetData>`, len(rows)+1))

	// Row 1: exact Accurate template headers
	b.WriteString(`<row r="1">`)
	for i, h := range templateHeaders {
		b.WriteString(inlineCell(rune('A'+i), 1, h, 1))
	}
	b.WriteString(`</row>`)

	// Rows 2+: data
	for idx, r := range rows {
		rowNum := idx + 2
		b.WriteString(fmt.Sprintf(`<row r="%d">`, rowNum))
		b.WriteString(inlineCell('A', rowNum, r.ItemName, 0))
		b.WriteString(inlineCell('B', rowNum, r.ItemNo, 0))
		b.WriteString(inlineCell('C', rowNum, r.UnitName, 0))
		b.WriteString(numCell('D', rowNum, r.Quantity))
		b.WriteString(inlineCell('E', rowNum, r.SerialActive, 0))
		b.WriteString(inlineCell('F', rowNum, r.IsProductionBatch, 0))
		b.WriteString(inlineCell('G', rowNum, r.SerialBatchNumbers, 0))
		b.WriteString(inlineCell('H', rowNum, r.BatchQuantities, 0))
		b.WriteString(`</row>`)
	}

	b.WriteString(`</sheetData></worksheet>`)
	return []byte(b.String()), nil
}
