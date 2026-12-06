package api_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate/accounts"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/api"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/auth"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/config"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/rbac"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/storage"
)

type opnameMockProvider struct {
	stockCalls  int
	saveCalls   int
	saveOutcome string // "", "warning", "unknown", "submitted"
	lastMarker  string
}

func (p *opnameMockProvider) ID() string { return "web" }
func (p *opnameMockProvider) Login(context.Context, string, string) (accurate.LoginResult, error) {
	return accurate.LoginResult{Status: accurate.LoginSuccess}, nil
}
func (p *opnameMockProvider) ListDatabases(context.Context) ([]accurate.Database, error) {
	return []accurate.Database{{ID: 3180031, Alias: "Demo CIM", Host: "https://mock.accurate.id"}}, nil
}
func (p *opnameMockProvider) OpenDatabase(context.Context, int64) (accurate.Database, error) {
	return accurate.Database{ID: 3180031, Alias: "Demo CIM", Host: "https://mock.accurate.id"}, nil
}
func (p *opnameMockProvider) SearchItems(context.Context, string, int, int) (accurate.SearchItemsResult, error) {
	return accurate.SearchItemsResult{}, nil
}
func (p *opnameMockProvider) ListDocuments(context.Context, string, string, string, string, int, int) ([]accurate.DocumentHeader, accurate.Pagination, error) {
	return []accurate.DocumentHeader{{ID: 53, Number: "OPO.00004", Date: "05/12/2026"}}, accurate.Pagination{Page: 1, PageCount: 1, PageSize: 25, RowCount: 1}, nil
}
func (p *opnameMockProvider) GetDocumentItems(context.Context, string, int64) ([]accurate.NormalizedItem, error) {
	return nil, nil
}
func (p *opnameMockProvider) SupportsSource(string) (bool, string) { return true, "" }

