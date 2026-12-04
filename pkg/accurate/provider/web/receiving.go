package web

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"

	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
)

// ReceiveItemNumbering is an Accurate Receive Item automatic-numbering choice.
type ReceiveItemNumbering struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// ReceiveItemVendor is a supplier lookup result for a Receive Item.
type ReceiveItemVendor struct {
	ID   int64  `json:"id"`
	No   string `json:"no"`
	Name string `json:"name"`
}

// ReceiveItemVendorDetail contains the tenant IDs mandatory on a save payload.
type ReceiveItemVendorDetail struct {
	ID         int64  `json:"id"`
	No         string `json:"no"`
	CurrencyID int64  `json:"currency_id"`
	BranchID   int64  `json:"branch_id"`
}

// ReceiveItemWarehouse is an active warehouse lookup result.
type ReceiveItemWarehouse struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}

// ReceiveItemInventory is a Receive Item-compatible base-unit item snapshot.
type ReceiveItemInventory struct {
	ID            int64  `json:"id"`
	No            string `json:"no"`
	Name          string `json:"name"`
	UnitID        int64  `json:"unit_id"`
	UnitName      string `json:"unit_name"`
	ManageSN      bool   `json:"manage_sn"`
	ManageExpired bool   `json:"manage_expired"`
}

// ReceiveItemState describes a parsed enqueue or background job result.
type ReceiveItemState string

const (
	ReceiveItemPending  ReceiveItemState = "pending"
	ReceiveItemSaved    ReceiveItemState = "saved"
	ReceiveItemRejected ReceiveItemState = "rejected"
	ReceiveItemUnknown  ReceiveItemState = "unknown"
)

// ReceiveItemSaveLine is one new base-unit inventory line in an Accurate receipt.
type ReceiveItemSaveLine struct {
	ItemID      int64   `json:"itemId"`
	DetailName  string  `json:"detailName"`
	Quantity    float64 `json:"quantity"`
	ItemUnitID  int64   `json:"itemUnitId"`
	WarehouseID int64   `json:"warehouseId"`
}

// ReceiveItemSave contains the deliberately small Web-provider save payload.
type ReceiveItemSave struct {
	UniqueDataNumber int64                 `json:"uniqueDataNumber"`
	TypeAutoNumber   int64                 `json:"typeAutoNumber"`
	VendorID         int64                 `json:"vendorId"`
	CurrencyID       int64                 `json:"currencyId"`
	BranchID         int64                 `json:"branchId"`
	TransDate        string                `json:"transDate"`
	ShipDate         string                `json:"shipDate"`
	ReceiveNumber    string                `json:"receiveNumber"`
	Description      string                `json:"description"`
	DetailItem       []ReceiveItemSaveLine `json:"detailItem"`
}

// ReceiveItemResult never exposes a raw tenant response or the save payload.
type ReceiveItemResult struct {
	State    ReceiveItemState `json:"state"`
	JobPID   string           `json:"-"`
	ID       int64            `json:"id"`
	Number   string           `json:"number"`
	Messages []string         `json:"messages"`
}

// ReceiveItemIdentity is a narrow raw receipt identity used during reconciliation.
type ReceiveItemIdentity struct {
	ID            int64  `json:"id"`
	Number        string `json:"number"`
	VendorID      int64  `json:"vendor_id"`
	ReceiveNumber string `json:"receive_number"`
	Description   string `json:"description"`
}

type receivePagination struct {
	Page      int `json:"page"`
	PageCount int `json:"pageCount"`
	PageSize  int `json:"pageSize"`
	RowCount  int `json:"rowCount"`
}

func (p receivePagination) value() accurate.Pagination {
	return accurate.Pagination{Page: p.Page, PageCount: p.PageCount, PageSize: p.PageSize, RowCount: p.RowCount}
}

