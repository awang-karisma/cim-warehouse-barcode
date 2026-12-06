package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate/adapter"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/auth"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/opname"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/storage"
	"github.com/danielgtaylor/huma/v2"
	"github.com/gofiber/fiber/v3"
)

func opnameStorageError(err error) error {
	if errors.Is(err, storage.ErrNotFound) {
		return huma.Error404NotFound("Opname session or line not found")
	}
	if errors.Is(err, storage.ErrOpnameLocked) {
		return huma.Error409Conflict(err.Error())
	}
	if errors.Is(err, storage.ErrOpnameCompleted) {
		return huma.Error409Conflict("Opname session is completed; reopen it before editing")
	}
	if errors.Is(err, storage.ErrOpnameConflict) {
		return huma.Error409Conflict(err.Error())
	}
	return huma.Error500InternalServerError("Failed to process Stock Opname operation")
}

func (s *Server) hasOpnamePermission(ctx context.Context, perm model.Permission) bool {
	if s.appConfig == nil || s.appConfig.GoogleClientID == "" {
		return true
	}
	claims := claimsFromContext(ctx)
	if claims == nil {
		return false
	}
	if model.UserRole(claims.Role) == model.RoleSuperadmin || s.appConfig.IsSuperadmin(claims.Email) {
		return true
	}
	for _, p := range claims.Permissions {
		if p == string(perm) {
			return true
		}
	}
	return false
}

func (s *Server) maskOpnameSession(ctx context.Context, sess model.OpnameSession) model.OpnameSession {
	_ = ctx
	sess.CanViewBookStock = !sess.BlindMode
	if !sess.CanViewBookStock {
		for i := range sess.Lines {
			sess.Lines[i].BookQty = nil
			sess.Lines[i].Variance = nil
		}
	}
	return sess
}

func (s *Server) maskOpnameLine(ctx context.Context, sess model.OpnameSession, line model.OpnameLine) model.OpnameLine {
	_ = ctx
	if sess.BlindMode {
		line.BookQty = nil
		line.Variance = nil
	}
	return line
}

func (s *Server) opnameBoundAccount(ctx context.Context, accountID, databaseID int64) (*Server, *storage.AccurateAccount, accurate.Provider, string, error) {
	if accountID <= 0 || databaseID <= 0 {
		return nil, nil, nil, "", huma.Error422UnprocessableEntity("account_id and database_id must be positive")
	}
	resolved, account, err := s.resolveAccurateAccount(ctx, &accountID)
	if err != nil {
		return nil, nil, nil, "", err
	}
	fail := func(e error) (*Server, *storage.AccurateAccount, accurate.Provider, string, error) {
		resolved.releaseAccountOperation()
		return nil, nil, nil, "", e
	}
	status := resolved.accurateSession.Status()
	if !status.Connected || status.Database == nil || status.Database.ID != databaseID {
		return fail(huma.Error401Unauthorized("Connect the selected Accurate account and database before continuing"))
	}
	return resolved, account, resolved.accurateProvider, status.Database.Alias, nil
}

// --- DTOs ---

type opnameAccount struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	Provider      string `json:"provider"`
	DatabaseID    int64  `json:"database_id"`
	DatabaseAlias string `json:"database_alias"`
	Connected     bool   `json:"connected"`
}
type opnameAccountsOutput struct {
	Body struct {
		Items []opnameAccount `json:"items"`
	}
}

type opnameLookupInput struct {
	AccountID  int64  `query:"account_id"`
	DatabaseID int64  `query:"database_id"`
	Q          string `query:"q"`
	Page       int    `query:"page" default:"1"`
}

type opnameWarehousesOutput struct {
	Body struct {
		Items      []accurate.Warehouse `json:"items"`
		Restricted bool                 `json:"restricted"`
		HasMore    bool                 `json:"has_more"`
	}
}

type opnameOrdersOutput struct {
	Body struct {
		Items   []accurate.DocumentHeader `json:"items"`
		HasMore bool                      `json:"has_more"`
	}
}

type opnameItemsOutput struct {
	Body struct {
		Items   []accurate.OpnameItemDetail `json:"items"`
		HasMore bool                        `json:"has_more"`
	}
}

type opnameWarehouseScopesInput struct {
	AccountID  int64 `query:"account_id"`
	DatabaseID int64 `query:"database_id"`
}
type opnameWarehouseScopesOutput struct {
	Body struct {
		Items []model.OpnameWarehouseScope `json:"items"`
	}
}
type opnameSetWarehouseScopesInput struct {
	Body struct {
		AccountID  int64                        `json:"account_id"`
		DatabaseID int64                        `json:"database_id"`
		Scopes     []model.OpnameWarehouseScope `json:"scopes"`
	}
}

type opnameListInput struct {
	Page      int    `query:"page" default:"1"`
	LockToken string `header:"X-Opname-Lock-Token"`
}
type opnameListOutput struct {
	Body struct {
		Items   []model.OpnameSession `json:"items"`
		HasMore bool                  `json:"has_more"`
	}
}

type opnameIDInput struct {
	ID        int64  `path:"id"`
	LockToken string `header:"X-Opname-Lock-Token"`
}
type opnameSessionOutput struct {
	Body model.OpnameSession
}
type opnameSessionWithLockOutput struct {
	Body struct {
		Session   model.OpnameSession `json:"session"`
		LockToken string              `json:"lock_token"`
	}
}

type opnameCreateInput struct {
	Body struct {
		AccountID     int64  `json:"account_id"`
		DatabaseID    int64  `json:"database_id"`
		OpnameOrderID int64  `json:"opname_order_id,omitempty"`
		WarehouseID   int64  `json:"warehouse_id,omitempty"`
		WarehouseName string `json:"warehouse_name,omitempty"`
		BlindMode     *bool  `json:"blind_mode,omitempty"`
		TransDate     string `json:"trans_date,omitempty"`
		Notes         string `json:"notes,omitempty"`
	}
}

type opnameBlindModeInput struct {
	ID        int64  `path:"id"`
	LockToken string `header:"X-Opname-Lock-Token"`
	Body      struct {
		BlindMode bool `json:"blind_mode"`
	}
}

type opnameCompleteInput struct {
	ID        int64  `path:"id"`
	LockToken string `header:"X-Opname-Lock-Token"`
	Body      struct {
		Completed bool `json:"completed"`
	}
}

type opnameScanInput struct {
	ID        int64  `path:"id"`
	LockToken string `header:"X-Opname-Lock-Token"`
	Body      struct {
		Code           string  `json:"code,omitempty"`
		AccurateItemID int64   `json:"accurate_item_id,omitempty"`
		UnitName       string  `json:"unit_name,omitempty"`
		DeltaQty       float64 `json:"delta_qty,omitempty"`
	}
}

type opnameScanOutput struct {
	Body struct {
		MatchType  string                      `json:"match_type"` // "matched" | "ambiguous" | "not_found"
		Line       *model.OpnameLine           `json:"line,omitempty"`
		Candidates []accurate.OpnameItemDetail `json:"candidates"`
	}
}

type opnameLineUpdateInput struct {
	ID        int64  `path:"id"`
	LineID    int64  `path:"lineId"`
	LockToken string `header:"X-Opname-Lock-Token"`
	Body      struct {
		CountedQty *float64 `json:"counted_qty,omitempty"`
		UnitID     *int64   `json:"unit_id,omitempty"`
		UnitName   *string  `json:"unit_name,omitempty"`
		UnitRatio  *float64 `json:"unit_ratio,omitempty"`
		Notes      *string  `json:"notes,omitempty"`
	}
}

type opnameLineOutput struct {
	Body model.OpnameLine
}

