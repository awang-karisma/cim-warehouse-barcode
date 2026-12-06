package api

import (
	"context"
	"errors"
	"fmt"
	"math"
	"strings"
	"time"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate/provider/web"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/model"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/storage"
	"github.com/danielgtaylor/huma/v2"
)

type receivingListOutput struct {
	Body struct {
		Items   []model.ReceivingLog `json:"items"`
		HasMore bool                 `json:"has_more"`
	}
}
type receivingLogOutput struct{ Body model.ReceivingLog }
type receivingListInput struct {
	Page int `query:"page" default:"1"`
}
type receivingIDInput struct {
	ID int64 `path:"id"`
}
type receivingCreateBody struct {
	AccountID  int64 `json:"account_id"`
	DatabaseID int64 `json:"database_id"`
	model.ReceivingDraftInput
}
type receivingCreateInput struct{ Body receivingCreateBody }
type receivingUpdateBody struct {
	Revision int64 `json:"revision"`
	model.ReceivingDraftInput
}
type receivingUpdateInput struct {
	ID   int64 `path:"id"`
	Body receivingUpdateBody
}
type receivingTransitionBody struct {
	Revision int64 `json:"revision"`
}
type receivingTransitionInput struct {
	ID   int64 `path:"id"`
	Body receivingTransitionBody
}
type receivingLookupInput struct {
	AccountID  int64  `query:"account_id"`
	DatabaseID int64  `query:"database_id"`
	Q          string `query:"q"`
	Page       int    `query:"page" default:"1"`
}
type receivingOptionsOutput struct {
	Body struct {
		Items []receivingOption `json:"items"`
	}
}
type receivingOption struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type receivingVendor struct {
	ID   int64  `json:"id"`
	No   string `json:"no"`
	Name string `json:"name"`
}
type receivingWarehouse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
type receivingItem struct {
	ID        int64  `json:"id"`
	No        string `json:"no"`
	Name      string `json:"name"`
	UPCNo     string `json:"upc_no"`
	UnitName  string `json:"unit_name"`
	Unit2Name string `json:"unit2_name"`
}
type receivingVendorsOutput struct {
	Body struct {
		Items   []receivingVendor `json:"items"`
		HasMore bool              `json:"has_more"`
	}
}
type receivingWarehousesOutput struct {
	Body struct {
		Items   []receivingWarehouse `json:"items"`
		HasMore bool                 `json:"has_more"`
	}
}
type receivingItemsOutput struct {
	Body struct {
		Items   []receivingItem `json:"items"`
		HasMore bool            `json:"has_more"`
	}
}

type receivingAccount struct {
	ID            int64  `json:"id"`
	Name          string `json:"name"`
	DatabaseID    int64  `json:"database_id"`
	DatabaseAlias string `json:"database_alias"`
	Connected     bool   `json:"connected"`
}
type receivingAccountsOutput struct {
	Body struct {
		Items []receivingAccount `json:"items"`
	}
}

func receivingActor(ctx context.Context) string {
	if claims := claimsFromContext(ctx); claims != nil && claims.Email != "" {
		return claims.Email
	}
	return "auth-bypass"
}

