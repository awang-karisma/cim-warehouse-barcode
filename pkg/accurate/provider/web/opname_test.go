package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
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
