package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate/provider/web"
)

func TestWebOpnameProviderMethods(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/accurate/inventory/lookup-search-warehouse.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": []map[string]any{
				{"id": 50, "name": "Utama", "defaultWarehouse": true, "suspended": false},
				{"id": 100, "name": "Gudang Simulasi", "defaultWarehouse": false, "suspended": false},
				{"id": 999, "name": "Archived", "suspended": true},
			},
			"sp": map[string]any{"page": 1, "pageCount": 1, "pageSize": 50, "rowCount": 3},
		})
	})
	mux.HandleFunc("/accurate/inventory/detail-stock-opname-order.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": map[string]any{
				"id":          53,
				"number":      "OPO.00004",
				"transDate":   "05/12/2026",
				"status":      "ON_PROGRESS",
				"statusName":  "Dalam Penghitungan",
				"warehouseId": 100,
				"warehouse":   map[string]any{"id": 100, "name": "Gudang Simulasi"},
				"detailItem": []map[string]any{
					{
						"id":         10,
						"itemId":     200,
						"quantity":   30.0,
						"itemUnitId": 50,
						"unitRatio":  1.0,
						"hasOpname":  false,
						"item":       map[string]any{"id": 200, "no": "SIM-STD-MU", "name": "Multi Unit", "upcNo": "SIM-STD-MU", "serialNumberType": "UNIQUE_NUMBER"},
						"itemUnit":   map[string]any{"id": 50, "name": "PCS"},
					},
				},
			},
		})
	})
	mux.HandleFunc("/accurate/inventory/view-itemstock-bywarehouse.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": map[string]any{
				"id":               200,
				"no":               "SIM-STD-MU",
				"name":             "Multi Unit",
				"upcNo":            "SIM-STD-MU",
				"manageSN":         false,
				"manageExpired":    false,
				"serialNumberType": "UNIQUE",
				"unit1Id":          50,
				"unit2Id":          101,
				"ratio2":           10.0,
				"detailWarehouseData": []map[string]any{
					{"id": 50, "name": "Utama", "balance": 15.0, "unit1Quantity": 15.0},
					{"id": 100, "name": "Gudang Simulasi", "balance": 30.0, "unit1Quantity": 30.0},
				},
			},
		})
	})
	mux.HandleFunc("/accurate/inventory/detail-item.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": map[string]any{
				"unit1Name": "PCS",
				"unit2Name": "BOX",
				"forceSN":   false,
			},
		})
	})
	mux.HandleFunc("/accurate/inventory/search-item.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s":  true,
			"sp": map[string]any{"page": 1, "pageCount": 1, "pageSize": 50, "rowCount": 2},
			"d": []map[string]any{
				{"id": 202, "no": "SIM-SN-DEV", "name": "Medical Device", "unit1Id": 151, "unit1Name": "UNIT", "manageSN": true, "forceSN": true, "serialNumberType": "UNIQUE"},
				{"id": 251, "no": "SIM-BATCH-REG", "name": "Lab Reagent", "unit1Id": 52, "unit1Name": "VIAL", "manageSN": true, "forceSN": true, "manageExpired": true, "serialNumberType": "BATCH"},
			},
		})
	})
	mux.HandleFunc("/accurate/inventory/view-itemserialnumber-stock.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": map[string]any{
				"detailSerialNumberData": []map[string]any{
					{"number": "SN-SIM-003", "remainingStock": 1.0, "expiredDate": nil},
					{"number": "SN-EMPTY", "remainingStock": 0.0, "expiredDate": nil},
				},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := web.New("test@example.com", "pw", nil)
	p.SetTenantSession(&accurate.TenantSession{
		Host:     srv.URL,
		DSI:      "test-dsi",
		Database: accurate.DatabaseInfo{ID: 1, Alias: "Demo CIM", Host: srv.URL},
	})
	ctx := context.Background()

	whs, _, err := p.ListWarehouses(ctx, "", 1, 50)
	if err != nil {
		t.Fatalf("ListWarehouses: %v", err)
	}
	if len(whs) != 2 {
		t.Fatalf("expected 2 non-suspended warehouses, got %d", len(whs))
	}

	soo, err := p.GetStockOpnameOrderDetail(ctx, 53)
	if err != nil {
		t.Fatalf("GetStockOpnameOrderDetail: %v", err)
	}
	if soo.WarehouseID != 100 || len(soo.Lines) != 1 || soo.Lines[0].BookQty != 30 {
		t.Fatalf("unexpected SOO detail: %+v", soo)
	}

	det, err := p.GetItemWarehouseDetail(ctx, 200, 100, "Gudang Simulasi")
	if err != nil {
		t.Fatalf("GetItemWarehouseDetail: %v", err)
	}
	if det.WarehouseStock != 30 {
		t.Fatalf("expected Gudang Simulasi stock 30 (not Utama 15 or total 45), got %v", det.WarehouseStock)
	}
	if len(det.Units) != 2 || det.Units[0].UnitName != "PCS" || det.Units[1].UnitName != "BOX" || det.Units[1].Ratio != 10 {
		t.Fatalf("unexpected units: %+v", det.Units)
	}
	if det.ManageSN || det.SerialNumberType != "" {
		t.Fatalf("expected normalized empty SerialNumberType when ManageSN=false, got %+v", det)
	}

	meta, _, err := p.ListItemMasterMetadata(ctx, "", 1, 50)
	if err != nil {
		t.Fatalf("ListItemMasterMetadata: %v", err)
	}
	if len(meta) != 2 || meta[0].SerialNumberType != "UNIQUE" || meta[1].SerialNumberType != "BATCH" || !meta[1].ManageExpired {
		t.Fatalf("unexpected metadata: %+v", meta)
	}

	sers, err := p.ListItemWarehouseSerials(ctx, 202, 100)
	if err != nil {
		t.Fatalf("ListItemWarehouseSerials: %v", err)
	}
	if len(sers) != 1 || sers[0].Number != "SN-SIM-003" {
		t.Fatalf("unexpected serials: %+v", sers)
	}
}

func TestWebOpnameSubmitAndReconcile(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/accurate/inventory/init-stock-opname-result.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": map[string]any{
				"autoNumberList": []map[string]any{
					{"id": 91, "name": "Hasil Stok Opname", "transactionType": "OPR", "suspended": false},
					{"id": 92, "name": "Suspended", "transactionType": "OPR", "suspended": true},
					{"id": 90, "name": "OPO", "transactionType": "OPO", "suspended": false},
				},
			},
		})
	})
	var lastForm map[string]string
	saveMode := "saved"
	mux.HandleFunc("/accurate/inventory/save-stock-opname-result.do", func(w http.ResponseWriter, r *http.Request) {
		if err := r.ParseForm(); err != nil {
			t.Fatalf("ParseForm: %v", err)
		}
		lastForm = make(map[string]string, len(r.PostForm))
		for k, v := range r.PostForm {
			if len(v) > 0 {
				lastForm[k] = v[0]
			}
		}
		switch saveMode {
		case "saved":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"s": true,
				"r": map[string]any{"id": 150, "number": "OPR.00004"},
			})
		case "warning":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"s": false,
				"d": map[string]any{"w_stock": []string{"Confirm negative variance"}},
			})
		case "duplicate":
			_ = json.NewEncoder(w).Encode(map[string]any{
				"s": false,
				"d": map[string]any{"": []string{"Data ini tidak dapat disimpan karena sudah pernah tersimpan sebelumnya. Lakukan pemeriksaan pada data yang baru masuk"}},
			})
		case "error500":
			w.WriteHeader(http.StatusInternalServerError)
		}
	})
	mux.HandleFunc("/accurate/inventory/search-stock-opname-result.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": []map[string]any{
				{"id": 150, "number": "OPR.00004", "description": "[WB-OPN-7-999] shift check"},
			},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := web.New("test@example.com", "pw", nil)
	p.SetTenantSession(&accurate.TenantSession{
		Host:     srv.URL,
		DSI:      "test-dsi",
		Database: accurate.DatabaseInfo{ID: 1, Alias: "Demo CIM", Host: srv.URL},
	})
	ctx := context.Background()

	nums, err := p.ListStockOpnameResultNumbering(ctx)
	if err != nil || len(nums) != 1 || nums[0].ID != 91 {
		t.Fatalf("unexpected numbering: %+v err=%v", nums, err)
	}

	input := accurate.OpnameResultSaveInput{
		UniqueDataNumber: 999,
		TypeAutoNumber:   91,
		OpnameOrderID:    52,
		TransDate:        "2026-12-05",
		Description:      "[WB-OPN-7-999] shift check",
		Lines: []accurate.OpnameResultSaveLine{
			{
				AccurateItemID:   202,
				ItemNo:           "SIM-SN-DEV",
				ItemUnitID:       151,
				UnitName:         "UNIT",
				UnitRatio:        1,
				Quantity:         1,
				ManageSN:         true,
				SerialNumberType: "UNIQUE",
				Serials: []accurate.OpnameResultSerial{
					{SerialNumber: "SN-SIM-003", Quantity: 1, ExpiredDate: "2027-12-31"},
				},
			},
		},
	}

	out, err := p.SaveStockOpnameResult(ctx, input)
	if err != nil || out.State != accurate.OpnameResultSaved || out.ID != 150 || out.Number != "OPR.00004" {
		t.Fatalf("expected saved OPR.00004, got %+v err=%v", out, err)
	}
	if lastForm["param.orderId"] != "52" || lastForm["param.transDate"] != "05/12/2026" || lastForm["param.detailItem[0].detailSerialNumber[0].serialNumber.number"] != "SN-SIM-003" || lastForm["param.detailItem[0].detailSerialNumber[0].expiredDate"] != "31/12/2027" {
		t.Fatalf("unexpected flat param.* payload: %+v", lastForm)
	}

	saveMode = "warning"
	out, err = p.SaveStockOpnameResult(ctx, input)
	if err != nil || out.State != accurate.OpnameResultRejected || !out.HasWarnings {
		t.Fatalf("expected warning rejection, got %+v err=%v", out, err)
	}

	saveMode = "duplicate"
	out, err = p.SaveStockOpnameResult(ctx, input)
	if err != nil || out.State != accurate.OpnameResultUnknown {
		t.Fatalf("expected unknown on duplicate uniqueDataNumber, got %+v err=%v", out, err)
	}

	saveMode = "error500"
	out, err = p.SaveStockOpnameResult(ctx, input)
	if err != nil || out.State != accurate.OpnameResultUnknown {
		t.Fatalf("expected unknown on HTTP 500, got %+v err=%v", out, err)
	}

	found, err := p.FindStockOpnameResultByMarker(ctx, "[WB-OPN-7-999]")
	if err != nil || found == nil || found.ID != 150 || !strings.Contains(found.Description, "[WB-OPN-7-999]") {
		t.Fatalf("expected reconciled OPR.00004, got %+v err=%v", found, err)
	}
}