func normalizeReceivingDraft(in *model.ReceivingDraftInput) error {
	in.VendorNo = strings.TrimSpace(in.VendorNo)
	in.SupplierName = strings.TrimSpace(in.SupplierName)
	in.WarehouseName = strings.TrimSpace(in.WarehouseName)
	in.SuratJalanNo = strings.TrimSpace(in.SuratJalanNo)
	in.ReceiveDate = strings.TrimSpace(in.ReceiveDate)
	in.Notes = strings.TrimSpace(in.Notes)
	if in.ReceiveDate != "" {
		if _, err := time.Parse("2006-01-02", in.ReceiveDate); err != nil {
			return huma.Error422UnprocessableEntity("receive_date must be YYYY-MM-DD")
		}
	}
	if in.VendorID < 0 || in.WarehouseID < 0 || in.TypeAutoNumber < 0 {
		return huma.Error422UnprocessableEntity("identifiers cannot be negative")
	}
	copies := int64(0)
	for i := range in.Lines {
		line := &in.Lines[i]
		line.ItemName = strings.TrimSpace(line.ItemName)
		line.UnitName = strings.TrimSpace(line.UnitName)
		line.Notes = strings.TrimSpace(line.Notes)
		if line.AccurateItemID <= 0 || strings.TrimSpace(line.ItemNo) == "" || line.ItemName == "" || line.UnitName == "" {
			return huma.Error422UnprocessableEntity("each line needs an item ID, internal code, name, and base unit")
		}
		if line.ExpectedQty != nil && (!finite(*line.ExpectedQty) || *line.ExpectedQty < 0) || !finite(line.ReceivedQty) || line.ReceivedQty < 0 || line.CartonCount < 0 || line.PieceCount < 0 || line.LabelCopies < 0 {
			return huma.Error422UnprocessableEntity("line quantities and counts must be finite and nonnegative")
		}
		copies += line.LabelCopies
		if copies > 1000 {
			return huma.Error422UnprocessableEntity("label preview is limited to 1,000 copies")
		}
	}
	return nil
}
func finite(v float64) bool { return !math.IsNaN(v) && !math.IsInf(v, 0) }
func validateReview(log model.ReceivingLog) error {
	if strings.TrimSpace(log.SuratJalanNo) == "" || log.ReceiveDate == "" || log.VendorID <= 0 || log.WarehouseID <= 0 || log.TypeAutoNumber <= 0 || strings.TrimSpace(log.VendorNo) == "" || strings.TrimSpace(log.SupplierName) == "" || strings.TrimSpace(log.WarehouseName) == "" {
		return huma.Error422UnprocessableEntity("complete supplier, warehouse, numbering, delivery reference, and date before self-review")
	}
	if _, err := time.Parse("2006-01-02", log.ReceiveDate); err != nil {
		return huma.Error422UnprocessableEntity("receive_date must be YYYY-MM-DD")
	}
	if len(log.Lines) == 0 {
		return huma.Error422UnprocessableEntity("add at least one received item")
	}
	for _, line := range log.Lines {
		if line.ReceivedQty <= 0 {
			return huma.Error422UnprocessableEntity("every submitted line must have received_qty greater than zero")
		}
	}
	return nil
}
func receivingStorageError(err error) error {
	if errors.Is(err, storage.ErrNotFound) {
		return huma.Error404NotFound("Receiving log not found")
	}
	if errors.Is(err, storage.ErrReceivingConflict) {
		return huma.Error409Conflict("Receiving log changed or cannot make that transition")
	}
	return huma.Error500InternalServerError("Failed to save receiving log")
}

func (s *Server) handleListReceivingLogs(ctx context.Context, input *receivingListInput) (*receivingListOutput, error) {
	page := 1
	if input != nil && input.Page > 0 {
		page = input.Page
	}
	items, more, err := s.store.ListReceivingLogs(ctx, page)
	if err != nil {
		return nil, receivingStorageError(err)
	}
	out := &receivingListOutput{}
	out.Body.Items = items
	out.Body.HasMore = more
	return out, nil
}
func (s *Server) handleGetReceivingLog(ctx context.Context, input *receivingIDInput) (*receivingLogOutput, error) {
	log, err := s.store.GetReceivingLog(ctx, input.ID)
	if err != nil {
		return nil, receivingStorageError(err)
	}
	return &receivingLogOutput{Body: log}, nil
}

