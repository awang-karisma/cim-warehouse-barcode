package official_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate/provider/official"
)

func TestOfficialOpnameProviderMethods(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/accurate/api/warehouse/list.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s":  true,
			"sp": map[string]any{"page": 1, "pageCount": 1, "pageSize": 50, "rowCount": 1},
			"d":  []map[string]any{{"id": 100, "name": "Gudang Simulasi", "suspended": false}},
		})
	})
	mux.HandleFunc("/accurate/api/stock-opname-order/detail.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": map[string]any{
				"id":          53,
				"number":      "OPO.00004",
				"warehouseId": 100,
				"warehouse":   map[string]any{"id": 100, "name": "Gudang Simulasi"},
				"detailItem": []map[string]any{
					{
						"id":         10,
						"itemId":     200,
						"quantity":   30,
						"itemUnitId": 50,
						"unitRatio":  1,
						"item":       map[string]any{"id": 200, "no": "SIM-STD-MU", "name": "Multi Unit"},
						"itemUnit":   map[string]any{"id": 50, "name": "PCS"},
					},
				},
			},
		})
	})
	mux.HandleFunc("/accurate/api/item/detail.do", func(w http.ResponseWriter, r *http.Request) {
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": map[string]any{
				"id":               200,
				"no":               "SIM-STD-MU",
				"name":             "Multi Unit",
				"unit1Id":          50,
				"unit1Name":        "PCS",
				"unit2Id":          101,
				"unit2Name":        "BOX",
				"ratio2":           10,
				"manageSN":         true,
				"forceSN":          true,
				"serialNumberType": "BATCH",
			},
		})
	})
	mux.HandleFunc("/accurate/api/item/get-stock.do", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Query().Get("warehouseName") != "Gudang Simulasi" {
			t.Fatalf("expected warehouseName=Gudang Simulasi, got %q", r.URL.Query().Get("warehouseName"))
		}
		_ = json.NewEncoder(w).Encode(map[string]any{
			"s": true,
			"d": map[string]any{"availableStock": 30},
		})
	})

	srv := httptest.NewServer(mux)
	defer srv.Close()

	p := official.New("token-xyz", official.WithBaseURL(srv.URL), official.WithSignatureSecret("sig"))
	p.SetSession(srv.URL, "sess-1", accurate.Database{ID: 1, Alias: "Demo", Host: srv.URL})
	ctx := context.Background()

	whs, _, err := p.ListWarehouses(ctx, "", 1, 50)
	if err != nil || len(whs) != 1 || whs[0].ID != 100 {
		t.Fatalf("unexpected warehouses: %+v err=%v", whs, err)
	}
	soo, err := p.GetStockOpnameOrderDetail(ctx, 53)
	if err != nil || soo.WarehouseID != 100 || len(soo.Lines) != 1 {
		t.Fatalf("unexpected SOO: %+v err=%v", soo, err)
	}
	det, err := p.GetItemWarehouseDetail(ctx, 200, 100, "Gudang Simulasi")
	if err != nil {
		t.Fatalf("GetItemWarehouseDetail: %v", err)
	}
	if det.WarehouseStock != 30 || len(det.Units) != 2 || det.SerialNumberType != "BATCH" || !det.ForceSN {
		t.Fatalf("unexpected item detail: %+v", det)
	}
}