type opnameLineSerialsInput struct {
	ID        int64  `path:"id"`
	LineID    int64  `path:"lineId"`
	LockToken string `header:"X-Opname-Lock-Token"`
	Body      struct {
		SyncCount bool                     `json:"sync_count"`
		Serials   []model.OpnameLineSerial `json:"serials"`
	}
}

type opnameLineAccurateSerialsInput struct {
	ID     int64 `path:"id"`
	LineID int64 `path:"lineId"`
}
type opnameLineAccurateSerialsOutput struct {
	Body struct {
		Items []accurate.ItemWarehouseSerial `json:"items"`
	}
}

type opnameRefreshStockInput struct {
	ID        int64  `path:"id"`
	LockToken string `header:"X-Opname-Lock-Token"`
	Body      struct {
		AccurateItemID int64 `json:"accurate_item_id,omitempty"`
	}
}

type opnameExportPreviewInput struct {
	ID   int64  `path:"id"`
	Mode string `query:"mode" default:"full"`
}
type opnameExportPreviewOutput struct {
	Body struct {
		Mode     string   `json:"mode"`
		RowCount int      `json:"row_count"`
		Warnings []string `json:"warnings"`
	}
}

// --- Handlers ---

func (s *Server) handleOpnameAccounts(ctx context.Context, input *struct{}) (*opnameAccountsOutput, error) {
	accounts, err := s.store.ListAccurateAccounts(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Unable to load Accurate accounts")
	}
	out := &opnameAccountsOutput{}
	out.Body.Items = make([]opnameAccount, 0)
	for _, account := range accounts {
		if !account.Enabled {
			continue
		}
		resolved, _, err := s.resolveAccurateAccount(ctx, &account.ID)
		if err != nil {
			return nil, err
		}
		status := resolved.accurateSession.Status()
		resolved.releaseAccountOperation()
		if status.Database == nil {
			continue
		}
		out.Body.Items = append(out.Body.Items, opnameAccount{
			ID:            account.ID,
			Name:          account.Name,
			Provider:      account.Provider,
			DatabaseID:    status.Database.ID,
			DatabaseAlias: status.Database.Alias,
			Connected:     status.Connected,
		})
	}
	return out, nil
}

func (s *Server) handleOpnameWarehouses(ctx context.Context, input *opnameLookupInput) (*opnameWarehousesOutput, error) {
	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	items, page, err := adapter.ListWarehouses(ctx, provider, input.Q, input.Page, 50)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to list Accurate warehouses")
	}

	scopes, err := s.store.GetOpnameWarehouseScopes(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, huma.Error500InternalServerError("Unable to read warehouse restrictions")
	}
	out := &opnameWarehousesOutput{}
	if len(scopes) > 0 {
		allowed := make(map[int64]struct{}, len(scopes))
		for _, sc := range scopes {
			allowed[sc.WarehouseID] = struct{}{}
		}
		filtered := make([]accurate.Warehouse, 0, len(scopes))
		for _, w := range items {
			if _, ok := allowed[w.ID]; ok {
				filtered = append(filtered, w)
			}
		}
		out.Body.Items = filtered
		out.Body.Restricted = true
	} else {
		out.Body.Items = items
	}
	out.Body.HasMore = page.Page < page.PageCount
	return out, nil
}

func (s *Server) handleGetOpnameWarehouseScopes(ctx context.Context, input *opnameWarehouseScopesInput) (*opnameWarehouseScopesOutput, error) {
	if input.AccountID <= 0 || input.DatabaseID <= 0 {
		return nil, huma.Error422UnprocessableEntity("account_id and database_id must be positive")
	}
	items, err := s.store.GetOpnameWarehouseScopes(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, huma.Error500InternalServerError("Unable to load warehouse restrictions")
	}
	out := &opnameWarehouseScopesOutput{}
	out.Body.Items = items
	return out, nil
}

func (s *Server) handleSetOpnameWarehouseScopes(ctx context.Context, input *opnameSetWarehouseScopesInput) (*opnameWarehouseScopesOutput, error) {
	if input.Body.AccountID <= 0 || input.Body.DatabaseID <= 0 {
		return nil, huma.Error422UnprocessableEntity("account_id and database_id must be positive")
	}
	if err := s.store.SetOpnameWarehouseScopes(ctx, input.Body.AccountID, input.Body.DatabaseID, input.Body.Scopes); err != nil {
		return nil, huma.Error500InternalServerError("Unable to save warehouse restrictions")
	}
	items, err := s.store.GetOpnameWarehouseScopes(ctx, input.Body.AccountID, input.Body.DatabaseID)
	if err != nil {
		return nil, huma.Error500InternalServerError("Unable to reload warehouse restrictions")
	}
	out := &opnameWarehouseScopesOutput{}
	out.Body.Items = items
	return out, nil
}

func (s *Server) handleOpnameOrders(ctx context.Context, input *opnameLookupInput) (*opnameOrdersOutput, error) {
	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	docs, page, err := provider.ListDocuments(ctx, string(accurate.SourceStockOpnameOrder), input.Q, "", "", input.Page, 25)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to list Accurate Stock Opname Orders")
	}
	out := &opnameOrdersOutput{}
	out.Body.Items = docs
	out.Body.HasMore = page.Page < page.PageCount
	return out, nil
}

func (s *Server) handleOpnameItems(ctx context.Context, input *opnameLookupInput) (*opnameItemsOutput, error) {
	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	items, page, err := adapter.ListItemMasterMetadata(ctx, provider, input.Q, input.Page, 25)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to search Accurate items")
	}
	out := &opnameItemsOutput{}
	out.Body.Items = items
	out.Body.HasMore = page.Page < page.PageCount
	return out, nil
}

func (s *Server) checkWarehousePermitted(ctx context.Context, accountID, databaseID, warehouseID int64) error {
	scopes, err := s.store.GetOpnameWarehouseScopes(ctx, accountID, databaseID)
	if err != nil {
		return huma.Error500InternalServerError("Unable to verify warehouse restriction")
	}
	if len(scopes) == 0 {
		return nil
	}
	for _, sc := range scopes {
		if sc.WarehouseID == warehouseID {
			return nil
		}
	}
	return huma.Error403Forbidden("Selected warehouse is not permitted for this Accurate account")
}

func bulkMetadataByItemID(ctx context.Context, provider accurate.Provider) map[int64]accurate.OpnameItemDetail {
	meta := make(map[int64]accurate.OpnameItemDetail)
	for page := 1; page <= 10; page++ {
		items, pg, err := adapter.ListItemMasterMetadata(ctx, provider, "", page, 200)
		if err != nil {
			break
		}
		for _, it := range items {
			meta[it.ID] = it
		}
		if page >= pg.PageCount || len(items) == 0 {
			break
		}
	}
	return meta
}