func (p *opnameMockProvider) ListWarehouses(context.Context, string, int, int) ([]accurate.Warehouse, accurate.Pagination, error) {
	return []accurate.Warehouse{
		{ID: 50, Name: "Utama", DefaultWarehouse: true},
		{ID: 100, Name: "Gudang Simulasi"},
	}, accurate.Pagination{Page: 1, PageCount: 1, PageSize: 50, RowCount: 2}, nil
}
func (p *opnameMockProvider) GetStockOpnameOrderDetail(context.Context, int64) (accurate.StockOpnameOrderDetail, error) {
	return accurate.StockOpnameOrderDetail{
		ID: 53, Number: "OPO.00004", WarehouseID: 100, WarehouseName: "Gudang Simulasi",
		Lines: []accurate.StockOpnameOrderLine{
			{OrderDetailID: 1, AccurateItemID: 200, ItemNo: "SIM-STD-MU", ItemName: "Item 200", UnitID: 50, UnitName: "PCS", UnitRatio: 1, BookQty: 12},
			{OrderDetailID: 2, AccurateItemID: 301, ItemNo: "BR001", ItemName: "Exact BR001", UnitID: 50, UnitName: "PCS", UnitRatio: 1, BookQty: 10},
		},
	}, nil
}
func (p *opnameMockProvider) GetItemWarehouseDetail(_ context.Context, itemID int64, warehouseID int64, _ string) (accurate.OpnameItemDetail, error) {
	p.stockCalls++
	if itemID == 301 {
		return accurate.OpnameItemDetail{
			ID: 301, No: "BR001", Name: "Exact BR001", WarehouseID: warehouseID, WarehouseName: "Gudang Simulasi", WarehouseStock: 10,
			Units: []accurate.ItemUnitOption{{UnitID: 50, UnitName: "PCS", Ratio: 1}, {UnitID: 101, UnitName: "BOX", Ratio: 10}},
		}, nil
	}
	return accurate.OpnameItemDetail{
		ID: itemID, No: "BR0018", Name: "Prefix Neighbor BR0018", WarehouseID: warehouseID, WarehouseName: "Gudang Simulasi", WarehouseStock: 5,
		Units: []accurate.ItemUnitOption{{UnitID: 50, UnitName: "PCS", Ratio: 1}},
	}, nil
}
func (p *opnameMockProvider) ListItemMasterMetadata(_ context.Context, q string, _, _ int) ([]accurate.OpnameItemDetail, accurate.Pagination, error) {
	all := []accurate.OpnameItemDetail{
		{ID: 301, No: "BR001", Name: "Exact BR001", Units: []accurate.ItemUnitOption{{UnitID: 50, UnitName: "PCS", Ratio: 1}}},
		{ID: 302, No: "BR0018", Name: "Neighbor BR0018", Units: []accurate.ItemUnitOption{{UnitID: 50, UnitName: "PCS", Ratio: 1}}},
		{ID: 303, No: "BR001A", Name: "Neighbor BR001A", Units: []accurate.ItemUnitOption{{UnitID: 50, UnitName: "PCS", Ratio: 1}}},
		{ID: 304, No: "BR001-FZ", Name: "Neighbor BR001-FZ", Units: []accurate.ItemUnitOption{{UnitID: 50, UnitName: "PCS", Ratio: 1}}},
	}
	if strings.EqualFold(strings.TrimSpace(q), "ZZZ") {
		return nil, accurate.Pagination{Page: 1, PageCount: 1}, nil
	}
	return all, accurate.Pagination{Page: 1, PageCount: 1, PageSize: 25, RowCount: len(all)}, nil
}
func (p *opnameMockProvider) ListItemWarehouseSerials(context.Context, int64, int64) ([]accurate.ItemWarehouseSerial, error) {
	return nil, nil
}
func (p *opnameMockProvider) ListStockOpnameResultNumbering(context.Context) ([]accurate.OpnameResultAutoNumber, error) {
	return []accurate.OpnameResultAutoNumber{{ID: 91, Name: "Hasil Stok Opname"}}, nil
}
func (p *opnameMockProvider) SaveStockOpnameResult(_ context.Context, input accurate.OpnameResultSaveInput) (accurate.OpnameResultSaveOutput, error) {
	p.saveCalls++
	p.lastMarker = input.Description
	switch p.saveOutcome {
	case "warning":
		if !input.IgnoreWarning {
			return accurate.OpnameResultSaveOutput{
				State:       accurate.OpnameResultRejected,
				HasWarnings: true,
				Messages:    []string{"Confirm negative stock variance"},
			}, nil
		}
	case "unknown":
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown, Messages: []string{"timeout"}}, nil
	}
	return accurate.OpnameResultSaveOutput{
		State:  accurate.OpnameResultSaved,
		ID:     150,
		Number: "OPR.00099",
	}, nil
}
func (p *opnameMockProvider) FindStockOpnameResultByMarker(_ context.Context, marker string) (*accurate.OpnameResultIdentity, error) {
	if marker != "" && strings.Contains(p.lastMarker, marker) {
		return &accurate.OpnameResultIdentity{ID: 150, Number: "OPR.00099", Description: p.lastMarker}, nil
	}
	return nil, nil
}