func (s *Server) receivingBoundAccount(ctx context.Context, accountID, databaseID int64) (*Server, *storage.AccurateAccount, *web.Provider, *accurate.TenantSession, error) {
	if accountID <= 0 || databaseID <= 0 {
		return nil, nil, nil, nil, huma.Error422UnprocessableEntity("account_id and database_id must be positive")
	}
	resolved, account, err := s.resolveAccurateAccount(ctx, &accountID)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	fail := func(e error) (*Server, *storage.AccurateAccount, *web.Provider, *accurate.TenantSession, error) {
		resolved.releaseAccountOperation()
		return nil, nil, nil, nil, e
	}
	if account.Provider != string(accurate.ProviderWeb) {
		return fail(huma.Error409Conflict("Warehouse receiving requires a Web Accurate account"))
	}
	provider, ok := resolved.accurateProvider.(*web.Provider)
	if !ok {
		return fail(huma.Error409Conflict("Warehouse receiving requires a Web Accurate account"))
	}
	status := resolved.accurateSession.Status()
	session, ok := resolved.accurateSession.TenantSession()
	if !ok || !status.Connected || status.Database == nil || status.Database.ID != databaseID || session.Database.ID != databaseID {
		return fail(huma.Error401Unauthorized("Connect the selected Accurate account and database before continuing"))
	}
	return resolved, account, provider, session, nil
}