func (s *Server) handleCreateOpnameSession(ctx context.Context, input *opnameCreateInput) (*opnameSessionWithLockOutput, error) {
	resolved, account, provider, dbAlias, err := s.opnameBoundAccount(ctx, input.Body.AccountID, input.Body.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	transDate := strings.TrimSpace(input.Body.TransDate)
	if transDate == "" {
		transDate = time.Now().Format("2006-01-02")
	} else if _, err := time.Parse("2006-01-02", transDate); err != nil {
		return nil, huma.Error422UnprocessableEntity("trans_date must be YYYY-MM-DD")
	}

	blindMode := true
	if input.Body.BlindMode != nil && s.hasOpnamePermission(ctx, model.PermOpnameReview) {
		blindMode = *input.Body.BlindMode
	}

	warehouseID := input.Body.WarehouseID
	warehouseName := strings.TrimSpace(input.Body.WarehouseName)
	orderNumber := ""
	var seeds []storage.OpnameLineSeed

	if input.Body.OpnameOrderID > 0 {
		soo, err := adapter.GetStockOpnameOrderDetail(ctx, provider, input.Body.OpnameOrderID)
		if err != nil {
			if errors.Is(err, accurate.ErrSessionExpired) {
				return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
			}
			return nil, huma.Error502BadGateway("Unable to load Stock Opname Order from Accurate")
		}
		if soo.WarehouseID <= 0 {
			return nil, huma.Error422UnprocessableEntity("Selected Stock Opname Order has no warehouse")
		}
		warehouseID = soo.WarehouseID
		warehouseName = soo.WarehouseName
		orderNumber = soo.Number

		if err := s.checkWarehousePermitted(ctx, account.ID, input.Body.DatabaseID, warehouseID); err != nil {
			return nil, err
		}

		metaMap := bulkMetadataByItemID(ctx, provider)
		seeds = make([]storage.OpnameLineSeed, 0, len(soo.Lines))
		for _, line := range soo.Lines {
			seed := storage.OpnameLineSeed{
				OrderDetailID:    line.OrderDetailID,
				AccurateItemID:   line.AccurateItemID,
				ItemNo:           line.ItemNo,
				ItemName:         line.ItemName,
				UPCNo:            line.UPCNo,
				UnitID:           line.UnitID,
				UnitName:         line.UnitName,
				UnitRatio:        line.UnitRatio,
				AvailableUnits:   line.Units,
				BookQty:          line.BookQty,
				StockFetched:     true,
				SerialNumberType: line.SerialNumberType,
			}
			if m, ok := metaMap[line.AccurateItemID]; ok {
				seed.ManageSN = m.ManageSN
				seed.ForceSN = m.ForceSN
				seed.ManageExpired = m.ManageExpired
				seed.SerialNumberType = m.SerialNumberType
				if len(m.Units) > 0 {
					seed.AvailableUnits = m.Units
					// Ensure unit defaults to smallest unit (Unit1) when SOO line uses a larger unit or matches Unit1
					if seed.UnitName == "" {
						seed.UnitID = m.Units[0].UnitID
						seed.UnitName = m.Units[0].UnitName
						seed.UnitRatio = m.Units[0].Ratio
					}
				}
			}
			seeds = append(seeds, seed)
		}
	} else {
		if warehouseID <= 0 {
			return nil, huma.Error422UnprocessableEntity("Select either a Stock Opname Order or a warehouse")
		}
		if err := s.checkWarehousePermitted(ctx, account.ID, input.Body.DatabaseID, warehouseID); err != nil {
			return nil, err
		}
	}

	sess, lockToken, err := s.store.CreateOpnameSession(ctx, storage.CreateOpnameSessionInput{
		AccountID:         account.ID,
		DatabaseID:        input.Body.DatabaseID,
		AccountName:       account.Name,
		DatabaseAlias:     dbAlias,
		OpnameOrderID:     input.Body.OpnameOrderID,
		OpnameOrderNumber: orderNumber,
		WarehouseID:       warehouseID,
		WarehouseName:     warehouseName,
		BlindMode:         blindMode,
		TransDate:         transDate,
		Notes:             strings.TrimSpace(input.Body.Notes),
		CreatedBy:         receivingActor(ctx),
		Lines:             seeds,
	})
	if err != nil {
		return nil, opnameStorageError(err)
	}
	out := &opnameSessionWithLockOutput{}
	out.Body.Session = s.maskOpnameSession(ctx, sess)
	out.Body.LockToken = lockToken
	return out, nil
}

func (s *Server) handleListOpnameSessions(ctx context.Context, input *opnameListInput) (*opnameListOutput, error) {
	page := 1
	lockToken := ""
	if input != nil {
		if input.Page > 0 {
			page = input.Page
		}
		lockToken = input.LockToken
	}
	items, more, err := s.store.ListOpnameSessions(ctx, page, lockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	for i := range items {
		items[i] = s.maskOpnameSession(ctx, items[i])
	}
	out := &opnameListOutput{}
	out.Body.Items = items
	out.Body.HasMore = more
	return out, nil
}

func (s *Server) handleGetOpnameSession(ctx context.Context, input *opnameIDInput) (*opnameSessionOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, input.LockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, sess)}, nil
}

func (s *Server) handleTakeOverOpnameLock(ctx context.Context, input *opnameIDInput) (*opnameSessionWithLockOutput, error) {
	allowOther := s.hasOpnamePermission(ctx, model.PermOpnameReview)
	sess, token, err := s.store.TakeOverOpnameLock(ctx, input.ID, receivingActor(ctx), allowOther)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	out := &opnameSessionWithLockOutput{}
	out.Body.Session = s.maskOpnameSession(ctx, sess)
	out.Body.LockToken = token
	return out, nil
}

func (s *Server) handleSetOpnameBlindMode(ctx context.Context, input *opnameBlindModeInput) (*opnameSessionOutput, error) {
	sess, err := s.store.SetOpnameBlindMode(ctx, input.ID, input.Body.BlindMode, input.LockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, sess)}, nil
}

func (s *Server) handleCompleteOpnameSession(ctx context.Context, input *opnameCompleteInput) (*opnameSessionOutput, error) {
	sess, err := s.store.CompleteOpnameSession(ctx, input.ID, input.LockToken, input.Body.Completed)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, sess)}, nil
}

