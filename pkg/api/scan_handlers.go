package api

import (
	"context"
	"errors"
	"net/http"
	"strings"

	"github.com/danielgtaylor/huma/v2"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/storage"
)

type scanLookupInput struct {
	AccountID  int64  `query:"accountId"`
	DatabaseID int64  `query:"databaseId"`
	Code       string `query:"code"`
}

type scanLookupOutput struct {
	Body struct {
		MatchType  string                   `json:"match_type"` // "exact" | "ambiguous" | "not_found"
		Alias      *model.ItemBarcode       `json:"alias,omitempty"`
		Item       *accurate.InventoryItem  `json:"item,omitempty"`
		Candidates []accurate.InventoryItem `json:"candidates"`
	}
}

type listBarcodeAliasesInput struct {
	AccountID  int64  `query:"accountId"`
	DatabaseID int64  `query:"databaseId"`
	Query      string `query:"q"`
}

type listBarcodeAliasesOutput struct {
	Body struct {
		Items []model.ItemBarcode `json:"items"`
	}
}

type upsertBarcodeAliasInput struct {
	Body struct {
		AccountID      int64   `json:"account_id"`
		DatabaseID     int64   `json:"database_id"`
		Barcode        string  `json:"barcode"`
		AccurateItemID int64   `json:"accurate_item_id"`
		ItemNo         string  `json:"item_no"`
		ItemName       string  `json:"item_name"`
		UnitName       string  `json:"unit_name"`
		QtyPerScan     float64 `json:"qty_per_scan"`
		IsCarton       bool    `json:"is_carton"`
		Notes          string  `json:"notes"`
	}
}

type upsertBarcodeAliasOutput struct {
	Body model.ItemBarcode
}

type deleteBarcodeAliasInput struct {
	ID int64 `path:"id"`
}

func (s *Server) registerScanRoutes(api huma.API) {
	huma.Register(api, huma.Operation{
		OperationID: "scanLookup",
		Method:      http.MethodGet,
		Path:        "/api/v1/accurate/scan-lookup",
		Summary:     "Deterministic barcode lookup (local alias -> exact upcNo -> exact item no)",
		Tags:        []string{"Scanner"},
	}, s.handleScanLookup)

	huma.Register(api, huma.Operation{
		OperationID: "listBarcodeAliases",
		Method:      http.MethodGet,
		Path:        "/api/v1/barcode-aliases",
		Summary:     "List local barcode aliases for an Accurate account and database",
		Tags:        []string{"Scanner"},
	}, s.handleListBarcodeAliases)

	huma.Register(api, huma.Operation{
		OperationID: "upsertBarcodeAlias",
		Method:      http.MethodPost,
		Path:        "/api/v1/barcode-aliases",
		Summary:     "Create or update a local barcode alias",
		Tags:        []string{"Scanner"},
	}, s.handleUpsertBarcodeAlias)

	huma.Register(api, huma.Operation{
		OperationID: "deleteBarcodeAlias",
		Method:      http.MethodDelete,
		Path:        "/api/v1/barcode-aliases/{id}",
		Summary:     "Delete a local barcode alias",
		Tags:        []string{"Scanner"},
	}, s.handleDeleteBarcodeAlias)
}