func (s *Server) handleCreateReceivingLog(ctx context.Context, input *receivingCreateInput) (*receivingLogOutput, error) {
	in := input.Body.ReceivingDraftInput
	if err := normalizeReceivingDraft(&in); err != nil {
		return nil, err
	}
	resolved, account, _, _, err := s.receivingBoundAccount(ctx, input.Body.AccountID, input.Body.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()
	log, err := s.store.CreateReceivingLog(ctx, account.ID, input.Body.DatabaseID, account.Name, resolved.accurateSession.Status().Database.Alias, receivingActor(ctx), in)
	if err != nil {
		return nil, receivingStorageError(err)
	}
	return &receivingLogOutput{Body: log}, nil
}
func (s *Server) handleUpdateReceivingLog(ctx context.Context, input *receivingUpdateInput) (*receivingLogOutput, error) {
	in := input.Body.ReceivingDraftInput
	if err := normalizeReceivingDraft(&in); err != nil {
		return nil, err
	}
	log, err := s.store.UpdateReceivingLog(ctx, input.ID, input.Body.Revision, in)
	if err != nil {
		return nil, receivingStorageError(err)
	}
	return &receivingLogOutput{Body: log}, nil
}
func (s *Server) handleReviewReceivingLog(ctx context.Context, input *receivingTransitionInput) (*receivingLogOutput, error) {
	log, err := s.store.GetReceivingLog(ctx, input.ID)
	if err != nil {
		return nil, receivingStorageError(err)
	}
	if log.Revision != input.Body.Revision || log.Status != model.ReceivingDraft {
		return nil, huma.Error409Conflict("Receiving log changed or is not a draft")
	}
	if err := validateReview(log); err != nil {
		return nil, err
	}
	log, err = s.store.ReviewReceivingLog(ctx, input.ID, input.Body.Revision, receivingActor(ctx))
	if err != nil {
		return nil, receivingStorageError(err)
	}
	return &receivingLogOutput{Body: log}, nil
}

func (s *Server) preflightReceiving(ctx context.Context, provider *web.Provider, session *accurate.TenantSession, log model.ReceivingLog) (web.ReceiveItemVendorDetail, map[int64]web.ReceiveItemInventory, error) {
	numberings, err := provider.ListReceiveItemNumbering(ctx, session)
	if err != nil {
		return web.ReceiveItemVendorDetail{}, nil, err
	}
	found := false
	for _, n := range numberings {
		found = found || n.ID == log.TypeAutoNumber
	}
	if !found {
		return web.ReceiveItemVendorDetail{}, nil, huma.Error422UnprocessableEntity("Accurate receipt numbering changed; edit and self-review the log")
	}
	vendor, err := provider.GetReceiveItemVendor(ctx, session, log.VendorID)
	if err != nil {
		return web.ReceiveItemVendorDetail{}, nil, err
	}
	if vendor.ID != log.VendorID || vendor.No != log.VendorNo || vendor.CurrencyID <= 0 || vendor.BranchID <= 0 {
		return web.ReceiveItemVendorDetail{}, nil, huma.Error422UnprocessableEntity("Accurate supplier master data changed; edit and self-review the log")
	}
	items := map[int64]web.ReceiveItemInventory{}
	for _, line := range log.Lines {
		if _, exists := items[line.AccurateItemID]; exists {
			continue
		}
		item, err := provider.GetReceiveItemInventory(ctx, session, line.AccurateItemID, log.VendorID)
		if err != nil {
			return web.ReceiveItemVendorDetail{}, nil, err
		}
		if item.ID != line.AccurateItemID || item.No != line.ItemNo || item.Name == "" || item.UnitID <= 0 || item.UnitName != line.UnitName || item.ManageSN || item.ManageExpired {
			return web.ReceiveItemVendorDetail{}, nil, huma.Error422UnprocessableEntity("Accurate item master data changed or requires serial/expiry handling; edit and self-review the log")
		}
		items[item.ID] = item
	}
	return vendor, items, nil
}
func receiveDate(date string) string {
	parsed, _ := time.Parse("2006-01-02", date)
	return parsed.Format("02/01/2006")
}
func limitedReason(messages []string) string {
	value := strings.Join(messages, "\n")
	for len([]byte(value)) > 2048 {
		value = value[:len(value)-1]
	}
	return value
}

func (s *Server) handleSubmitReceivingLog(ctx context.Context, input *receivingTransitionInput) (*receivingLogOutput, error) {
	log, err := s.store.GetReceivingLog(ctx, input.ID)
	if err != nil {
		return nil, receivingStorageError(err)
	}
	if log.Revision != input.Body.Revision || log.Status != model.ReceivingReviewed {
		return nil, huma.Error409Conflict("Receiving log changed or is not reviewed")
	}
	if err := validateReview(log); err != nil {
		return nil, err
	}
	preflightCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	resolved, _, provider, session, err := s.receivingBoundAccount(preflightCtx, log.AccountID, log.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()
	vendor, items, err := s.preflightReceiving(preflightCtx, provider, session, log)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			_, invalidateErr := resolved.accurateSession.InvalidateTenantSession(session)
			if invalidateErr != nil {
				return nil, huma.Error500InternalServerError("Failed to clear Accurate session")
			}
			return nil, huma.Error401Unauthorized(ErrAccurateSessionInvalidatedDetail)
		}
		if _, ok := err.(huma.StatusError); ok {
			return nil, err
		}
		return nil, huma.Error502BadGateway("Accurate receiving preflight failed")
	}
	if err := ctx.Err(); err != nil {
		return nil, huma.Error409Conflict("Submission was canceled before it could be claimed")
	}
	claimed, err := s.store.ClaimReceivingSubmission(context.WithoutCancel(ctx), log.ID, log.Revision, receivingActor(ctx), time.Now())
	if err != nil {
		return nil, receivingStorageError(err)
	}
	lines := make([]web.ReceiveItemSaveLine, 0, len(claimed.Lines))
	for _, line := range claimed.Lines {
		item := items[line.AccurateItemID]
		lines = append(lines, web.ReceiveItemSaveLine{ItemID: line.AccurateItemID, DetailName: item.Name, Quantity: line.ReceivedQty, ItemUnitID: item.UnitID, WarehouseID: claimed.WarehouseID})
	}
	work, workCancel := context.WithTimeout(context.WithoutCancel(ctx), 60*time.Second)
	defer workCancel()
	marker := fmt.Sprintf("[WB-RCV-%d-%d]", claimed.ID, claimed.UniqueDataNumber)
	description := marker
	if claimed.Notes != "" {
		description += " " + claimed.Notes
	}
	result, err := provider.EnqueueReceiveItem(work, session, web.ReceiveItemSave{UniqueDataNumber: claimed.UniqueDataNumber, TypeAutoNumber: claimed.TypeAutoNumber, VendorID: claimed.VendorID, CurrencyID: vendor.CurrencyID, BranchID: vendor.BranchID, TransDate: receiveDate(claimed.ReceiveDate), ShipDate: receiveDate(claimed.ReceiveDate), ReceiveNumber: claimed.SuratJalanNo, Description: description, DetailItem: lines})
	finalizeCtx, finishCancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer finishCancel()
	if err != nil || result.State == web.ReceiveItemUnknown {
		final, finalErr := s.store.FinishReceivingSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.ReceivingSubmitting, model.ReceivingSubmitUnknown, 0, "", "Unable to determine whether Accurate saved this receipt. Use Check Accurate.")
		if finalErr != nil {
			return nil, huma.Error500InternalServerError("Unable to persist uncertain submission outcome")
		}
		return &receivingLogOutput{Body: final}, nil
	}
	if result.State == web.ReceiveItemRejected {
		final, finalErr := s.store.FinishReceivingSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.ReceivingSubmitting, model.ReceivingSubmitFailed, 0, "", limitedReason(result.Messages))
		if finalErr != nil {
			return nil, huma.Error500InternalServerError("Unable to persist Accurate rejection")
		}
		return &receivingLogOutput{Body: final}, nil
	}
	if err = s.store.SetReceivingJob(work, claimed.ID, claimed.Revision, result.JobPID); err != nil {
		_, _ = s.store.FinishReceivingSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.ReceivingSubmitting, model.ReceivingSubmitUnknown, 0, "", "Accurate job was queued but its local identifier could not be persisted.")
		return nil, huma.Error500InternalServerError("Unable to persist Accurate background job")
	}
	for result.State == web.ReceiveItemPending && work.Err() == nil {
		result, err = provider.PollReceiveItem(work, session, result.JobPID)
		if err != nil {
			break
		}
		if result.State == web.ReceiveItemPending {
			timer := time.NewTimer(3 * time.Second)
			select {
			case <-work.Done():
				timer.Stop()
			case <-timer.C:
			}
		}
	}
	if err != nil || result.State == web.ReceiveItemUnknown || result.State == web.ReceiveItemPending {
		final, finalErr := s.store.FinishReceivingSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.ReceivingSubmitting, model.ReceivingSubmitUnknown, 0, "", "Accurate receipt outcome remains unknown. Use Check Accurate.")
		if finalErr != nil {
			return nil, huma.Error500InternalServerError("Unable to persist uncertain submission outcome")
		}
		return &receivingLogOutput{Body: final}, nil
	}
	if result.State == web.ReceiveItemRejected {
		final, finalErr := s.store.FinishReceivingSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.ReceivingSubmitting, model.ReceivingSubmitFailed, 0, "", limitedReason(result.Messages))
		if finalErr != nil {
			return nil, huma.Error500InternalServerError("Unable to persist Accurate rejection")
		}
		return &receivingLogOutput{Body: final}, nil
	}
	final, finalErr := s.store.FinishReceivingSubmission(finalizeCtx, claimed.ID, claimed.Revision, model.ReceivingSubmitting, model.ReceivingSubmitted, result.ID, result.Number, "")
	if finalErr != nil {
		return nil, huma.Error500InternalServerError("Unable to persist Accurate receipt")
	}
	return &receivingLogOutput{Body: final}, nil
}