func (s *Server) handleScanOpnameItem(ctx context.Context, input *opnameScanInput) (*opnameScanOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, input.LockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	if sess.Status == model.OpnameStatusCompleted || (sess.SubmitStatus != model.OpnameSubmitDraft && sess.SubmitStatus != model.OpnameSubmitFailed && sess.SubmitStatus != "") {
		return nil, huma.Error409Conflict("Opname session is frozen/submitted; reopen it before scanning")
	}
	if !sess.IsLockOwner {
		return nil, huma.Error409Conflict(fmt.Sprintf("Session is locked by %s. Take over to edit.", sess.LockedBy))
	}

	delta := input.Body.DeltaQty
	if !finite(delta) || delta <= 0 {
		delta = 1
	}
	code := strings.TrimSpace(input.Body.Code)
	requestedUnit := strings.TrimSpace(input.Body.UnitName)

	// Case 1: Explicit item selection (from autocomplete popup) OR exact match in cached session lines
	if input.Body.AccurateItemID > 0 {
		var existing *model.OpnameLine
		for i := range sess.Lines {
			if sess.Lines[i].AccurateItemID == input.Body.AccurateItemID && (requestedUnit == "" || strings.EqualFold(sess.Lines[i].UnitName, requestedUnit)) {
				existing = &sess.Lines[i]
				break
			}
		}
		if existing != nil {
			line, err := s.store.ScanOpnameItem(ctx, sess.ID, input.LockToken, storage.OpnameLineSeed{
				AccurateItemID: existing.AccurateItemID,
				ItemNo:         existing.ItemNo,
				ItemName:       existing.ItemName,
				UPCNo:          existing.UPCNo,
				UnitID:         existing.UnitID,
				UnitName:       existing.UnitName,
				UnitRatio:      existing.UnitRatio,
				AvailableUnits: existing.AvailableUnits,
				Actor:          receivingActor(ctx),
				ScannedCode:    code,
			}, delta)
			if err != nil {
				return nil, opnameStorageError(err)
			}
			masked := s.maskOpnameLine(ctx, sess, line)
			return &opnameScanOutput{Body: struct {
				MatchType  string                      `json:"match_type"`
				Line       *model.OpnameLine           `json:"line,omitempty"`
				Candidates []accurate.OpnameItemDetail `json:"candidates"`
			}{MatchType: "matched", Line: &masked, Candidates: []accurate.OpnameItemDetail{}}}, nil
		}

		// Not in local cache yet -> fetch warehouse-specific stock + units from Accurate and cache in session!
		resolved, _, provider, _, err := s.opnameBoundAccount(ctx, sess.AccountID, sess.DatabaseID)
		if err != nil {
			return nil, err
		}
		defer resolved.releaseAccountOperation()

		det, err := adapter.GetItemWarehouseDetail(ctx, provider, input.Body.AccurateItemID, sess.WarehouseID, sess.WarehouseName)
		if err != nil {
			if errors.Is(err, accurate.ErrSessionExpired) {
				return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
			}
			return nil, huma.Error502BadGateway("Unable to fetch warehouse stock for item")
		}
		unitID, unitName, unitRatio := pickOpnameUnit(det, requestedUnit)
		line, err := s.store.ScanOpnameItem(ctx, sess.ID, input.LockToken, storage.OpnameLineSeed{
			AccurateItemID:   det.ID,
			ItemNo:           det.No,
			ItemName:         det.Name,
			UPCNo:            det.UPCNo,
			UnitID:           unitID,
			UnitName:         unitName,
			UnitRatio:        unitRatio,
			AvailableUnits:   det.Units,
			ManageSN:         det.ManageSN,
			ForceSN:          det.ForceSN,
			ManageExpired:    det.ManageExpired,
			SerialNumberType: det.SerialNumberType,
			BookQty:          det.WarehouseStock,
			StockFetched:     true,
			Actor:            receivingActor(ctx),
			ScannedCode:      code,
		}, delta)
		if err != nil {
			return nil, opnameStorageError(err)
		}
		masked := s.maskOpnameLine(ctx, sess, line)
		return &opnameScanOutput{Body: struct {
			MatchType  string                      `json:"match_type"`
			Line       *model.OpnameLine           `json:"line,omitempty"`
			Candidates []accurate.OpnameItemDetail `json:"candidates"`
		}{MatchType: "matched", Line: &masked, Candidates: []accurate.OpnameItemDetail{}}}, nil
	}

	if code == "" {
		return nil, huma.Error422UnprocessableEntity("Item code is required")
	}

	// Case 2: Check local session cache first by exact Kode Barang (case-insensitive)
	localMatches, err := s.store.FindOpnameLinesByExactCode(ctx, sess.ID, code)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	if len(localMatches) > 0 {
		chosen := localMatches[0]
		for _, m := range localMatches {
			if requestedUnit != "" && strings.EqualFold(m.UnitName, requestedUnit) {
				chosen = m
				break
			}
			if requestedUnit == "" && m.UnitRatio == 1 {
				chosen = m
				break
			}
		}
		line, err := s.store.ScanOpnameItem(ctx, sess.ID, input.LockToken, storage.OpnameLineSeed{
			AccurateItemID: chosen.AccurateItemID,
			ItemNo:         chosen.ItemNo,
			ItemName:       chosen.ItemName,
			UPCNo:          chosen.UPCNo,
			UnitID:         chosen.UnitID,
			UnitName:       chosen.UnitName,
			UnitRatio:      chosen.UnitRatio,
			AvailableUnits: chosen.AvailableUnits,
			Actor:          receivingActor(ctx),
			ScannedCode:    code,
		}, delta)
		if err != nil {
			return nil, opnameStorageError(err)
		}
		masked := s.maskOpnameLine(ctx, sess, line)
		return &opnameScanOutput{Body: struct {
			MatchType  string                      `json:"match_type"`
			Line       *model.OpnameLine           `json:"line,omitempty"`
			Candidates []accurate.OpnameItemDetail `json:"candidates"`
		}{MatchType: "matched", Line: &masked, Candidates: []accurate.OpnameItemDetail{}}}, nil
	}

	// Case 3: Query Accurate item master; on Enter, exact ItemNo match wins over prefix neighbors (BR001 vs BR0018)
	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, sess.AccountID, sess.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	candidates, _, err := adapter.ListItemMasterMetadata(ctx, provider, code, 1, 25)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to search Accurate items")
	}

	var exact *accurate.OpnameItemDetail
	for i := range candidates {
		if strings.EqualFold(strings.TrimSpace(candidates[i].No), code) {
			exact = &candidates[i]
			break
		}
	}
	if exact == nil {
		matchType := "ambiguous"
		if len(candidates) == 0 {
			matchType = "not_found"
		}
		return &opnameScanOutput{Body: struct {
			MatchType  string                      `json:"match_type"`
			Line       *model.OpnameLine           `json:"line,omitempty"`
			Candidates []accurate.OpnameItemDetail `json:"candidates"`
		}{MatchType: matchType, Candidates: candidates}}, nil
	}

	// Fetch exact per-warehouse stock for the matched SKU and cache in session
	det, err := adapter.GetItemWarehouseDetail(ctx, provider, exact.ID, sess.WarehouseID, sess.WarehouseName)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to fetch warehouse stock for item")
	}
	unitID, unitName, unitRatio := pickOpnameUnit(det, requestedUnit)
	line, err := s.store.ScanOpnameItem(ctx, sess.ID, input.LockToken, storage.OpnameLineSeed{
		AccurateItemID:   det.ID,
		ItemNo:           det.No,
		ItemName:         det.Name,
		UPCNo:            det.UPCNo,
		UnitID:           unitID,
		UnitName:         unitName,
		UnitRatio:        unitRatio,
		AvailableUnits:   det.Units,
		ManageSN:         det.ManageSN,
		ForceSN:          det.ForceSN,
		ManageExpired:    det.ManageExpired,
		SerialNumberType: det.SerialNumberType,
		BookQty:          det.WarehouseStock,
		StockFetched:     true,
		Actor:            receivingActor(ctx),
		ScannedCode:      code,
	}, delta)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	masked := s.maskOpnameLine(ctx, sess, line)
	return &opnameScanOutput{Body: struct {
		MatchType  string                      `json:"match_type"`
		Line       *model.OpnameLine           `json:"line,omitempty"`
		Candidates []accurate.OpnameItemDetail `json:"candidates"`
	}{MatchType: "matched", Line: &masked, Candidates: []accurate.OpnameItemDetail{}}}, nil
}

func pickOpnameUnit(det accurate.OpnameItemDetail, requested string) (int64, string, float64) {
	if requested != "" {
		for _, u := range det.Units {
			if strings.EqualFold(u.UnitName, requested) {
				return u.UnitID, u.UnitName, u.Ratio
			}
		}
	}
	if len(det.Units) > 0 {
		return det.Units[0].UnitID, det.Units[0].UnitName, det.Units[0].Ratio
	}
	return 0, "PCS", 1
}