func (s *Server) handleScanLookup(ctx context.Context, input *scanLookupInput) (*scanLookupOutput, error) {
	if !s.hasOpnamePermission(ctx, model.PermAccurateRead) {
		return nil, huma.Error403Forbidden("Missing permission: accurate:read")
	}
	code := strings.TrimSpace(input.Code)
	if code == "" {
		return nil, huma.Error422UnprocessableEntity("code is required")
	}

	resolved, account, provider, _, err := s.opnameBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	// 1. Check local item_barcodes alias table first
	if alias, err := s.store.FindItemBarcode(ctx, account.ID, input.DatabaseID, code); err == nil {
		out := &scanLookupOutput{}
		out.Body.MatchType = "exact"
		out.Body.Alias = &alias
		out.Body.Candidates = []accurate.InventoryItem{}
		return out, nil
	}

	// 2. Query Accurate SearchItems and require exact upcNo or no match
	res, err := provider.SearchItems(ctx, code, 1, 25)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to search Accurate items")
	}

	var exactUPC []accurate.InventoryItem
	var exactNo []accurate.InventoryItem
	for _, it := range res.Items {
		if it.UPCNo != "" && strings.EqualFold(strings.TrimSpace(it.UPCNo), code) {
			exactUPC = append(exactUPC, it)
		} else if strings.EqualFold(strings.TrimSpace(it.No), code) {
			exactNo = append(exactNo, it)
		}
	}

	out := &scanLookupOutput{}
	if len(exactUPC) == 1 {
		out.Body.MatchType = "exact"
		out.Body.Item = &exactUPC[0]
		out.Body.Candidates = []accurate.InventoryItem{}
		return out, nil
	}
	if len(exactUPC) > 1 {
		out.Body.MatchType = "ambiguous"
		out.Body.Candidates = exactUPC
		return out, nil
	}
	if len(exactNo) == 1 {
		out.Body.MatchType = "exact"
		out.Body.Item = &exactNo[0]
		out.Body.Candidates = []accurate.InventoryItem{}
		return out, nil
	}
	if len(exactNo) > 1 {
		out.Body.MatchType = "ambiguous"
		out.Body.Candidates = exactNo
		return out, nil
	}

	out.Body.MatchType = "not_found"
	if res.Items == nil {
		res.Items = []accurate.InventoryItem{}
	}
	out.Body.Candidates = res.Items
	return out, nil
}

func (s *Server) handleListBarcodeAliases(ctx context.Context, input *listBarcodeAliasesInput) (*listBarcodeAliasesOutput, error) {
	if !s.hasOpnamePermission(ctx, model.PermAccurateRead) {
		return nil, huma.Error403Forbidden("Missing permission: accurate:read")
	}
	if input.AccountID <= 0 || input.DatabaseID <= 0 {
		return nil, huma.Error422UnprocessableEntity("accountId and databaseId are required")
	}
	items, err := s.store.ListItemBarcodes(ctx, input.AccountID, input.DatabaseID, input.Query)
	if err != nil {
		return nil, huma.Error500InternalServerError("Unable to list barcode aliases")
	}
	return &listBarcodeAliasesOutput{Body: struct {
		Items []model.ItemBarcode `json:"items"`
	}{Items: items}}, nil
}

func (s *Server) handleUpsertBarcodeAlias(ctx context.Context, input *upsertBarcodeAliasInput) (*upsertBarcodeAliasOutput, error) {
	if !s.hasOpnamePermission(ctx, model.PermAccurateRead) {
		return nil, huma.Error403Forbidden("Missing permission: accurate:read")
	}
	if input.Body.AccountID <= 0 || input.Body.DatabaseID <= 0 || strings.TrimSpace(input.Body.Barcode) == "" || input.Body.AccurateItemID <= 0 {
		return nil, huma.Error422UnprocessableEntity("account_id, database_id, barcode, and accurate_item_id are required")
	}
	alias, err := s.store.UpsertItemBarcode(ctx, storage.CreateItemBarcodeInput{
		AccountID:      input.Body.AccountID,
		DatabaseID:     input.Body.DatabaseID,
		Barcode:        input.Body.Barcode,
		AccurateItemID: input.Body.AccurateItemID,
		ItemNo:         input.Body.ItemNo,
		ItemName:       input.Body.ItemName,
		UnitName:       input.Body.UnitName,
		QtyPerScan:     input.Body.QtyPerScan,
		IsCarton:       input.Body.IsCarton,
		Notes:          input.Body.Notes,
		CreatedBy:      receivingActor(ctx),
	})
	if err != nil {
		return nil, huma.Error500InternalServerError("Unable to save barcode alias")
	}
	return &upsertBarcodeAliasOutput{Body: alias}, nil
}

func (s *Server) handleDeleteBarcodeAlias(ctx context.Context, input *deleteBarcodeAliasInput) (*struct{}, error) {
	if !s.hasOpnamePermission(ctx, model.PermAccurateRead) {
		return nil, huma.Error403Forbidden("Missing permission: accurate:read")
	}
	if err := s.store.DeleteItemBarcode(ctx, input.ID); err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return nil, huma.Error404NotFound("Barcode alias not found")
		}
		return nil, huma.Error500InternalServerError("Unable to delete barcode alias")
	}
	return nil, nil
}