func (s *Server) handleReconcileReceivingLog(ctx context.Context, input *receivingTransitionInput) (*receivingLogOutput, error) {
	log, err := s.store.GetReceivingLog(ctx, input.ID)
	if err != nil {
		return nil, receivingStorageError(err)
	}
	if log.Revision != input.Body.Revision {
		return nil, huma.Error409Conflict("Receiving log changed")
	}
	if log.Status == model.ReceivingSubmitting {
		if log.SubmitStartedUnixMS > time.Now().Add(-120*time.Second).UnixMilli() {
			return nil, huma.Error409Conflict("Accurate submission is still running")
		}
		log, err = s.store.RecoverStaleReceivingClaim(ctx, log.ID, log.Revision, time.Now())
		if err != nil {
			return nil, receivingStorageError(err)
		}
	}
	if log.Status != model.ReceivingSubmitUnknown {
		return nil, huma.Error409Conflict("Receiving log does not need reconciliation")
	}
	if log.BGPID == "" {
		return &receivingLogOutput{Body: log}, nil
	}
	resolved, _, provider, session, err := s.receivingBoundAccount(ctx, log.AccountID, log.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()
	work, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()
	result, err := provider.PollReceiveItem(work, session, log.BGPID)
	if err != nil || result.State == web.ReceiveItemPending || result.State == web.ReceiveItemUnknown {
		return &receivingLogOutput{Body: log}, nil
	}
	if result.State == web.ReceiveItemRejected {
		log, err = s.store.FinishReceivingSubmission(ctx, log.ID, log.Revision, model.ReceivingSubmitUnknown, model.ReceivingSubmitFailed, 0, "", limitedReason(result.Messages))
	} else {
		log, err = s.store.FinishReceivingSubmission(ctx, log.ID, log.Revision, model.ReceivingSubmitUnknown, model.ReceivingSubmitted, result.ID, result.Number, "")
	}
	if err != nil {
		return nil, receivingStorageError(err)
	}
	return &receivingLogOutput{Body: log}, nil
}

func (s *Server) handleReceivingOptions(ctx context.Context, input *receivingLookupInput) (*receivingOptionsOutput, error) {
	resolved, _, provider, session, err := s.receivingBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()
	values, err := provider.ListReceiveItemNumbering(ctx, session)
	if err != nil {
		return nil, huma.Error502BadGateway("Unable to load Accurate receipt numbering")
	}
	out := &receivingOptionsOutput{}
	out.Body.Items = make([]receivingOption, 0, len(values))
	for _, v := range values {
		out.Body.Items = append(out.Body.Items, receivingOption{ID: v.ID, Name: v.Name})
	}
	return out, nil
}
func (s *Server) handleReceivingVendors(ctx context.Context, input *receivingLookupInput) (*receivingVendorsOutput, error) {
	resolved, _, provider, session, err := s.receivingBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()
	values, page, err := provider.SearchReceiveItemVendors(ctx, session, input.Q, input.Page, 25)
	if err != nil {
		return nil, huma.Error502BadGateway("Unable to search Accurate suppliers")
	}
	out := &receivingVendorsOutput{}
	out.Body.Items = make([]receivingVendor, 0, len(values))
	for _, v := range values {
		out.Body.Items = append(out.Body.Items, receivingVendor{ID: v.ID, No: v.No, Name: v.Name})
	}
	out.Body.HasMore = page.Page < page.PageCount
	return out, nil
}
func (s *Server) handleReceivingWarehouses(ctx context.Context, input *receivingLookupInput) (*receivingWarehousesOutput, error) {
	resolved, _, provider, session, err := s.receivingBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()
	values, page, err := provider.SearchReceiveItemWarehouses(ctx, session, input.Q, input.Page, 25)
	if err != nil {
		return nil, huma.Error502BadGateway("Unable to search Accurate warehouses")
	}
	out := &receivingWarehousesOutput{}
	out.Body.Items = make([]receivingWarehouse, 0, len(values))
	for _, v := range values {
		out.Body.Items = append(out.Body.Items, receivingWarehouse{ID: v.ID, Name: v.Name})
	}
	out.Body.HasMore = page.Page < page.PageCount
	return out, nil
}
func (s *Server) handleReceivingItems(ctx context.Context, input *receivingLookupInput) (*receivingItemsOutput, error) {
	resolved, _, provider, _, err := s.receivingBoundAccount(ctx, input.AccountID, input.DatabaseID)
	if err != nil {
		return nil, err
	}
	defer resolved.releaseAccountOperation()
	values, err := provider.SearchItems(ctx, input.Q, input.Page, 25)
	if err != nil {
		return nil, huma.Error502BadGateway("Unable to search Accurate items")
	}
	out := &receivingItemsOutput{}
	out.Body.Items = make([]receivingItem, 0, len(values.Items))
	for _, v := range values.Items {
		out.Body.Items = append(out.Body.Items, receivingItem{ID: v.ID, No: v.No, Name: v.Name, UPCNo: v.UPCNo, UnitName: v.Unit1Name, Unit2Name: v.Unit2Name})
	}
	out.Body.HasMore = values.Pagination.Page < values.Pagination.PageCount
	return out, nil
}
func (s *Server) handleReceivingAccounts(ctx context.Context, input *struct{}) (*receivingAccountsOutput, error) {
	accounts, err := s.store.ListAccurateAccounts(ctx)
	if err != nil {
		return nil, huma.Error500InternalServerError("Unable to load Accurate accounts")
	}
	out := &receivingAccountsOutput{}
	out.Body.Items = make([]receivingAccount, 0)
	for _, account := range accounts {
		if !account.Enabled || account.Provider != string(accurate.ProviderWeb) {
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
		out.Body.Items = append(out.Body.Items, receivingAccount{ID: account.ID, Name: account.Name, DatabaseID: status.Database.ID, DatabaseAlias: status.Database.Alias, Connected: status.Connected})
	}
	return out, nil
}

func (s *Server) registerReceivingOperations() {
	read := map[string]any{"permission": string(model.PermReceivingRead)}
	write := map[string]any{"permission": string(model.PermReceivingWrite)}
	review := map[string]any{"permission": string(model.PermReceivingReview)}
	submit := map[string]any{"permission": string(model.PermReceivingSubmit)}
	huma.Register(s.humaAPI, huma.Operation{OperationID: "list-receiving-logs", Method: "GET", Path: "/api/v1/receiving-logs", Tags: []string{"receiving"}, Metadata: read}, s.handleListReceivingLogs)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "create-receiving-log", Method: "POST", Path: "/api/v1/receiving-logs", Tags: []string{"receiving"}, DefaultStatus: 201, Metadata: write}, s.handleCreateReceivingLog)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "get-receiving-log", Method: "GET", Path: "/api/v1/receiving-logs/{id}", Tags: []string{"receiving"}, Metadata: read}, s.handleGetReceivingLog)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "update-receiving-log", Method: "PUT", Path: "/api/v1/receiving-logs/{id}", Tags: []string{"receiving"}, Metadata: write}, s.handleUpdateReceivingLog)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "review-receiving-log", Method: "POST", Path: "/api/v1/receiving-logs/{id}/review", Tags: []string{"receiving"}, Metadata: review}, s.handleReviewReceivingLog)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "submit-receiving-log", Method: "POST", Path: "/api/v1/receiving-logs/{id}/submit", Tags: []string{"receiving"}, Metadata: submit}, s.handleSubmitReceivingLog)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "reconcile-receiving-log", Method: "POST", Path: "/api/v1/receiving-logs/{id}/reconcile", Tags: []string{"receiving"}, Metadata: submit}, s.handleReconcileReceivingLog)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "receiving-accounts", Method: "GET", Path: "/api/v1/receiving/accounts", Tags: []string{"receiving"}, Metadata: read}, s.handleReceivingAccounts)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "receiving-options", Method: "GET", Path: "/api/v1/receiving/options", Tags: []string{"receiving"}, Metadata: write}, s.handleReceivingOptions)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "receiving-vendors", Method: "GET", Path: "/api/v1/receiving/vendors", Tags: []string{"receiving"}, Metadata: write}, s.handleReceivingVendors)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "receiving-warehouses", Method: "GET", Path: "/api/v1/receiving/warehouses", Tags: []string{"receiving"}, Metadata: write}, s.handleReceivingWarehouses)
	huma.Register(s.humaAPI, huma.Operation{OperationID: "receiving-items", Method: "GET", Path: "/api/v1/receiving/items", Tags: []string{"receiving"}, Metadata: write}, s.handleReceivingItems)
}