func (s *Server) handleUpdateOpnameLine(ctx context.Context, input *opnameLineUpdateInput) (*opnameLineOutput, error) {
	if input.Body.CountedQty != nil && (!finite(*input.Body.CountedQty) || *input.Body.CountedQty < 0) {
		return nil, huma.Error422UnprocessableEntity("counted_qty must be finite and nonnegative")
	}
	if input.Body.UnitRatio != nil && (!finite(*input.Body.UnitRatio) || *input.Body.UnitRatio <= 0) {
		return nil, huma.Error422UnprocessableEntity("unit_ratio must be positive")
	}
	sess, err := s.store.GetOpnameSession(ctx, input.ID, input.LockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	line, err := s.store.UpdateOpnameLine(ctx, input.ID, input.LineID, input.LockToken, storage.OpnameLinePatch{
		CountedQty: input.Body.CountedQty,
		UnitID:     input.Body.UnitID,
		UnitName:   input.Body.UnitName,
		UnitRatio:  input.Body.UnitRatio,
		Notes:      input.Body.Notes,
	})
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameLineOutput{Body: s.maskOpnameLine(ctx, sess, line)}, nil
}

func (s *Server) handleSetOpnameLineSerials(ctx context.Context, input *opnameLineSerialsInput) (*opnameLineOutput, error) {
	for _, ser := range input.Body.Serials {
		if !finite(ser.Quantity) || ser.Quantity < 0 {
			return nil, huma.Error422UnprocessableEntity("serial/batch quantity must be nonnegative")
		}
	}
	sess, err := s.store.GetOpnameSession(ctx, input.ID, input.LockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	line, err := s.store.SetOpnameLineSerials(ctx, input.ID, input.LineID, input.LockToken, input.Body.Serials, input.Body.SyncCount)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameLineOutput{Body: s.maskOpnameLine(ctx, sess, line)}, nil
}

func (s *Server) handleGetOpnameLineAccurateSerials(ctx context.Context, input *opnameLineAccurateSerialsInput) (*opnameLineAccurateSerialsOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, "")
	if err != nil {
		return nil, opnameStorageError(err)
	}
	var targetItemID int64
	for _, l := range sess.Lines {
		if l.ID == input.LineID {
			targetItemID = l.AccurateItemID
			break
		}
	}
	if targetItemID == 0 {
		return nil, huma.Error404NotFound("Opname line not found")
	}
	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, sess.AccountID, sess.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	items, err := adapter.ListItemWarehouseSerials(ctx, provider, targetItemID, sess.WarehouseID)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to load item serial/batch stock")
	}
	out := &opnameLineAccurateSerialsOutput{}
	out.Body.Items = items
	return out, nil
}

func (s *Server) handleRefreshOpnameStock(ctx context.Context, input *opnameRefreshStockInput) (*opnameSessionOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, input.LockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, sess.AccountID, sess.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	if input.Body.AccurateItemID > 0 {
		det, err := adapter.GetItemWarehouseDetail(ctx, provider, input.Body.AccurateItemID, sess.WarehouseID, sess.WarehouseName)
		if err != nil {
			if errors.Is(err, accurate.ErrSessionExpired) {
				return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
			}
			return nil, huma.Error502BadGateway("Unable to refresh item stock from Accurate")
		}
		if err := s.store.RefreshOpnameItemStock(ctx, sess.ID, det); err != nil {
			return nil, opnameStorageError(err)
		}
	} else if sess.OpnameOrderID > 0 {
		soo, err := adapter.GetStockOpnameOrderDetail(ctx, provider, sess.OpnameOrderID)
		if err != nil {
			if errors.Is(err, accurate.ErrSessionExpired) {
				return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
			}
			return nil, huma.Error502BadGateway("Unable to refresh Stock Opname Order from Accurate")
		}
		metaMap := bulkMetadataByItemID(ctx, provider)
		for _, line := range soo.Lines {
			det := accurate.OpnameItemDetail{
				ID:               line.AccurateItemID,
				WarehouseStock:   line.BookQty,
				SerialNumberType: line.SerialNumberType,
				Units:            line.Units,
			}
			if m, ok := metaMap[line.AccurateItemID]; ok {
				det.ManageSN = m.ManageSN
				det.ForceSN = m.ForceSN
				det.ManageExpired = m.ManageExpired
				det.SerialNumberType = m.SerialNumberType
				det.Units = m.Units
			}
			if err := s.store.RefreshOpnameItemStock(ctx, sess.ID, det); err != nil {
				return nil, opnameStorageError(err)
			}
		}
	} else {
		seen := make(map[int64]struct{})
		for _, line := range sess.Lines {
			if _, ok := seen[line.AccurateItemID]; ok {
				continue
			}
			seen[line.AccurateItemID] = struct{}{}
			det, err := adapter.GetItemWarehouseDetail(ctx, provider, line.AccurateItemID, sess.WarehouseID, sess.WarehouseName)
			if err != nil {
				if errors.Is(err, accurate.ErrSessionExpired) {
					return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
				}
				return nil, huma.Error502BadGateway("Unable to refresh warehouse stock from Accurate")
			}
			if err := s.store.RefreshOpnameItemStock(ctx, sess.ID, det); err != nil {
				return nil, opnameStorageError(err)
			}
		}
	}

	updated, err := s.store.GetOpnameSession(ctx, sess.ID, input.LockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, updated)}, nil
}

func normalizeExportMode(raw string) opname.ExportMode {
	if strings.EqualFold(strings.TrimSpace(raw), string(opname.ExportModeIncremental)) {
		return opname.ExportModeIncremental
	}
	return opname.ExportModeFull
}

func (s *Server) handleOpnameExportPreview(ctx context.Context, input *opnameExportPreviewInput) (*opnameExportPreviewOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, "")
	if err != nil {
		return nil, opnameStorageError(err)
	}
	mode := normalizeExportMode(input.Mode)
	rows, warnings := opname.BuildExportRows(sess.Lines, mode)
	out := &opnameExportPreviewOutput{}
	out.Body.Mode = string(mode)
	out.Body.RowCount = len(rows)
	out.Body.Warnings = warnings
	return out, nil
}

// handleOpnameExportExcel is a raw Fiber binary download route protected by opname:export.
func (s *Server) handleOpnameExportExcel(c fiber.Ctx) error {
	if err := s.requirePermission(c, string(model.PermOpnameExport)); err != nil {
		return err
	}
	id, err := strconv.ParseInt(c.Params("id"), 10, 64)
	if err != nil || id <= 0 {
		return fiber.NewError(fiber.StatusBadRequest, "invalid opname session id")
	}
	ctx := c.Context()
	sess, err := s.store.GetOpnameSession(ctx, id, "")
	if err != nil {
		if errors.Is(err, storage.ErrNotFound) {
			return fiber.NewError(fiber.StatusNotFound, "opname session not found")
		}
		return fiber.NewError(fiber.StatusInternalServerError, "failed to load opname session")
	}

	mode := normalizeExportMode(c.Query("mode"))
	rows, _ := opname.BuildExportRows(sess.Lines, mode)
	if len(rows) == 0 {
		return fiber.NewError(fiber.StatusConflict, "no counted items available to export for the selected mode")
	}
	xlsxBytes, err := opname.GenerateExcel(rows)
	if err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to generate Excel workbook")
	}

	actor := receivingActor(ctx)
	if claims, ok := c.Locals("user").(*auth.Claims); ok && claims != nil && claims.Email != "" {
		actor = claims.Email
	}
	records := make([]storage.OpnameLineExportRecord, 0, len(rows))
	for _, r := range rows {
		records = append(records, storage.OpnameLineExportRecord{
			LineID:      r.LineID,
			ExportedQty: r.TargetExportedQty,
		})
	}
	if _, err := s.store.RecordOpnameExportBatch(ctx, sess.ID, string(mode), records, actor); err != nil {
		return fiber.NewError(fiber.StatusInternalServerError, "failed to record export batch")
	}

	filename := fmt.Sprintf("stock-opname-%d-%s.xlsx", sess.ID, string(mode))
	if sess.OpnameOrderNumber != "" {
		safeNum := strings.ReplaceAll(sess.OpnameOrderNumber, "/", "-")
		filename = fmt.Sprintf("stock-opname-%s-%s.xlsx", safeNum, string(mode))
	}
	c.Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
	c.Set("Content-Disposition", fmt.Sprintf(`attachment; filename="%s"`, filename))
	return c.Send(xlsxBytes)
}

// --- Numbering, Bind Order, Scan Events, Review, Submit & Reconcile ---

type opnameNumberingOutput struct {
	Body struct {
		Items []accurate.OpnameResultAutoNumber `json:"items"`
	}
}

func (s *Server) handleOpnameNumbering(ctx context.Context, input *opnameLookupInput) (*opnameNumberingOutput, error) {
	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	items, err := adapter.ListStockOpnameResultNumbering(ctx, provider)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to load Stock Opname Result numbering from Accurate")
	}
	out := &opnameNumberingOutput{}
	out.Body.Items = items
	return out, nil
}

