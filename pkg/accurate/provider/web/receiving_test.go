package web_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"net/url"
	"testing"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate/provider/web"
)

func TestReceiveItemProtocol(t *testing.T) {
	mux := http.NewServeMux()
	server := httptest.NewServer(mux)
	defer server.Close()
	mustForm := func(t *testing.T, r *http.Request) url.Values {
		t.Helper()
		if err := r.ParseForm(); err != nil {
			t.Fatal(err)
		}
		if r.Form.Get("_dsi") != "fixture-dsi" {
			t.Fatalf("_dsi=%q", r.Form.Get("_dsi"))
		}
		return r.Form
	}
	mux.HandleFunc("/accurate/vendor/init-receive-item.do", func(w http.ResponseWriter, r *http.Request) {
		mustForm(t, r)
		_, _ = w.Write([]byte(`{"s":true,"d":{"autoNumberList":[{"id":69,"name":"RI","transactionType":"RI"},{"id":69,"name":"duplicate","transactionType":"RI"},{"id":7,"name":"other","transactionType":"SI"}]}}`))
	})
	mux.HandleFunc("/accurate/vendor/lookup-search-vendor.do", func(w http.ResponseWriter, r *http.Request) {
		form := mustForm(t, r)
		if form.Get("keywords") != "Vendor" {
			t.Fatalf("keywords=%q", form.Get("keywords"))
		}
		_, _ = w.Write([]byte(`{"s":true,"sp":{"page":1,"pageCount":1,"pageSize":25,"rowCount":1},"d":[{"id":53,"vendorNo":"V-53","name":"Vendor"}]}`))
	})
	mux.HandleFunc("/accurate/inventory/lookup-search-warehouse.do", func(w http.ResponseWriter, r *http.Request) {
		mustForm(t, r)
		_, _ = w.Write([]byte(`{"s":true,"sp":{"page":1,"pageCount":1,"pageSize":25,"rowCount":2},"d":[{"id":50,"name":"Main","suspended":false},{"id":51,"name":"Blocked","suspended":true}]}`))
	})
	mux.HandleFunc("/accurate/vendor/detail-lookup-vendor.do", func(w http.ResponseWriter, r *http.Request) {
		mustForm(t, r)
		_, _ = w.Write([]byte(`{"s":true,"d":{"id":53,"vendorNo":"V-53","currencyId":50,"branchId":50}}`))
	})
	mux.HandleFunc("/accurate/inventory/detail-lookup-item-receive-item.do", func(w http.ResponseWriter, r *http.Request) {
		mustForm(t, r)
		_, _ = w.Write([]byte(`{"s":true,"d":{"id":173,"no":"pMp002","name":"Fixture","unit1Id":52,"unit1":{"name":"PCS"},"manageSN":false,"manageExpired":false}}`))
	})
	mux.HandleFunc("/accurate/vendor/bg-save-receive-item.do", func(w http.ResponseWriter, r *http.Request) {
		form := mustForm(t, r)
		var payload map[string]any
		if err := json.Unmarshal([]byte(form.Get("_param")), &payload); err != nil {
			t.Fatal(err)
		}
		if payload["id"] != nil || payload["uniqueDataNumber"] != float64(1764921600000) || payload["ignoreWarning"] != false {
			t.Fatalf("payload=%#v", payload)
		}
		if _, exists := payload["purchaseOrder"]; exists {
			t.Fatalf("unexpected PO payload: %#v", payload)
		}
		lines := payload["detailItem"].([]any)
		line := lines[0].(map[string]any)
		if line["_status"] != "insert" || line["quantity"] != 17.5 || line["itemUnitId"] != float64(52) || line["warehouseId"] != float64(50) || line["unitRatio"] != float64(1) {
			t.Fatalf("line=%#v", line)
		}
		if _, exists := line["unitPrice"]; exists {
			t.Fatalf("unexpected unitPrice: %#v", line)
		}
		_, _ = w.Write([]byte(`{"s":true,"b":"bg-1"}`))
	})
	mux.HandleFunc("/accurate/company/bg-proc-response.do", func(w http.ResponseWriter, r *http.Request) {
		form := mustForm(t, r)
		if form.Get("bgPid") != "bg-1" {
			t.Fatalf("bgPid=%q", form.Get("bgPid"))
		}
		_, _ = w.Write([]byte(`{"s":true,"d":{"bgPid":"bg-1","status":"FINISHED","response":{"s":true,"r":{"id":55,"number":"RI.TEST.0001"}}}}`))
	})
	mux.HandleFunc("/accurate/vendor/view-receive-item.do", func(w http.ResponseWriter, r *http.Request) {
		mustForm(t, r)
		_, _ = w.Write([]byte(`{"s":true,"d":{"id":55,"number":"RI.TEST.0001","vendorId":53,"receiveNumber":"SJ-FIXTURE-1","description":"[WB-RCV-1-1764921600000] delivery"}}`))
	})

	provider := web.New("", "", accurate.NewClient(server.Client().Transport))
	session := &accurate.TenantSession{Host: server.URL, DSI: "fixture-dsi"}
	ctx := context.Background()
	numbering, err := provider.ListReceiveItemNumbering(ctx, session)
	if err != nil || len(numbering) != 1 || numbering[0].ID != 69 {
		t.Fatalf("numbering=%#v err=%v", numbering, err)
	}
	vendors, page, err := provider.SearchReceiveItemVendors(ctx, session, "Vendor", 1, 25)
	if err != nil || len(vendors) != 1 || page.RowCount != 1 {
		t.Fatalf("vendors=%#v page=%#v err=%v", vendors, page, err)
	}
	warehouses, _, err := provider.SearchReceiveItemWarehouses(ctx, session, "", 1, 25)
	if err != nil || len(warehouses) != 1 || warehouses[0].ID != 50 {
		t.Fatalf("warehouses=%#v err=%v", warehouses, err)
	}
	vendor, err := provider.GetReceiveItemVendor(ctx, session, 53)
	if err != nil || vendor.CurrencyID != 50 || vendor.BranchID != 50 {
		t.Fatalf("vendor=%#v err=%v", vendor, err)
	}
	item, err := provider.GetReceiveItemInventory(ctx, session, 173, 53)
	if err != nil || item.No != "pMp002" || item.UnitID != 52 || item.UnitName != "PCS" {
		t.Fatalf("item=%#v err=%v", item, err)
	}
	queued, err := provider.EnqueueReceiveItem(ctx, session, web.ReceiveItemSave{UniqueDataNumber: 1764921600000, TypeAutoNumber: 69, VendorID: 53, CurrencyID: 50, BranchID: 50, TransDate: "05/12/2026", ShipDate: "05/12/2026", ReceiveNumber: "SJ-FIXTURE-1", Description: "[WB-RCV-1-1764921600000] delivery", DetailItem: []web.ReceiveItemSaveLine{{ItemID: 173, DetailName: "Fixture", Quantity: 17.5, ItemUnitID: 52, WarehouseID: 50}}})
	if err != nil || queued.State != web.ReceiveItemPending || queued.JobPID != "bg-1" {
		t.Fatalf("queued=%#v err=%v", queued, err)
	}
	saved, err := provider.PollReceiveItem(ctx, session, queued.JobPID)
	if err != nil || saved.State != web.ReceiveItemSaved || saved.ID != 55 || saved.Number != "RI.TEST.0001" {
		t.Fatalf("saved=%#v err=%v", saved, err)
	}
	identity, err := provider.ViewReceiveItemIdentity(ctx, session, 55)
	if err != nil || identity.VendorID != 53 || identity.ReceiveNumber != "SJ-FIXTURE-1" {
		t.Fatalf("identity=%#v err=%v", identity, err)
	}
}

func TestReceiveItemDuplicateIsUnknown(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"s":false,"d":{" ":["Data ini tidak dapat disimpan karena sudah pernah tersimpan sebelumnya. Lakukan pemeriksaan pada data yang baru masuk"]}}`))
	}))
	defer server.Close()
	provider := web.New("", "", accurate.NewClient(server.Client().Transport))
	result, err := provider.EnqueueReceiveItem(context.Background(), &accurate.TenantSession{Host: server.URL, DSI: "fixture-dsi"}, web.ReceiveItemSave{})
	if err != nil || result.State != web.ReceiveItemUnknown {
		t.Fatalf("result=%#v err=%v", result, err)
	}
}