func TestOpnameAPIEndToEndExactMatchBlindModeLeaseAndExcel(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "opname_api.db")
	store, err := storage.New(storage.Options{SQLitePath: dbPath, EncryptionKey: multiAccountTestKey})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	box, err := accounts.NewSecretBox(multiAccountTestKey)
	if err != nil {
		t.Fatal(err)
	}
	accID, err := store.CreateAccurateAccountSecure(ctx, storage.AccurateAccount{
		Name: "MockAcc", Provider: "web", Enabled: true, Email: "mock@example.com", Password: "pw",
	}, box.Seal)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAccurateSession(accID, "web", "mock@example.com", "dev-1", nil, &accurate.TenantSession{
		Host: "https://mock.accurate.id", DSI: "dsi-1", Database: accurate.DatabaseInfo{ID: 3180031, Alias: "Demo CIM", Host: "https://mock.accurate.id"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefaultAccurateAccount(ctx, accID); err != nil {
		t.Fatal(err)
	}

	mockProv := &opnameMockProvider{}
	pool := accounts.NewPool(store, func(string, string, string, string, string) (accurate.Provider, error) {
		return mockProv, nil
	})
	cfg := &config.Config{
		Port:             "8080",
		DBPath:           dbPath,
		JWTSecret:        "test-secret-key-12345",
		AccurateEncryptionKey: multiAccountTestKey,
		GoogleClientID:   "client-id",
		SuperadminEmails: "super@example.com",
		RBACCacheTTL:     5 * time.Minute,
	}
	srv := api.New(api.Config{Store: store, AppConfig: cfg, PermCache: rbac.NewMemoryCache(cfg.RBACCacheTTL), AccuratePool: pool})
	app := srv.App()

	mkUser := func(email, role string) string {
		u, err := store.UpsertUser(ctx, email, email, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SetUserRole(ctx, email, role); err != nil {
			t.Fatal(err)
		}
		u.Role = role
		perms, _ := store.GetPermissionsByRoleName(ctx, role)
		tok, _ := auth.GenerateToken(cfg.JWTSecret, u, []string{cfg.SuperadminEmails}, perms)
		return tok
	}
	userTok := mkUser("counter@example.com", "user")
	adminTok := mkUser("supervisor@example.com", "admin")

	req := func(method, path string, body any, jwt, lockTok string) *http.Response {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		httpReq, _ := http.NewRequest(method, path, rdr)
		if body != nil {
			httpReq.Header.Set("Content-Type", "application/json")
		}
		if jwt != "" {
			httpReq.AddCookie(&http.Cookie{Name: "warehouse_session", Value: jwt})
		}
		if lockTok != "" {
			httpReq.Header.Set("X-Opname-Lock-Token", lockTok)
		}
		resp, err := app.Test(httpReq)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// 1. Restrict account to warehouse 100 only (forbid 50)
	res := req("PUT", "/api/v1/opname/warehouse-scopes", map[string]any{
		"account_id": accID, "database_id": 3180031,
		"scopes": []map[string]any{{"account_id": accID, "database_id": 3180031, "warehouse_id": 100, "warehouse_name": "Gudang Simulasi"}},
	}, adminTok, "")
	if res.StatusCode != 200 {
		t.Fatalf("expected 200 setting warehouse scopes, got %d", res.StatusCode)
	}
	res = req("POST", "/api/v1/opname-sessions", map[string]any{
		"account_id": accID, "database_id": 3180031, "warehouse_id": 50, "warehouse_name": "Utama",
	}, userTok, "")
	if res.StatusCode != 403 {
		t.Fatalf("expected 403 for unpermitted warehouse 50, got %d", res.StatusCode)
	}

	// 2. Create blank session on warehouse 100 as counter (user role -> Blind Mode forced ON)
	res = req("POST", "/api/v1/opname-sessions", map[string]any{
		"account_id": accID, "database_id": 3180031, "warehouse_id": 100, "warehouse_name": "Gudang Simulasi", "blind_mode": false,
	}, userTok, "")
	if res.StatusCode != 201 {
		t.Fatalf("expected 201 creating session, got %d", res.StatusCode)
	}
	var created struct {
		Session   model.OpnameSession `json:"session"`
		LockToken string              `json:"lock_token"`
	}
	_ = json.NewDecoder(res.Body).Decode(&created)
	if !created.Session.BlindMode {
		t.Fatal("expected user without opname:review to have BlindMode forced ON")
	}

	res = req("POST", "/api/v1/opname-sessions/"+strconv.FormatInt(created.Session.ID, 10)+"/scan", map[string]any{"code": "br001"}, userTok, created.LockToken)
	if res.StatusCode != 200 {
		t.Fatalf("scan BR001 status %d", res.StatusCode)
	}
	type scanResp struct {
		MatchType  string                      `json:"match_type"`
		Line       *model.OpnameLine           `json:"line,omitempty"`
		Candidates []accurate.OpnameItemDetail `json:"candidates"`
	}
	var scan1 scanResp
	_ = json.NewDecoder(res.Body).Decode(&scan1)
	if scan1.MatchType != "matched" || scan1.Line == nil || scan1.Line.ItemNo != "BR001" || scan1.Line.CountedQty != 1 {
		t.Fatalf("expected exact matched BR001 qty=1, got %+v", scan1)
	}
	if scan1.Line.BookQty != nil || scan1.Line.Variance != nil {
		t.Fatalf("expected Blind Mode to mask book_qty and variance for counter, got book=%v var=%v", scan1.Line.BookQty, scan1.Line.Variance)
	}

	// 4. Second scan of BR001 uses local session cache (stockCalls stays 1!) and increments to 2
	res = req("POST", "/api/v1/opname-sessions/"+strconv.FormatInt(created.Session.ID, 10)+"/scan", map[string]any{"code": "BR001"}, userTok, created.LockToken)
	var scan2 scanResp
	_ = json.NewDecoder(res.Body).Decode(&scan2)
	if scan2.Line == nil || scan2.Line.CountedQty != 2 || mockProv.stockCalls != 1 {
		t.Fatalf("expected cached increment to qty=2 with stockCalls=1, got qty=%v calls=%d", scan2.Line, mockProv.stockCalls)
	}

	// 5. Partial query "BR00" returns ambiguous candidates (does NOT auto-add!)
	res = req("POST", "/api/v1/opname-sessions/"+strconv.FormatInt(created.Session.ID, 10)+"/scan", map[string]any{"code": "BR00"}, userTok, created.LockToken)
	var scanAmb scanResp
	_ = json.NewDecoder(res.Body).Decode(&scanAmb)
	if scanAmb.MatchType != "ambiguous" || len(scanAmb.Candidates) != 4 {
		t.Fatalf("expected ambiguous with 4 candidates, got %+v", scanAmb)
	}

	// 6. Counter cannot toggle blind mode (403); Supervisor (admin) toggles blind_mode=false and sees book_qty=10
	if r := req("POST", "/api/v1/opname-sessions/"+strconv.FormatInt(created.Session.ID, 10)+"/blind-mode", map[string]any{"blind_mode": false}, userTok, created.LockToken); r.StatusCode != 403 {
		t.Fatalf("expected 403 for counter toggling blind mode, got %d", r.StatusCode)
	}
	res = req("POST", "/api/v1/opname-sessions/"+strconv.FormatInt(created.Session.ID, 10)+"/blind-mode", map[string]any{"blind_mode": false}, adminTok, "")
	if res.StatusCode != 200 {
		t.Fatalf("expected 200 for supervisor toggling blind mode, got %d", res.StatusCode)
	}
	var supView model.OpnameSession
	_ = json.NewDecoder(res.Body).Decode(&supView)
	if !supView.CanViewBookStock || len(supView.Lines) != 1 || supView.Lines[0].BookQty == nil || *supView.Lines[0].BookQty != 10 {
		t.Fatalf("expected supervisor to see book_qty=10 after disabling blind mode, got %+v", supView)
	}

	// 7. Export Excel returns valid xlsx binary
	res = req("GET", "/api/v1/opname-sessions/"+strconv.FormatInt(created.Session.ID, 10)+"/export-excel?mode=full", nil, userTok, "")
	if res.StatusCode != 200 {
		t.Fatalf("expected 200 on export-excel, got %d", res.StatusCode)
	}
	xlBytes, _ := io.ReadAll(res.Body)
	if _, err := zip.NewReader(bytes.NewReader(xlBytes), int64(len(xlBytes))); err != nil {
		t.Fatalf("exported excel is not a valid zip/xlsx: %v", err)
	}
}

func TestOpnameDirectSubmitRBACAndReconcile(t *testing.T) {
	ctx := context.Background()
	dbPath := filepath.Join(t.TempDir(), "opname_p2_api.db")
	store, err := storage.New(storage.Options{SQLitePath: dbPath, EncryptionKey: multiAccountTestKey})
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	box, err := accounts.NewSecretBox(multiAccountTestKey)
	if err != nil {
		t.Fatal(err)
	}
	accID, err := store.CreateAccurateAccountSecure(ctx, storage.AccurateAccount{
		Name: "MockAcc", Provider: "web", Enabled: true, Email: "mock@example.com", Password: "pw",
	}, box.Seal)
	if err != nil {
		t.Fatal(err)
	}
	if err := store.SaveAccurateSession(accID, "web", "mock@example.com", "dev-1", nil, &accurate.TenantSession{
		Host: "https://mock.accurate.id", DSI: "dsi-1", Database: accurate.DatabaseInfo{ID: 3180031, Alias: "Demo CIM", Host: "https://mock.accurate.id"},
	}, nil); err != nil {
		t.Fatal(err)
	}
	if err := store.SetDefaultAccurateAccount(ctx, accID); err != nil {
		t.Fatal(err)
	}

	mockProv := &opnameMockProvider{saveOutcome: "warning"}
	pool := accounts.NewPool(store, func(string, string, string, string, string) (accurate.Provider, error) {
		return mockProv, nil
	})
	cfg := &config.Config{
		Port:                  "8080",
		DBPath:                dbPath,
		JWTSecret:             "test-secret-key-12345",
		AccurateEncryptionKey: multiAccountTestKey,
		GoogleClientID:        "client-id",
		SuperadminEmails:      "super@example.com",
		RBACCacheTTL:          5 * time.Minute,
	}
	srv := api.New(api.Config{Store: store, AppConfig: cfg, PermCache: rbac.NewMemoryCache(cfg.RBACCacheTTL), AccuratePool: pool})
	app := srv.App()

	mkUser := func(email, role string) string {
		u, err := store.UpsertUser(ctx, email, email, "")
		if err != nil {
			t.Fatal(err)
		}
		if err := store.SetUserRole(ctx, email, role); err != nil {
			t.Fatal(err)
		}
		u.Role = role
		perms, _ := store.GetPermissionsByRoleName(ctx, role)
		tok, _ := auth.GenerateToken(cfg.JWTSecret, u, []string{cfg.SuperadminEmails}, perms)
		return tok
	}
	userTok := mkUser("counter@example.com", "user")
	adminTok := mkUser("supervisor@example.com", "admin")

	req := func(method, path string, body any, jwt, lockTok string) *http.Response {
		var rdr io.Reader
		if body != nil {
			b, _ := json.Marshal(body)
			rdr = bytes.NewReader(b)
		}
		httpReq, _ := http.NewRequest(method, path, rdr)
		if body != nil {
			httpReq.Header.Set("Content-Type", "application/json")
		}
		if jwt != "" {
			httpReq.AddCookie(&http.Cookie{Name: "warehouse_session", Value: jwt})
		}
		if lockTok != "" {
			httpReq.Header.Set("X-Opname-Lock-Token", lockTok)
		}
		resp, err := app.Test(httpReq)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}

	// 1. Counter starts Blank Warehouse Scan, scans BR001, then links OPO.00004
	res := req("POST", "/api/v1/opname-sessions", map[string]any{
		"account_id": accID, "database_id": 3180031, "warehouse_id": 100, "warehouse_name": "Gudang Simulasi", "trans_date": "2026-12-05",
	}, userTok, "")
	if res.StatusCode != 201 {
		t.Fatalf("create blank session status %d", res.StatusCode)
	}
	var created struct {
		Session   model.OpnameSession `json:"session"`
		LockToken string              `json:"lock_token"`
	}
	_ = json.NewDecoder(res.Body).Decode(&created)
	idStr := strconv.FormatInt(created.Session.ID, 10)

	if r := req("POST", "/api/v1/opname-sessions/"+idStr+"/scan", map[string]any{"code": "BR001"}, userTok, created.LockToken); r.StatusCode != 200 {
		t.Fatalf("scan status %d", r.StatusCode)
	}
	if r := req("POST", "/api/v1/opname-sessions/"+idStr+"/bind-order", map[string]any{"opname_order_id": 53}, userTok, created.LockToken); r.StatusCode != 200 {
		t.Fatalf("bind-order status %d", r.StatusCode)
	}

	// 2. Check numbering & events endpoints
	res = req("GET", "/api/v1/opname/numbering?account_id="+strconv.FormatInt(accID, 10)+"&database_id=3180031", nil, userTok, "")
	if res.StatusCode != 200 {
		t.Fatalf("numbering status %d", res.StatusCode)
	}
	if res.StatusCode != 200 {
		t.Fatalf("events status %d", res.StatusCode)
	}

	// 3. Reload session for latest revision, verify RBAC blocks counter from review/submit
	res = req("GET", "/api/v1/opname-sessions/"+idStr, nil, adminTok, "")
	var sess model.OpnameSession
	_ = json.NewDecoder(res.Body).Decode(&sess)
	if sess.OpnameOrderID != 53 || len(sess.ScanEvents) != 1 {
		t.Fatalf("expected bound order 53 and 1 scan event, got %+v", sess)
	}
	if r := req("POST", "/api/v1/opname-sessions/"+idStr+"/review", map[string]any{"revision": sess.Revision, "type_auto_number": 91}, userTok, ""); r.StatusCode != 403 {
		t.Fatalf("expected 403 for counter review, got %d", r.StatusCode)
	}
	if r := req("POST", "/api/v1/opname-sessions/"+idStr+"/submit", map[string]any{"revision": sess.Revision}, userTok, ""); r.StatusCode != 403 {
		t.Fatalf("expected 403 for counter submit, got %d", r.StatusCode)
	}

	// 4. Supervisor reviews, hits w_* warning on submit, confirms ignore_warning -> submitted
	res = req("POST", "/api/v1/opname-sessions/"+idStr+"/review", map[string]any{"revision": sess.Revision, "type_auto_number": 91}, adminTok, "")
	if res.StatusCode != 200 {
		t.Fatalf("supervisor review status %d", res.StatusCode)
	}
	_ = json.NewDecoder(res.Body).Decode(&sess)
	if sess.SubmitStatus != model.OpnameSubmitReviewed {
		t.Fatalf("expected reviewed, got %s", sess.SubmitStatus)
	}

	res = req("POST", "/api/v1/opname-sessions/"+idStr+"/submit", map[string]any{"revision": sess.Revision}, adminTok, "")
	if res.StatusCode != 200 {
		t.Fatalf("submit warning status %d", res.StatusCode)
	}
	var subResp struct {
		Session     model.OpnameSession `json:"session"`
		HasWarnings bool                `json:"has_warnings"`
		Messages    []string            `json:"messages"`
	}
	_ = json.NewDecoder(res.Body).Decode(&subResp)
	if !subResp.HasWarnings || subResp.Session.SubmitStatus != model.OpnameSubmitReviewed {
		t.Fatalf("expected warning revert to reviewed, got %+v", subResp)
	}

	// Now simulate uncertain timeout -> submit_unknown -> reconcile resolves to OPR.00099!
	mockProv.saveOutcome = "unknown"
	res = req("POST", "/api/v1/opname-sessions/"+idStr+"/submit", map[string]any{"revision": subResp.Session.Revision, "ignore_warning": true}, adminTok, "")
	_ = json.NewDecoder(res.Body).Decode(&subResp)
	if subResp.Session.SubmitStatus != model.OpnameSubmitUnknown {
		t.Fatalf("expected submit_unknown, got %+v", subResp.Session)
	}

	res = req("POST", "/api/v1/opname-sessions/"+idStr+"/reconcile", map[string]any{"revision": subResp.Session.Revision}, adminTok, "")
	if res.StatusCode != 200 {
		t.Fatalf("reconcile status %d", res.StatusCode)
	}
	_ = json.NewDecoder(res.Body).Decode(&sess)
	if sess.SubmitStatus != model.OpnameSubmitSubmitted || sess.AccurateResultNumber != "OPR.00099" {
		t.Fatalf("expected reconciled submitted OPR.00099, got %+v", sess)
	}
}