type opnameBindOrderInput struct {
	ID        int64  `path:"id"`
	LockToken string `header:"X-Opname-Lock-Token"`
	Body      struct {
		OpnameOrderID int64 `json:"opname_order_id"`
	}
}

func (s *Server) handleBindOpnameOrder(ctx context.Context, input *opnameBindOrderInput) (*opnameSessionOutput, error) {
	if input.Body.OpnameOrderID <= 0 {
		return nil, huma.Error422UnprocessableEntity("opname_order_id must be positive")
	}
	sess, err := s.store.GetOpnameSession(ctx, input.ID, input.LockToken)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	if !sess.IsLockOwner {
		return nil, huma.Error409Conflict(fmt.Sprintf("Session is locked by %s. Take over to link an order.", sess.LockedBy))
	}
	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, sess.AccountID, sess.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	soo, err := adapter.GetStockOpnameOrderDetail(ctx, provider, input.Body.OpnameOrderID)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return nil, huma.Error502BadGateway("Unable to load Stock Opname Order from Accurate")
	}
	if soo.WarehouseID != sess.WarehouseID {
		return nil, huma.Error422UnprocessableEntity(fmt.Sprintf("Perintah Stok Opname %s belongs to warehouse %s, not %s", soo.Number, soo.WarehouseName, sess.WarehouseName))
	}

	metaMap := bulkMetadataByItemID(ctx, provider)
	seeds := make([]storage.OpnameLineSeed, 0, len(soo.Lines))
	for _, line := range soo.Lines {
		seed := storage.OpnameLineSeed{
			OrderDetailID:    line.OrderDetailID,
			AccurateItemID:   line.AccurateItemID,
			ItemNo:           line.ItemNo,
			ItemName:         line.ItemName,
			UPCNo:            line.UPCNo,
			UnitID:           line.UnitID,
			UnitName:         line.UnitName,
			UnitRatio:        line.UnitRatio,
			AvailableUnits:   line.Units,
			BookQty:          line.BookQty,
			StockFetched:     true,
			SerialNumberType: line.SerialNumberType,
		}
		if m, ok := metaMap[line.AccurateItemID]; ok {
			seed.ManageSN = m.ManageSN
			seed.ForceSN = m.ForceSN
			seed.ManageExpired = m.ManageExpired
			seed.SerialNumberType = m.SerialNumberType
			if len(m.Units) > 0 {
				seed.AvailableUnits = m.Units
				if seed.UnitName == "" {
					seed.UnitID = m.Units[0].UnitID
					seed.UnitName = m.Units[0].UnitName
					seed.UnitRatio = m.Units[0].Ratio
				}
			}
		}
		seeds = append(seeds, seed)
	}

	updated, err := s.store.BindOpnameOrder(ctx, sess.ID, input.LockToken, soo.ID, soo.Number, "", seeds)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, updated)}, nil
}

type opnameEventsInput struct {
	ID    int64 `path:"id"`
	Limit int   `query:"limit" default:"100"`
}

type opnameEventsOutput struct {
	Body struct {
		Items []model.OpnameScanEvent `json:"items"`
	}
}

func (s *Server) handleListOpnameScanEvents(ctx context.Context, input *opnameEventsInput) (*opnameEventsOutput, error) {
	events, err := s.store.ListOpnameScanEvents(ctx, input.ID, input.Limit)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	out := &opnameEventsOutput{}
	out.Body.Items = events
	return out, nil
}

type opnameReviewInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Revision       int64   `json:"revision"`
		TypeAutoNumber int64   `json:"type_auto_number"`
		TransDate      *string `json:"trans_date,omitempty"`
		Notes          *string `json:"notes,omitempty"`
	}
}

type opnameSubmitInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Revision       int64 `json:"revision"`
		TypeAutoNumber int64 `json:"type_auto_number,omitempty"`
		IgnoreWarning  bool  `json:"ignore_warning,omitempty"`
	}
}

type opnameReconcileInput struct {
	ID   int64 `path:"id"`
	Body struct {
		Revision int64 `json:"revision"`
	}
}

type opnameSubmitOutput struct {
	Body struct {
		Session     model.OpnameSession `json:"session"`
		HasWarnings bool                `json:"has_warnings,omitempty"`
		Messages    []string            `json:"messages,omitempty"`
	}
}

func validateOpnameForReview(sess model.OpnameSession, typeAutoNumber int64, transDate string) error {
	if sess.OpnameOrderID <= 0 || strings.TrimSpace(sess.OpnameOrderNumber) == "" {
		return huma.Error422UnprocessableEntity("Link a Perintah Stok Opname before reviewing for direct submit (or use Excel Export)")
	}
	if typeAutoNumber <= 0 {
		return huma.Error422UnprocessableEntity("Select an OPR auto-numbering sequence before reviewing")
	}
	if strings.TrimSpace(transDate) == "" {
		return huma.Error422UnprocessableEntity("trans_date is required")
	}
	if _, err := time.Parse("2006-01-02", transDate); err != nil {
		return huma.Error422UnprocessableEntity("trans_date must be YYYY-MM-DD")
	}
	countedCount := 0
	for _, line := range sess.Lines {
		if line.CountedQty <= 0 {
			continue
		}
		countedCount++
		if line.ManageSN {
			if len(line.Serials) > 0 {
				totalSN := 0.0
				for _, ser := range line.Serials {
					totalSN += ser.Quantity
				}
				if math.Abs(totalSN-line.CountedQty) > 1e-6 {
					return huma.Error422UnprocessableEntity(fmt.Sprintf("%s (%s): SN/Batch count (%g) must match counted quantity (%g)", line.ItemNo, line.UnitName, totalSN, line.CountedQty))
				}
			} else if line.ForceSN {
				return huma.Error422UnprocessableEntity(fmt.Sprintf("%s (%s): SN/Batch numbers are required before direct submit", line.ItemNo, line.UnitName))
			}
		}
	}
	if countedCount == 0 {
		return huma.Error422UnprocessableEntity("Count at least one item (> 0) before reviewing for direct submit")
	}
	return nil
}

func (s *Server) handleReviewOpnameSession(ctx context.Context, input *opnameReviewInput) (*opnameSessionOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, "")
	if err != nil {
		return nil, opnameStorageError(err)
	}
	if sess.Revision != input.Body.Revision || (sess.SubmitStatus != model.OpnameSubmitDraft && sess.SubmitStatus != model.OpnameSubmitFailed) {
		return nil, huma.Error409Conflict("Opname session changed or cannot be reviewed")
	}
	typeAutoNumber := input.Body.TypeAutoNumber
	if typeAutoNumber <= 0 {
		typeAutoNumber = sess.TypeAutoNumber
	}
	transDate := sess.TransDate
	if input.Body.TransDate != nil && strings.TrimSpace(*input.Body.TransDate) != "" {
		transDate = strings.TrimSpace(*input.Body.TransDate)
	}
	notes := sess.Notes
	if input.Body.Notes != nil {
		notes = strings.TrimSpace(*input.Body.Notes)
	}
	if err := validateOpnameForReview(sess, typeAutoNumber, transDate); err != nil {
		return nil, err
	}
	updated, err := s.store.ReviewOpnameSession(ctx, sess.ID, sess.Revision, typeAutoNumber, transDate, notes, receivingActor(ctx))
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, updated)}, nil
}

func (s *Server) handleReopenOpnameSession(ctx context.Context, input *opnameReconcileInput) (*opnameSessionOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, "")
	if err != nil {
		return nil, opnameStorageError(err)
	}
	if sess.Revision != input.Body.Revision {
		return nil, huma.Error409Conflict("Opname session changed")
	}
	if sess.SubmitStatus == model.OpnameSubmitSubmitting || sess.SubmitStatus == model.OpnameSubmitSubmitted || sess.SubmitStatus == model.OpnameSubmitUnknown {
		return nil, huma.Error409Conflict("Cannot reopen a session that is submitting, submitted, or pending reconciliation")
	}
	updated, err := s.store.CompleteOpnameSession(ctx, sess.ID, sess.LockToken, false)
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, updated)}, nil
}

