package opname_test

import (
	"archive/zip"
	"bytes"
	"encoding/xml"
	"strings"
	"testing"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/opname"
)

func TestBuildExportRowsAndGenerateExcel(t *testing.T) {
	lines := []model.OpnameLine{
		{
			ID:             1,
			ItemNo:         "UNCOUNTED",
			ItemName:       "Zero Count Item",
			UnitName:       "PCS",
			CountedQty:     0,
			ExportedQty:    0,
		},
		{
			ID:               2,
			ItemNo:           "SIM-STD-MU",
			ItemName:         "Reagen & Alat <Test>",
			UnitName:         "BOX",
			CountedQty:       3,
			ExportedQty:      1,
		},
		{
			ID:               3,
			ItemNo:           "SIM-SN-DEV",
			ItemName:         "Tensi Digital",
			UnitName:         "UNIT",
			CountedQty:       2,
			ManageSN:         true,
			ForceSN:          true,
			SerialNumberType: "UNIQUE",
			Serials: []model.OpnameLineSerial{
				{SerialNumber: "SN-01", Quantity: 1},
				{SerialNumber: "SN-02", Quantity: 1},
			},
		},
		{
			ID:               4,
			ItemNo:           "SIM-BATCH-REG",
			ItemName:         "Anti A",
			UnitName:         "VIAL",
			CountedQty:       7,
			ManageSN:         true,
			ForceSN:          true,
			SerialNumberType: "BATCH",
			Serials: []model.OpnameLineSerial{
				{SerialNumber: "LOT-A", Quantity: 3},
				{SerialNumber: "LOT-B", Quantity: 4},
			},
		},
		{
			ID:               5,
			ItemNo:           "SIM-MISSING-SN",
			ItemName:         "Missing SN Item",
			UnitName:         "UNIT",
			CountedQty:       2,
			ManageSN:         true,
			ForceSN:          true,
			SerialNumberType: "UNIQUE",
		},
	}

	fullRows, fullWarnings := opname.BuildExportRows(lines, opname.ExportModeFull)
	if len(fullRows) != 4 {
		t.Fatalf("expected 4 non-zero rows (omitting counted_qty=0), got %d", len(fullRows))
	}
	if len(fullWarnings) != 1 || !strings.Contains(fullWarnings[0], "SIM-MISSING-SN") {
		t.Fatalf("expected 1 SN warning for SIM-MISSING-SN, got %v", fullWarnings)
	}
	if fullRows[1].SerialActive != "YA" || fullRows[1].IsProductionBatch != "" || fullRows[1].SerialBatchNumbers != "SN-01;SN-02" || fullRows[1].BatchQuantities != "" {
		t.Fatalf("unexpected SN export row: %+v", fullRows[1])
	}
	if fullRows[2].SerialActive != "YA" || fullRows[2].IsProductionBatch != "YA" || fullRows[2].SerialBatchNumbers != "LOT-A;LOT-B" || fullRows[2].BatchQuantities != "3;4" {
		t.Fatalf("unexpected Batch export row: %+v", fullRows[2])
	}

	incRows, _ := opname.BuildExportRows(lines, opname.ExportModeIncremental)
	if len(incRows) != 4 || incRows[0].Quantity != 2 {
		t.Fatalf("expected incremental delta qty=2 for SIM-STD-MU, got %+v", incRows[0])
	}

	xlsxBytes, err := opname.GenerateExcel(fullRows)
	if err != nil {
		t.Fatalf("GenerateExcel: %v", err)
	}
	zr, err := zip.NewReader(bytes.NewReader(xlsxBytes), int64(len(xlsxBytes)))
	if err != nil {
		t.Fatalf("open generated xlsx zip: %v", err)
	}
	var sheetXML []byte
	for _, f := range zr.File {
		if f.Name == "xl/worksheets/sheet1.xml" {
			rc, err := f.Open()
			if err != nil {
				t.Fatal(err)
			}
			var buf bytes.Buffer
			_, _ = buf.ReadFrom(rc)
			_ = rc.Close()
			sheetXML = buf.Bytes()
		}
	}
	if len(sheetXML) == 0 {
		t.Fatal("missing xl/worksheets/sheet1.xml in generated xlsx")
	}
	// Verify valid XML and expected headers + escaped entity
	var doc any
	if err := xml.Unmarshal(sheetXML, &doc); err != nil {
		t.Fatalf("invalid XML in sheet1.xml: %v", err)
	}
	xmlStr := string(sheetXML)
	for _, want := range []string{"Nama Barang", "Kode", "Unit", "Kuantitas", "No. Seri/Produksi Aktif", "Merupakan No. Produksi", "Nomor Unik/Produksi", "Kuantitas Nomor Produksi", "Reagen &amp; Alat &lt;Test&gt;", "LOT-A;LOT-B", "3;4"} {
		if !strings.Contains(xmlStr, want) {
			t.Fatalf("expected %q in generated sheet1.xml", want)
		}
	}
}