// postReceiveRead accepts only a verified success envelope and decodes the requested d shape.
func (p *Provider) postReceiveRead(ctx context.Context, sess *accurate.TenantSession, path string, form url.Values, out any, pagination *accurate.Pagination) error {
	body, err := p.Client().PostTenant(ctx, sess, path, form)
	if err != nil {
		return err
	}
	var envelope struct {
		S  bool            `json:"s"`
		D  json.RawMessage `json:"d"`
		Sp json.RawMessage `json:"sp"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return fmt.Errorf("decode receive-item response: %w", err)
	}
	if !envelope.S || len(envelope.D) == 0 || string(envelope.D) == "null" {
		return fmt.Errorf("receive-item endpoint returned malformed or unsuccessful envelope")
	}
	if err := json.Unmarshal(envelope.D, out); err != nil {
		return fmt.Errorf("decode receive-item data: %w", err)
	}
	if pagination != nil {
		if len(envelope.Sp) == 0 || string(envelope.Sp) == "null" {
			return fmt.Errorf("receive-item response pagination missing")
		}
		var raw receivePagination
		if err := json.Unmarshal(envelope.Sp, &raw); err != nil {
			return fmt.Errorf("decode receive-item pagination: %w", err)
		}
		*pagination = raw.value()
	}
	return nil
}

func receivingPage(page, pageSize int) (int, int) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 25
	}
	return page, pageSize
}

// ListReceiveItemNumbering lists unique Receive Item automatic number sequences.
func (p *Provider) ListReceiveItemNumbering(ctx context.Context, sess *accurate.TenantSession) ([]ReceiveItemNumbering, error) {
	var data struct {
		AutoNumberList []struct {
			ID              int64  `json:"id"`
			Name            string `json:"name"`
			TransactionType string `json:"transactionType"`
		} `json:"autoNumberList"`
	}
	if err := p.postReceiveRead(ctx, sess, "/accurate/vendor/init-receive-item.do", nil, &data, nil); err != nil {
		return nil, err
	}
	seen := make(map[int64]struct{})
	items := make([]ReceiveItemNumbering, 0, len(data.AutoNumberList))
	for _, raw := range data.AutoNumberList {
		if raw.ID <= 0 || raw.TransactionType != "RI" {
			continue
		}
		if _, duplicate := seen[raw.ID]; duplicate {
			continue
		}
		seen[raw.ID] = struct{}{}
		items = append(items, ReceiveItemNumbering{ID: raw.ID, Name: raw.Name})
	}
	return items, nil
}

// SearchReceiveItemVendors searches suppliers used by Receive Item.
func (p *Provider) SearchReceiveItemVendors(ctx context.Context, sess *accurate.TenantSession, q string, page, pageSize int) ([]ReceiveItemVendor, accurate.Pagination, error) {
	page, pageSize = receivingPage(page, pageSize)
	var data []struct {
		ID       int64  `json:"id"`
		VendorNo string `json:"vendorNo"`
		Name     string `json:"name"`
	}
	var pagination accurate.Pagination
	form := url.Values{"keywords": {strings.TrimSpace(q)}, "sp.page": {strconv.Itoa(page)}, "sp.pageSize": {strconv.Itoa(pageSize)}}
	if err := p.postReceiveRead(ctx, sess, "/accurate/vendor/lookup-search-vendor.do", form, &data, &pagination); err != nil {
		return nil, accurate.Pagination{}, err
	}
	items := make([]ReceiveItemVendor, 0, len(data))
	for _, raw := range data {
		if raw.ID > 0 {
			items = append(items, ReceiveItemVendor{ID: raw.ID, No: raw.VendorNo, Name: raw.Name})
		}
	}
	return items, pagination, nil
}

// SearchReceiveItemWarehouses searches active warehouses used by Receive Item.
func (p *Provider) SearchReceiveItemWarehouses(ctx context.Context, sess *accurate.TenantSession, q string, page, pageSize int) ([]ReceiveItemWarehouse, accurate.Pagination, error) {
	page, pageSize = receivingPage(page, pageSize)
	var data []struct {
		ID        int64  `json:"id"`
		Name      string `json:"name"`
		Suspended bool   `json:"suspended"`
	}
	var pagination accurate.Pagination
	form := url.Values{"keywords": {strings.TrimSpace(q)}, "sp.page": {strconv.Itoa(page)}, "sp.pageSize": {strconv.Itoa(pageSize)}}
	if err := p.postReceiveRead(ctx, sess, "/accurate/inventory/lookup-search-warehouse.do", form, &data, &pagination); err != nil {
		return nil, accurate.Pagination{}, err
	}
	items := make([]ReceiveItemWarehouse, 0, len(data))
	for _, raw := range data {
		if raw.ID > 0 && !raw.Suspended {
			items = append(items, ReceiveItemWarehouse{ID: raw.ID, Name: raw.Name})
		}
	}
	return items, pagination, nil
}

// GetReceiveItemVendor fetches the IDs required on the save payload.
func (p *Provider) GetReceiveItemVendor(ctx context.Context, sess *accurate.TenantSession, id int64) (ReceiveItemVendorDetail, error) {
	var data struct {
		ID         int64  `json:"id"`
		VendorNo   string `json:"vendorNo"`
		CurrencyID int64  `json:"currencyId"`
		BranchID   int64  `json:"branchId"`
	}
	if err := p.postReceiveRead(ctx, sess, "/accurate/vendor/detail-lookup-vendor.do", url.Values{"id": {strconv.FormatInt(id, 10)}}, &data, nil); err != nil {
		return ReceiveItemVendorDetail{}, err
	}
	return ReceiveItemVendorDetail{ID: data.ID, No: data.VendorNo, CurrencyID: data.CurrencyID, BranchID: data.BranchID}, nil
}

// GetReceiveItemInventory validates a Receive Item base-unit snapshot.
func (p *Provider) GetReceiveItemInventory(ctx context.Context, sess *accurate.TenantSession, id, vendorID int64) (ReceiveItemInventory, error) {
	var data struct {
		ID      int64  `json:"id"`
		No      string `json:"no"`
		Name    string `json:"name"`
		Unit1ID int64  `json:"unit1Id"`
		Unit1   struct {
			Name string `json:"name"`
		} `json:"unit1"`
		ManageSN      bool `json:"manageSN"`
		ManageExpired bool `json:"manageExpired"`
	}
	form := url.Values{"id": {strconv.FormatInt(id, 10)}, "vendorId": {strconv.FormatInt(vendorID, 10)}}
	if err := p.postReceiveRead(ctx, sess, "/accurate/inventory/detail-lookup-item-receive-item.do", form, &data, nil); err != nil {
		return ReceiveItemInventory{}, err
	}
	return ReceiveItemInventory{ID: data.ID, No: data.No, Name: data.Name, UnitID: data.Unit1ID, UnitName: data.Unit1.Name, ManageSN: data.ManageSN, ManageExpired: data.ManageExpired}, nil
}

func flattenReceiveMessages(raw json.RawMessage) ([]string, bool) {
	var keyed map[string][]string
	if err := json.Unmarshal(raw, &keyed); err != nil || len(keyed) == 0 {
		return nil, false
	}
	keys := make([]string, 0, len(keyed))
	for key := range keyed {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	messages := make([]string, 0)
	for _, key := range keys {
		messages = append(messages, keyed[key]...)
	}
	return messages, len(messages) > 0
}

const receiveDuplicateMessage = "Data ini tidak dapat disimpan karena sudah pernah tersimpan sebelumnya. Lakukan pemeriksaan pada data yang baru masuk"

func receiveRejected(raw json.RawMessage) ReceiveItemResult {
	messages, ok := flattenReceiveMessages(raw)
	if !ok {
		return ReceiveItemResult{State: ReceiveItemUnknown}
	}
	for _, message := range messages {
		if message == receiveDuplicateMessage {
			return ReceiveItemResult{State: ReceiveItemUnknown, Messages: messages}
		}
	}
	return ReceiveItemResult{State: ReceiveItemRejected, Messages: messages}
}

// EnqueueReceiveItem performs the one allowed asynchronous save POST.
func (p *Provider) EnqueueReceiveItem(ctx context.Context, sess *accurate.TenantSession, input ReceiveItemSave) (ReceiveItemResult, error) {
	type saveLine struct {
		Status      string  `json:"_status"`
		ItemID      int64   `json:"itemId"`
		DetailName  string  `json:"detailName"`
		Quantity    float64 `json:"quantity"`
		ItemUnitID  int64   `json:"itemUnitId"`
		UnitRatio   int     `json:"unitRatio"`
		WarehouseID int64   `json:"warehouseId"`
	}
	lines := make([]saveLine, 0, len(input.DetailItem))
	for _, line := range input.DetailItem {
		lines = append(lines, saveLine{Status: "insert", ItemID: line.ItemID, DetailName: line.DetailName, Quantity: line.Quantity, ItemUnitID: line.ItemUnitID, UnitRatio: 1, WarehouseID: line.WarehouseID})
	}
	payload := struct {
		ID               *int64     `json:"id"`
		UniqueDataNumber int64      `json:"uniqueDataNumber"`
		TypeAutoNumber   int64      `json:"typeAutoNumber"`
		VendorID         int64      `json:"vendorId"`
		CurrencyID       int64      `json:"currencyId"`
		BranchID         int64      `json:"branchId"`
		TransDate        string     `json:"transDate"`
		ShipDate         string     `json:"shipDate"`
		ReceiveNumber    string     `json:"receiveNumber"`
		Description      string     `json:"description"`
		DetailItem       []saveLine `json:"detailItem"`
		IgnoreWarning    bool       `json:"ignoreWarning"`
	}{
		UniqueDataNumber: input.UniqueDataNumber, TypeAutoNumber: input.TypeAutoNumber, VendorID: input.VendorID, CurrencyID: input.CurrencyID, BranchID: input.BranchID,
		TransDate: input.TransDate, ShipDate: input.ShipDate, ReceiveNumber: input.ReceiveNumber, Description: input.Description, DetailItem: lines, IgnoreWarning: false,
	}
	encoded, err := json.Marshal(payload)
	if err != nil {
		return ReceiveItemResult{}, err
	}
	body, err := p.Client().PostTenant(ctx, sess, "/accurate/vendor/bg-save-receive-item.do", url.Values{"_param": {string(encoded)}})
	if err != nil {
		return ReceiveItemResult{}, err
	}
	var envelope struct {
		S bool            `json:"s"`
		B string          `json:"b"`
		D json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil {
		return ReceiveItemResult{State: ReceiveItemUnknown}, nil
	}
	if !envelope.S {
		return receiveRejected(envelope.D), nil
	}
	if strings.TrimSpace(envelope.B) == "" {
		return ReceiveItemResult{State: ReceiveItemUnknown}, nil
	}
	return ReceiveItemResult{State: ReceiveItemPending, JobPID: envelope.B}, nil
}

// PollReceiveItem reads an already-enqueued tenant background job without enqueueing another save.
func (p *Provider) PollReceiveItem(ctx context.Context, sess *accurate.TenantSession, bgPID string) (ReceiveItemResult, error) {
	body, err := p.Client().PostTenant(ctx, sess, "/accurate/company/bg-proc-response.do", url.Values{"bgPid": {bgPID}})
	if err != nil {
		return ReceiveItemResult{}, err
	}
	var envelope struct {
		S bool            `json:"s"`
		D json.RawMessage `json:"d"`
	}
	if err := json.Unmarshal(body, &envelope); err != nil || !envelope.S || len(envelope.D) == 0 {
		return ReceiveItemResult{State: ReceiveItemUnknown}, nil
	}
	var job struct {
		BGPID    string `json:"bgPid"`
		Status   string `json:"status"`
		Response struct {
			S bool            `json:"s"`
			D json.RawMessage `json:"d"`
			R struct {
				ID     int64  `json:"id"`
				Number string `json:"number"`
			} `json:"r"`
		} `json:"response"`
	}
	if err := json.Unmarshal(envelope.D, &job); err != nil || job.BGPID != bgPID {
		return ReceiveItemResult{State: ReceiveItemUnknown}, nil
	}
	switch job.Status {
	case "RUNNING":
		return ReceiveItemResult{State: ReceiveItemPending, JobPID: bgPID}, nil
	case "FINISHED":
		if job.Response.S {
			if job.Response.R.ID <= 0 || strings.TrimSpace(job.Response.R.Number) == "" {
				return ReceiveItemResult{State: ReceiveItemUnknown}, nil
			}
			return ReceiveItemResult{State: ReceiveItemSaved, ID: job.Response.R.ID, Number: job.Response.R.Number}, nil
		}
		return receiveRejected(job.Response.D), nil
	default:
		return ReceiveItemResult{State: ReceiveItemUnknown}, nil
	}
}

// ViewReceiveItemIdentity reads only the header fields needed to prove reconciliation identity.
func (p *Provider) ViewReceiveItemIdentity(ctx context.Context, sess *accurate.TenantSession, id int64) (ReceiveItemIdentity, error) {
	var data struct {
		ID            int64  `json:"id"`
		Number        string `json:"number"`
		VendorID      int64  `json:"vendorId"`
		ReceiveNumber string `json:"receiveNumber"`
		Description   string `json:"description"`
	}
	if err := p.postReceiveRead(ctx, sess, "/accurate/vendor/view-receive-item.do", url.Values{"id": {strconv.FormatInt(id, 10)}}, &data, nil); err != nil {
		return ReceiveItemIdentity{}, err
	}
	return ReceiveItemIdentity{ID: data.ID, Number: data.Number, VendorID: data.VendorID, ReceiveNumber: data.ReceiveNumber, Description: data.Description}, nil
}