func resolveLineUnitID(line model.OpnameLine) int64 {
	if line.UnitID > 0 {
		return line.UnitID
	}
	for _, u := range line.AvailableUnits {
		if strings.EqualFold(strings.TrimSpace(u.UnitName), strings.TrimSpace(line.UnitName)) && u.UnitID > 0 {
			return u.UnitID
		}
	}
	return 0
}

func (s *Server) preflightOpnameSubmit(ctx context.Context, provider accurate.Provider, sess model.OpnameSession, typeAutoNumber int64) error {
	numberings, err := adapter.ListStockOpnameResultNumbering(ctx, provider)
	if err != nil {
		return err
	}
	foundNum := false
	for _, n := range numberings {
		if n.ID == typeAutoNumber {
			foundNum = true
			break
		}
	}
	if !foundNum {
		return huma.Error422UnprocessableEntity("Accurate OPR numbering sequence not found or suspended; pick a valid sequence")
	}

	soo, err := adapter.GetStockOpnameOrderDetail(ctx, provider, sess.OpnameOrderID)
	if err != nil {
		return err
	}
	allowedItems := make(map[int64]struct{}, len(soo.Lines))
	for _, l := range soo.Lines {
		allowedItems[l.AccurateItemID] = struct{}{}
	}
	var missing []string
	for _, l := range sess.Lines {
		if l.CountedQty <= 0 {
			continue
		}
		if _, ok := allowedItems[l.AccurateItemID]; !ok {
			missing = append(missing, l.ItemNo)
		}
	}
	if len(missing) > 0 {
		return huma.Error422UnprocessableEntity(fmt.Sprintf("Accurate Perintah Stok Opname %s does not include item(s): %s", soo.Number, strings.Join(missing, ", ")))
	}
	return nil
}

func (s *Server) handleSubmitOpnameSession(ctx context.Context, input *opnameSubmitInput) (*opnameSubmitOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, "")
	if err != nil {
		return nil, opnameStorageError(err)
	}
	if sess.Revision != input.Body.Revision || sess.SubmitStatus != model.OpnameSubmitReviewed {
		return nil, huma.Error409Conflict("Opname session changed or is not reviewed")
	}
	typeAutoNumber := input.Body.TypeAutoNumber
	if typeAutoNumber <= 0 {
		typeAutoNumber = sess.TypeAutoNumber
	}
	if err := validateOpnameForReview(sess, typeAutoNumber, sess.TransDate); err != nil {
		return nil, err
	}

	preflightCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resolved, _, provider, _, err := s.opnameBoundAccount(preflightCtx, sess.AccountID, sess.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	if err := s.preflightOpnameSubmit(preflightCtx, provider, sess, typeAutoNumber); err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			_, invalidateErr := resolved.accurateSession.InvalidateTenantSession(nil)
			if invalidateErr != nil {
				return nil, huma.Error500InternalServerError("Failed to clear Accurate session")
			}
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		if _, ok := err.(huma.StatusError); ok {
			return nil, err
		}
		return nil, huma.Error502BadGateway("Accurate Stock Opname preflight failed")
	}
	if err := ctx.Err(); err != nil {
		return nil, huma.Error409Conflict("Submission was canceled before it could be claimed")
	}

	claimed, err := s.store.ClaimOpnameSubmission(context.WithoutCancel(ctx), sess.ID, sess.Revision, typeAutoNumber, receivingActor(ctx), time.Now())
	if err != nil {
		return nil, opnameStorageError(err)
	}

	marker := fmt.Sprintf("[WB-OPN-%d-%d]", claimed.ID, claimed.UniqueDataNumber)
	description := marker
	if claimed.Notes != "" {
		description += " " + claimed.Notes
	}

	saveLines := make([]accurate.OpnameResultSaveLine, 0, len(claimed.Lines))
	for _, line := range claimed.Lines {
		if line.CountedQty <= 0 {
			continue
		}
		serList := make([]accurate.OpnameResultSerial, 0, len(line.Serials))
		for _, ser := range line.Serials {
			serList = append(serList, accurate.OpnameResultSerial{
				SerialNumber: ser.SerialNumber,
				Quantity:     ser.Quantity,
				ExpiredDate:  ser.ExpiredDate,
			})
		}
		saveLines = append(saveLines, accurate.OpnameResultSaveLine{
			AccurateItemID:   line.AccurateItemID,
			ItemNo:           line.ItemNo,
			ItemUnitID:       resolveLineUnitID(line),
			UnitName:         line.UnitName,
			UnitRatio:        line.UnitRatio,
			Quantity:         line.CountedQty,
			ManageSN:         line.ManageSN,
			SerialNumberType: line.SerialNumberType,
			Serials:          serList,
		})
	}

	workCtx, workCancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
	defer workCancel()
	result, saveErr := adapter.SaveStockOpnameResult(workCtx, provider, accurate.OpnameResultSaveInput{
		UniqueDataNumber:  claimed.UniqueDataNumber,
		TypeAutoNumber:    claimed.TypeAutoNumber,
		OpnameOrderID:     claimed.OpnameOrderID,
		OpnameOrderNumber: claimed.OpnameOrderNumber,
		TransDate:         claimed.TransDate,
		Description:       description,
		IgnoreWarning:     input.Body.IgnoreWarning,
		Lines:             saveLines,
	})

	finalizeCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finishCancel()

	if saveErr != nil || result.State == accurate.OpnameResultUnknown {
		if errors.Is(saveErr, accurate.ErrSessionExpired) {
			_, _ = resolved.accurateSession.InvalidateTenantSession(nil)
		}
		final, finalErr := s.store.FinishOpnameSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.OpnameSubmitSubmitting, model.OpnameSubmitUnknown, 0, "", "Unable to confirm whether Accurate saved this Stock Opname Result. Use Check Accurate.")
		if finalErr != nil {
			return nil, huma.Error500InternalServerError("Unable to persist uncertain submission outcome")
		}
		return &opnameSubmitOutput{Body: struct {
			Session     model.OpnameSession `json:"session"`
			HasWarnings bool                `json:"has_warnings,omitempty"`
			Messages    []string            `json:"messages,omitempty"`
		}{Session: s.maskOpnameSession(ctx, final), Messages: result.Messages}}, nil
	}

	if result.State == accurate.OpnameResultRejected {
		target := model.OpnameSubmitFailed
		if result.HasWarnings {
			target = model.OpnameSubmitReviewed
		}
		final, finalErr := s.store.FinishOpnameSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.OpnameSubmitSubmitting, target, 0, "", limitedReason(result.Messages))
		if finalErr != nil {
			return nil, huma.Error500InternalServerError("Unable to persist Accurate rejection")
		}
		return &opnameSubmitOutput{Body: struct {
			Session     model.OpnameSession `json:"session"`
			HasWarnings bool                `json:"has_warnings,omitempty"`
			Messages    []string            `json:"messages,omitempty"`
		}{Session: s.maskOpnameSession(ctx, final), HasWarnings: result.HasWarnings, Messages: result.Messages}}, nil
	}

	final, finalErr := s.store.FinishOpnameSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.OpnameSubmitSubmitting, model.OpnameSubmitSubmitted, result.ID, result.Number, "")
	if finalErr != nil {
		return nil, huma.Error500InternalServerError("Unable to persist Accurate Stock Opname Result")
	}
	return &opnameSubmitOutput{Body: struct {
		Session     model.OpnameSession `json:"session"`
		HasWarnings bool                `json:"has_warnings,omitempty"`
		Messages    []string            `json:"messages,omitempty"`
	}{Session: s.maskOpnameSession(ctx, final)}}, nil
}

func (s *Server) handleReconcileOpnameSession(ctx context.Context, input *opnameReconcileInput) (*opnameSessionOutput, error) {
	sess, err := s.store.GetOpnameSession(ctx, input.ID, "")
	if err != nil {
		return nil, opnameStorageError(err)
	}
	if sess.Revision != input.Body.Revision {
		return nil, huma.Error409Conflict("Opname session changed")
	}
	if sess.SubmitStatus == model.OpnameSubmitSubmitting {
		if sess.SubmitStartedUnixMS > time.Now().Add(-120*time.Second).UnixMilli() {
			return nil, huma.Error409Conflict("Accurate submission is still running")
		}
		sess, err = s.store.RecoverStaleOpnameClaim(ctx, sess.ID, sess.Revision, time.Now())
		if err != nil {
			return nil, opnameStorageError(err)
		}
	}
	if sess.SubmitStatus != model.OpnameSubmitUnknown {
		return nil, huma.Error409Conflict("Opname session does not need reconciliation")
	}
	if sess.UniqueDataNumber <= 0 {
		return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, sess)}, nil
	}

	resolved, _, provider, _, err := s.opnameBoundAccount(ctx, sess.AccountID, sess.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()

	workCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	marker := fmt.Sprintf("[WB-OPN-%d-%d]", sess.ID, sess.UniqueDataNumber)
	found, err := adapter.FindStockOpnameResultByMarker(workCtx, provider, marker)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, sess)}, nil
	}
	if found == nil || found.ID <= 0 {
		return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, sess)}, nil
	}

	updated, err := s.store.FinishOpnameSubmission(ctx, sess.ID, sess.Revision, model.OpnameSubmitUnknown, model.OpnameSubmitSubmitted, found.ID, found.Number, "")
	if err != nil {
		return nil, opnameStorageError(err)
	}
	return &opnameSessionOutput{Body: s.maskOpnameSession(ctx, updated)}, nil
}

func (s *Server) registerOpnameOperations() {
	read := map[string]any{"permission": string(model.PermOpnameRead)}
	write := map[string]any{"permission": string(model.PermOpnameWrite)}
	review := map[string]any{"permission": string(model.PermOpnameReview)}
	exportPerm := map[string]any{"permission": string(model.PermOpnameExport)}
	submitPerm := map[string]any{"permission": string(model.PermOpnameSubmit)}
	adminAccountUpdate := map[string]any{"permission": string(model.PermAccurateAccountUpdate)}

	huma.Register(s.humaAPI, huma.Operation{OperationID: "opname-accounts", Method: "GET", Path: "/api/v1/opname/accounts", Tags: []string{"opname"}, Metadata: read}, s.handleOpnameAccounts)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "opname-warehouses", Method: "GET", Path: "/api/v1/opname/warehouses", Tags: []string{"opname"}, Metadata: read}, s.handleOpnameWarehouses)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "opname-get-warehouse-scopes", Method: "GET", Path: "/api/v1/opname/warehouse-scopes", Tags: []string{"opname"}, Metadata: read}, s.handleGetOpnameWarehouseScopes)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "opname-set-warehouse-scopes", Method: "PUT", Path: "/api/v1/opname/warehouse-scopes", Tags: []string{"opname"}, Metadata: adminAccountUpdate}, s.handleSetOpnameWarehouseScopes)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "opname-orders", Method: "GET", Path: "/api/v1/opname/orders", Tags: []string{"opname"}, Metadata: read}, s.handleOpnameOrders)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "opname-items", Method: "GET", Path: "/api/v1/opname/items", Tags: []string{"opname"}, Metadata: write}, s.handleOpnameItems)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "opname-numbering", Method: "GET", Path: "/api/v1/opname/numbering", Tags: []string{"opname"}, Metadata: read}, s.handleOpnameNumbering)

	huma.Register(s.humaAPI, huma.Operation{OperationID: "list-opname-sessions", Method: "GET", Path: "/api/v1/opname-sessions", Tags: []string{"opname"}, Metadata: read}, s.handleListOpnameSessions)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "create-opname-session", Method: "POST", Path: "/api/v1/opname-sessions", Tags: []string{"opname"}, DefaultStatus: 201, Metadata: write}, s.handleCreateOpnameSession)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "get-opname-session", Method: "GET", Path: "/api/v1/opname-sessions/{id}", Tags: []string{"opname"}, Metadata: read}, s.handleGetOpnameSession)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "takeover-opname-lock", Method: "POST", Path: "/api/v1/opname-sessions/{id}/takeover", Tags: []string{"opname"}, Metadata: write}, s.handleTakeOverOpnameLock)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "set-opname-blind-mode", Method: "POST", Path: "/api/v1/opname-sessions/{id}/blind-mode", Tags: []string{"opname"}, Metadata: review}, s.handleSetOpnameBlindMode)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "complete-opname-session", Method: "POST", Path: "/api/v1/opname-sessions/{id}/complete", Tags: []string{"opname"}, Metadata: write}, s.handleCompleteOpnameSession)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "bind-opname-order", Method: "POST", Path: "/api/v1/opname-sessions/{id}/bind-order", Tags: []string{"opname"}, Metadata: write}, s.handleBindOpnameOrder)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "list-opname-scan-events", Method: "GET", Path: "/api/v1/opname-sessions/{id}/events", Tags: []string{"opname"}, Metadata: read}, s.handleListOpnameScanEvents)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "review-opname-session", Method: "POST", Path: "/api/v1/opname-sessions/{id}/review", Tags: []string{"opname"}, Metadata: review}, s.handleReviewOpnameSession)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "reopen-opname-session", Method: "POST", Path: "/api/v1/opname-sessions/{id}/reopen", Tags: []string{"opname"}, Metadata: review}, s.handleReopenOpnameSession)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "submit-opname-session", Method: "POST", Path: "/api/v1/opname-sessions/{id}/submit", Tags: []string{"opname"}, Metadata: submitPerm}, s.handleSubmitOpnameSession)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "reconcile-opname-session", Method: "POST", Path: "/api/v1/opname-sessions/{id}/reconcile", Tags: []string{"opname"}, Metadata: submitPerm}, s.handleReconcileOpnameSession)

	huma.Register(s.humaAPI, huma.Operation{OperationID: "scan-opname-item", Method: "POST", Path: "/api/v1/opname-sessions/{id}/scan", Tags: []string{"opname"}, Metadata: write}, s.handleScanOpnameItem)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "update-opname-line", Method: "PUT", Path: "/api/v1/opname-sessions/{id}/lines/{lineId}", Tags: []string{"opname"}, Metadata: write}, s.handleUpdateOpnameLine)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "set-opname-line-serials", Method: "PUT", Path: "/api/v1/opname-sessions/{id}/lines/{lineId}/serials", Tags: []string{"opname"}, Metadata: write}, s.handleSetOpnameLineSerials)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "get-opname-line-accurate-serials", Method: "GET", Path: "/api/v1/opname-sessions/{id}/lines/{lineId}/accurate-serials", Tags: []string{"opname"}, Metadata: read}, s.handleGetOpnameLineAccurateSerials)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "refresh-opname-stock", Method: "POST", Path: "/api/v1/opname-sessions/{id}/refresh-stock", Tags: []string{"opname"}, Metadata: review}, s.handleRefreshOpnameStock)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "preview-opname-export", Method: "GET", Path: "/api/v1/opname-sessions/{id}/export-preview", Tags: []string{"opname"}, Metadata: exportPerm}, s.handleOpnameExportPreview)
}
