package web

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"sort"
	"strconv"
	"strings"
	"github.com/awang-karisma/cim-warehouse-barcode/pkg/accurate"
)

func (p *Provider) ListWarehouses(ctx context.Context, query string, page, pageSize int) ([]accurate.Warehouse, accurate.Pagination, error) {
	sess, ok := p.TenantSession()
	if !ok {
		return nil, accurate.Pagination{}, accurate.ErrSessionExpired
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	form := url.Values{
		"_dsi":        {sess.DSI},
		"keywords":    {strings.TrimSpace(query)},
		"sp.page":     {strconv.Itoa(page)},
		"sp.pageSize": {strconv.Itoa(pageSize)},
	}
	respBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/lookup-search-warehouse.do", form)
	if err != nil {
		return nil, accurate.Pagination{}, err
	}
	var raw struct {
		S bool `json:"s"`
		D []struct {
			ID               int64  `json:"id"`
			Name             string `json:"name"`
			DefaultWarehouse bool   `json:"defaultWarehouse"`
			ScrapWarehouse   bool   `json:"scrapWarehouse"`
			Suspended        bool   `json:"suspended"`
		} `json:"d"`
		Sp accurate.Pagination `json:"sp"`
	}
	if err := json.Unmarshal(respBytes, &raw); err != nil {
		return nil, accurate.Pagination{}, fmt.Errorf("decode warehouse list: %w", err)
	}
	if !raw.S {
		return nil, accurate.Pagination{}, fmt.Errorf("accurate warehouse search returned error")
	}
	items := make([]accurate.Warehouse, 0, len(raw.D))
	for _, w := range raw.D {
		if w.ID <= 0 || w.Suspended {
			continue
		}
		items = append(items, accurate.Warehouse{
			ID:               w.ID,
			Name:             w.Name,
			DefaultWarehouse: w.DefaultWarehouse,
			ScrapWarehouse:   w.ScrapWarehouse,
			Suspended:        w.Suspended,
		})
	}
	return items, raw.Sp, nil
}

func (p *Provider) GetStockOpnameOrderDetail(ctx context.Context, orderID int64) (accurate.StockOpnameOrderDetail, error) {
	sess, ok := p.TenantSession()
	if !ok {
		return accurate.StockOpnameOrderDetail{}, accurate.ErrSessionExpired
	}
	if orderID <= 0 {
		return accurate.StockOpnameOrderDetail{}, fmt.Errorf("orderID must be positive")
	}
	form := url.Values{
		"_dsi": {sess.DSI},
		"id":   {strconv.FormatInt(orderID, 10)},
	}
	respBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/detail-stock-opname-order.do", form)
	if err != nil {
		return accurate.StockOpnameOrderDetail{}, err
	}
	var raw struct {
		S bool `json:"s"`
		D struct {
			ID          int64  `json:"id"`
			Number      string `json:"number"`
			TransDate   string `json:"transDate"`
			Status      string `json:"status"`
			StatusName  string `json:"statusName"`
			WarehouseID int64  `json:"warehouseId"`
			Warehouse   struct {
				ID   int64  `json:"id"`
				Name string `json:"name"`
			} `json:"warehouse"`
			DetailItem []struct {
				ID             int64               `json:"id"`
				ItemID         int64               `json:"itemId"`
				Quantity       accurate.FlexFloat  `json:"quantity"`
				QuantityResult *accurate.FlexFloat `json:"quantityResult"`
				HasOpname      bool                `json:"hasOpname"`
				ItemUnitID     int64               `json:"itemUnitId"`
				UnitRatio      accurate.FlexFloat  `json:"unitRatio"`
				Item           struct {
					ID               int64   `json:"id"`
					No               string  `json:"no"`
					Name             string  `json:"name"`
					UPCNo            *string `json:"upcNo"`
					SerialNumberType string  `json:"serialNumberType"`
				} `json:"item"`
				ItemUnit struct {
					ID   int64  `json:"id"`
					Name string `json:"name"`
				} `json:"itemUnit"`
			} `json:"detailItem"`
		} `json:"d"`
	}
	if err := json.Unmarshal(respBytes, &raw); err != nil {
		return accurate.StockOpnameOrderDetail{}, fmt.Errorf("decode stock opname order detail: %w", err)
	}
	if !raw.S {
		return accurate.StockOpnameOrderDetail{}, fmt.Errorf("stock opname order %d not found or error returned", orderID)
	}
	whID := raw.D.WarehouseID
	if whID == 0 {
		whID = raw.D.Warehouse.ID
	}
	lines := make([]accurate.StockOpnameOrderLine, 0, len(raw.D.DetailItem))
	for _, it := range raw.D.DetailItem {
		itemID := it.ItemID
		if itemID == 0 {
			itemID = it.Item.ID
		}
		unitID := it.ItemUnitID
		if unitID == 0 {
			unitID = it.ItemUnit.ID
		}
		unitName := strings.TrimSpace(it.ItemUnit.Name)
		if unitName == "" {
			unitName = "PCS"
		}
		ratio := it.UnitRatio.Float64()
		if ratio <= 0 {
			ratio = 1
		}
		upc := ""
		if it.Item.UPCNo != nil {
			upc = strings.TrimSpace(*it.Item.UPCNo)
		}
		var qtyRes *float64
		if it.QuantityResult != nil {
			v := it.QuantityResult.Float64()
			qtyRes = &v
		}
		lines = append(lines, accurate.StockOpnameOrderLine{
			OrderDetailID:    it.ID,
			AccurateItemID:   itemID,
			ItemNo:           strings.TrimSpace(it.Item.No),
			ItemName:         strings.TrimSpace(it.Item.Name),
			UPCNo:            accurate.ResolveBarcode(upc, it.Item.No),
			UnitID:           unitID,
			UnitName:         unitName,
			UnitRatio:        ratio,
			BookQty:          it.Quantity.Float64(),
			QuantityResult:   qtyRes,
			HasOpname:        it.HasOpname,
			SerialNumberType: strings.TrimSpace(it.Item.SerialNumberType),
			Units:            []accurate.ItemUnitOption{{UnitID: unitID, UnitName: unitName, Ratio: ratio}},
		})
	}
	return accurate.StockOpnameOrderDetail{
		ID:            raw.D.ID,
		Number:        raw.D.Number,
		TransDate:     raw.D.TransDate,
		Status:        raw.D.Status,
		StatusName:    raw.D.StatusName,
		WarehouseID:   whID,
		WarehouseName: raw.D.Warehouse.Name,
		Lines:         lines,
	}, nil
}

type webUnitFields struct {
	Unit1ID   *int64
	Unit1Name string
	Unit2ID   *int64
	Unit2Name string
	Ratio2    float64
	Unit3ID   *int64
	Unit3Name string
	Ratio3    float64
	Unit4ID   *int64
	Unit4Name string
	Ratio4    float64
	Unit5ID   *int64
	Unit5Name string
	Ratio5    float64
}

func buildUnitOptions(u webUnitFields) []accurate.ItemUnitOption {
	opts := make([]accurate.ItemUnitOption, 0, 5)
	seen := make(map[string]struct{})
	add := func(id *int64, name string, ratio float64) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := strings.ToUpper(name)
		if _, exists := seen[key]; exists {
			return
		}
		seen[key] = struct{}{}
		uid := int64(0)
		if id != nil {
			uid = *id
		}
		if ratio <= 0 {
			ratio = 1
		}
		opts = append(opts, accurate.ItemUnitOption{UnitID: uid, UnitName: name, Ratio: ratio})
	}
	add(u.Unit1ID, u.Unit1Name, 1)
	add(u.Unit2ID, u.Unit2Name, u.Ratio2)
	add(u.Unit3ID, u.Unit3Name, u.Ratio3)
	add(u.Unit4ID, u.Unit4Name, u.Ratio4)
	add(u.Unit5ID, u.Unit5Name, u.Ratio5)
	return opts
}

func (p *Provider) GetItemWarehouseDetail(ctx context.Context, itemID int64, warehouseID int64, warehouseName string) (accurate.OpnameItemDetail, error) {
	sess, ok := p.TenantSession()
	if !ok {
		return accurate.OpnameItemDetail{}, accurate.ErrSessionExpired
	}
	if itemID <= 0 {
		return accurate.OpnameItemDetail{}, fmt.Errorf("itemID must be positive")
	}
	idStr := strconv.FormatInt(itemID, 10)

	// 1. Fetch warehouse-specific stock balance from view-itemstock-bywarehouse.do
	stockBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/view-itemstock-bywarehouse.do", url.Values{
		"_dsi": {sess.DSI},
		"id":   {idStr},
	})
	if err != nil {
		return accurate.OpnameItemDetail{}, err
	}
	var stockResp struct {
		S bool `json:"s"`
		D struct {
			ID               int64              `json:"id"`
			No               string             `json:"no"`
			Name             string             `json:"name"`
			UPCNo            *string            `json:"upcNo"`
			ManageSN         bool               `json:"manageSN"`
			ManageExpired    bool               `json:"manageExpired"`
			SerialNumberType string             `json:"serialNumberType"`
			Unit1ID          *int64             `json:"unit1Id"`
			Unit2ID          *int64             `json:"unit2Id"`
			Ratio2           accurate.FlexFloat `json:"ratio2"`
			Unit3ID          *int64             `json:"unit3Id"`
			Ratio3           accurate.FlexFloat `json:"ratio3"`
			Unit4ID          *int64             `json:"unit4Id"`
			Ratio4           accurate.FlexFloat `json:"ratio4"`
			Unit5ID          *int64             `json:"unit5Id"`
			Ratio5           accurate.FlexFloat `json:"ratio5"`
			DetailWarehouse  []struct {
				ID            int64              `json:"id"`
				Name          string             `json:"name"`
				WarehouseName string             `json:"warehouseName"`
				Balance       accurate.FlexFloat `json:"balance"`
				Unit1Quantity accurate.FlexFloat `json:"unit1Quantity"`
			} `json:"detailWarehouseData"`
		} `json:"d"`
	}
	if err := json.Unmarshal(stockBytes, &stockResp); err != nil {
		return accurate.OpnameItemDetail{}, fmt.Errorf("decode warehouse stock: %w", err)
	}
	if !stockResp.S {
		return accurate.OpnameItemDetail{}, fmt.Errorf("item %d warehouse stock unavailable", itemID)
	}

	// 2. Fetch detail-item.do for exact unit names (unit1..unit5) and forceSN
	detBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/detail-item.do", url.Values{
		"_dsi": {sess.DSI},
		"id":   {idStr},
	})
	if err != nil {
		return accurate.OpnameItemDetail{}, err
	}
	var detResp struct {
		S bool `json:"s"`
		D struct {
			Unit1Name string             `json:"unit1Name"`
			Unit2Name string             `json:"unit2Name"`
			Unit3Name string             `json:"unit3Name"`
			Unit4Name string             `json:"unit4Name"`
			Unit5Name string             `json:"unit5Name"`
			ForceSN   bool               `json:"forceSN"`
			Unit1     *struct{ Name string `json:"name"` } `json:"unit1"`
			Unit2     *struct{ Name string `json:"name"` } `json:"unit2"`
			Unit3     *struct{ Name string `json:"name"` } `json:"unit3"`
			Unit4     *struct{ Name string `json:"name"` } `json:"unit4"`
			Unit5     *struct{ Name string `json:"name"` } `json:"unit5"`
		} `json:"d"`
	}
	if err := json.Unmarshal(detBytes, &detResp); err != nil {
		return accurate.OpnameItemDetail{}, fmt.Errorf("decode item detail: %w", err)
	}
	uName := func(flat string, nested *struct{ Name string `json:"name"` }) string {
		if strings.TrimSpace(flat) != "" {
			return strings.TrimSpace(flat)
		}
		if nested != nil {
			return strings.TrimSpace(nested.Name)
		}
		return ""
	}

	units := buildUnitOptions(webUnitFields{
		Unit1ID:   stockResp.D.Unit1ID,
		Unit1Name: uName(detResp.D.Unit1Name, detResp.D.Unit1),
		Unit2ID:   stockResp.D.Unit2ID,
		Unit2Name: uName(detResp.D.Unit2Name, detResp.D.Unit2),
		Ratio2:    stockResp.D.Ratio2.Float64(),
		Unit3ID:   stockResp.D.Unit3ID,
		Unit3Name: uName(detResp.D.Unit3Name, detResp.D.Unit3),
		Ratio3:    stockResp.D.Ratio3.Float64(),
		Unit4ID:   stockResp.D.Unit4ID,
		Unit4Name: uName(detResp.D.Unit4Name, detResp.D.Unit4),
		Ratio4:    stockResp.D.Ratio4.Float64(),
		Unit5ID:   stockResp.D.Unit5ID,
		Unit5Name: uName(detResp.D.Unit5Name, detResp.D.Unit5),
		Ratio5:    stockResp.D.Ratio5.Float64(),
	})

	whStock := 0.0
	resolvedWhName := warehouseName
	for _, wh := range stockResp.D.DetailWarehouse {
		if (warehouseID > 0 && wh.ID == warehouseID) || (warehouseID == 0 && warehouseName != "" && (strings.EqualFold(wh.Name, warehouseName) || strings.EqualFold(wh.WarehouseName, warehouseName))) {
			whStock = wh.Unit1Quantity.Float64()
			if whStock == 0 && wh.Balance.Float64() != 0 {
				whStock = wh.Balance.Float64()
			}
			if wh.Name != "" {
				resolvedWhName = wh.Name
			} else if wh.WarehouseName != "" {
				resolvedWhName = wh.WarehouseName
			}
			break
		}
	}

	upc := ""
	if stockResp.D.UPCNo != nil {
		upc = strings.TrimSpace(*stockResp.D.UPCNo)
	}
	return accurate.OpnameItemDetail{
		ID:               stockResp.D.ID,
		No:               strings.TrimSpace(stockResp.D.No),
		Name:             strings.TrimSpace(stockResp.D.Name),
		UPCNo:            accurate.ResolveBarcode(upc, stockResp.D.No),
		WarehouseID:      warehouseID,
		WarehouseName:    resolvedWhName,
		WarehouseStock:   whStock,
		Units:            units,
		ManageSN:         stockResp.D.ManageSN,
		ForceSN:          detResp.D.ForceSN,
		ManageExpired:    stockResp.D.ManageExpired,
		SerialNumberType: accurate.NormalizeSerialNumberType(stockResp.D.ManageSN, stockResp.D.SerialNumberType),
	}, nil
}

func (p *Provider) ListItemMasterMetadata(ctx context.Context, query string, page, pageSize int) ([]accurate.OpnameItemDetail, accurate.Pagination, error) {
	sess, ok := p.TenantSession()
	if !ok {
		return nil, accurate.Pagination{}, accurate.ErrSessionExpired
	}
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 200 {
		pageSize = 50
	}
	form := url.Values{
		"_dsi":            {sess.DSI},
		"fields":          {"id,no,name,upcNo,unit1Id,unit1Name,unit2Id,unit2Name,ratio2,unit3Id,unit3Name,ratio3,unit4Id,unit4Name,ratio4,unit5Id,unit5Name,ratio5,manageSN,forceSN,manageExpired,serialNumberType"},
		"filter.itemType": {string(accurate.InventoryItemType)},
		"keywords":        {strings.TrimSpace(query)},
		"sp.page":         {strconv.Itoa(page)},
		"sp.pageSize":     {strconv.Itoa(pageSize)},
	}
	respBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/search-item.do", form)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return nil, accurate.Pagination{}, accurate.ErrSessionExpired
		}
		return nil, accurate.Pagination{}, fmt.Errorf("failed to search item metadata: %w", err)
	}
	var raw struct {
		S  bool                `json:"s"`
		Sp accurate.Pagination `json:"sp"`
		D  []struct {
			ID               int64              `json:"id"`
			No               string             `json:"no"`
			Name             string             `json:"name"`
			UPCNo            *string            `json:"upcNo"`
			Unit1ID          *int64             `json:"unit1Id"`
			Unit1Name        string             `json:"unit1Name"`
			Unit2ID          *int64             `json:"unit2Id"`
			Unit2Name        *string            `json:"unit2Name"`
			Ratio2           accurate.FlexFloat `json:"ratio2"`
			Unit3ID          *int64             `json:"unit3Id"`
			Unit3Name        *string            `json:"unit3Name"`
			Ratio3           accurate.FlexFloat `json:"ratio3"`
			Unit4ID          *int64             `json:"unit4Id"`
			Unit4Name        *string            `json:"unit4Name"`
			Ratio4           accurate.FlexFloat `json:"ratio4"`
			Unit5ID          *int64             `json:"unit5Id"`
			Unit5Name        *string            `json:"unit5Name"`
			Ratio5           accurate.FlexFloat `json:"ratio5"`
			ManageSN         bool               `json:"manageSN"`
			ForceSN          bool               `json:"forceSN"`
			ManageExpired    bool               `json:"manageExpired"`
			SerialNumberType string             `json:"serialNumberType"`
		} `json:"d"`
	}
	if err := json.Unmarshal(respBytes, &raw); err != nil {
		return nil, accurate.Pagination{}, fmt.Errorf("decode item metadata: %w", err)
	}
	if !raw.S {
		return nil, accurate.Pagination{}, fmt.Errorf("search-item metadata error from Accurate")
	}
	strOrEmpty := func(s *string) string {
		if s == nil {
			return ""
		}
		return *s
	}
	items := make([]accurate.OpnameItemDetail, 0, len(raw.D))
	for _, it := range raw.D {
		upc := strOrEmpty(it.UPCNo)
		items = append(items, accurate.OpnameItemDetail{
			ID:   it.ID,
			No:   strings.TrimSpace(it.No),
			Name: strings.TrimSpace(it.Name),
			UPCNo: accurate.ResolveBarcode(upc, it.No),
			Units: buildUnitOptions(webUnitFields{
				Unit1ID:   it.Unit1ID,
				Unit1Name: it.Unit1Name,
				Unit2ID:   it.Unit2ID,
				Unit2Name: strOrEmpty(it.Unit2Name),
				Ratio2:    it.Ratio2.Float64(),
				Unit3ID:   it.Unit3ID,
				Unit3Name: strOrEmpty(it.Unit3Name),
				Ratio3:    it.Ratio3.Float64(),
				Unit4ID:   it.Unit4ID,
				Unit4Name: strOrEmpty(it.Unit4Name),
				Ratio4:    it.Ratio4.Float64(),
				Unit5ID:   it.Unit5ID,
				Unit5Name: strOrEmpty(it.Unit5Name),
				Ratio5:    it.Ratio5.Float64(),
			}),
			ManageSN:         it.ManageSN,
			ForceSN:          it.ForceSN,
			ManageExpired:    it.ManageExpired,
			SerialNumberType: accurate.NormalizeSerialNumberType(it.ManageSN, it.SerialNumberType),
		})
	}
	return items, raw.Sp, nil
}

func (p *Provider) ListItemWarehouseSerials(ctx context.Context, itemID, warehouseID int64) ([]accurate.ItemWarehouseSerial, error) {
	sess, ok := p.TenantSession()
	if !ok {
		return nil, accurate.ErrSessionExpired
	}
	if itemID <= 0 || warehouseID <= 0 {
		return nil, fmt.Errorf("itemID and warehouseID must be positive")
	}
	respBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/view-itemserialnumber-stock.do", url.Values{
		"_dsi":          {sess.DSI},
		"id":            {strconv.FormatInt(itemID, 10)},
		"snWarehouseId": {strconv.FormatInt(warehouseID, 10)},
	})
	if err != nil {
		return nil, err
	}
	var raw struct {
		S bool `json:"s"`
		D struct {
			Serials []struct {
				Number         string             `json:"number"`
				RemainingStock accurate.FlexFloat `json:"remainingStock"`
				ExpiredDate    *string            `json:"expiredDate"`
			} `json:"detailSerialNumberData"`
		} `json:"d"`
	}
	if err := json.Unmarshal(respBytes, &raw); err != nil {
		return nil, fmt.Errorf("decode warehouse serials: %w", err)
	}
	if !raw.S {
		return nil, fmt.Errorf("item serial stock error from Accurate")
	}
	out := make([]accurate.ItemWarehouseSerial, 0, len(raw.D.Serials))
	for _, s := range raw.D.Serials {
		if s.Number == "" || s.RemainingStock.Float64() <= 0 {
			continue
		}
		exp := ""
		if s.ExpiredDate != nil {
			exp = *s.ExpiredDate
		}
		out = append(out, accurate.ItemWarehouseSerial{
			Number:         s.Number,
			RemainingStock: s.RemainingStock.Float64(),
			ExpiredDate:    exp,
		})
	}
	return out, nil
}

func normalizeAccurateDate(raw string) string {
	s := strings.TrimSpace(raw)
	if len(s) == 10 && s[4] == '-' && s[7] == '-' {
		return s[8:10] + "/" + s[5:7] + "/" + s[0:4]
	}
	return s
}

func parseOpnameSaveErrors(raw json.RawMessage) (messages []string, hasWarnings bool, isDuplicate bool) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, false, false
	}
	var keyed map[string][]string
	if err := json.Unmarshal(raw, &keyed); err == nil && len(keyed) > 0 {
		keys := make([]string, 0, len(keyed))
		for k := range keyed {
			keys = append(keys, k)
			if strings.HasPrefix(k, "w_") {
				hasWarnings = true
			}
		}
		sort.Strings(keys)
		for _, k := range keys {
			for _, msg := range keyed[k] {
				if msg == receiveDuplicateMessage {
					isDuplicate = true
				}
				messages = append(messages, msg)
			}
		}
		return messages, hasWarnings, isDuplicate
	}
	var list []string
	if err := json.Unmarshal(raw, &list); err == nil && len(list) > 0 {
		for _, msg := range list {
			if msg == receiveDuplicateMessage {
				isDuplicate = true
			}
			messages = append(messages, msg)
		}
		return messages, false, isDuplicate
	}
	return nil, false, false
}

func (p *Provider) ListStockOpnameResultNumbering(ctx context.Context) ([]accurate.OpnameResultAutoNumber, error) {
	sess, ok := p.TenantSession()
	if !ok {
		return nil, accurate.ErrSessionExpired
	}
	respBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/init-stock-opname-result.do", url.Values{
		"_dsi": {sess.DSI},
	})
	if err != nil {
		return nil, err
	}
	var raw struct {
		S bool `json:"s"`
		D struct {
			AutoNumberList []struct {
				ID              int64  `json:"id"`
				Name            string `json:"name"`
				TransactionType string `json:"transactionType"`
				Suspended       bool   `json:"suspended"`
			} `json:"autoNumberList"`
		} `json:"d"`
	}
	if err := json.Unmarshal(respBytes, &raw); err != nil {
		return nil, fmt.Errorf("decode stock-opname-result numbering: %w", err)
	}
	if !raw.S {
		return nil, fmt.Errorf("stock-opname-result init returned error")
	}
	seen := make(map[int64]struct{})
	out := make([]accurate.OpnameResultAutoNumber, 0, len(raw.D.AutoNumberList))
	for _, item := range raw.D.AutoNumberList {
		if item.ID <= 0 || item.Suspended || (item.TransactionType != "" && item.TransactionType != "OPR") {
			continue
		}
		if _, dup := seen[item.ID]; dup {
			continue
		}
		seen[item.ID] = struct{}{}
		out = append(out, accurate.OpnameResultAutoNumber{ID: item.ID, Name: item.Name})
	}
	return out, nil
}

func (p *Provider) SaveStockOpnameResult(ctx context.Context, input accurate.OpnameResultSaveInput) (accurate.OpnameResultSaveOutput, error) {
	sess, ok := p.TenantSession()
	if !ok {
		return accurate.OpnameResultSaveOutput{}, accurate.ErrSessionExpired
	}
	if input.OpnameOrderID <= 0 {
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultRejected, Messages: []string{"Perintah Stok Opname (orderId) is required"}}, nil
	}
	if len(input.Lines) == 0 {
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultRejected, Messages: []string{"At least one counted item is required"}}, nil
	}

	form := url.Values{
		"_dsi":                   {sess.DSI},
		"param.id":               {""},
		"param.uniqueDataNumber": {strconv.FormatInt(input.UniqueDataNumber, 10)},
		"param.orderId":          {strconv.FormatInt(input.OpnameOrderID, 10)},
		"param.transDate":        {normalizeAccurateDate(input.TransDate)},
		"param.description":      {input.Description},
		"param.ignoreWarning":    {strconv.FormatBool(input.IgnoreWarning)},
	}
	if input.TypeAutoNumber > 0 {
		form.Set("param.typeAutoNumber", strconv.FormatInt(input.TypeAutoNumber, 10))
	}
	for i, line := range input.Lines {
		prefix := fmt.Sprintf("param.detailItem[%d]", i)
		ratio := line.UnitRatio
		if ratio <= 0 {
			ratio = 1
		}
		form.Set(prefix+".id", "")
		form.Set(prefix+"._status", "insert")
		form.Set(prefix+".seq", strconv.Itoa(i))
		form.Set(prefix+".itemId", strconv.FormatInt(line.AccurateItemID, 10))
		if line.ItemUnitID > 0 {
			form.Set(prefix+".itemUnitId", strconv.FormatInt(line.ItemUnitID, 10))
		}
		form.Set(prefix+".unitRatio", strconv.FormatFloat(ratio, 'f', -1, 64))
		form.Set(prefix+".quantity", strconv.FormatFloat(line.Quantity, 'f', -1, 64))

		for j, ser := range line.Serials {
			sPrefix := fmt.Sprintf("%s.detailSerialNumber[%d]", prefix, j)
			qty := ser.Quantity
			if qty <= 0 {
				qty = 1
			}
			form.Set(sPrefix+".id", "")
			form.Set(sPrefix+"._status", "insert")
			form.Set(sPrefix+".serialNumberNo", ser.SerialNumber)
			form.Set(sPrefix+".serialNumber.id", "")
			form.Set(sPrefix+".serialNumber.number", ser.SerialNumber)
			form.Set(sPrefix+".quantity", strconv.FormatFloat(qty, 'f', -1, 64))
			if exp := normalizeAccurateDate(ser.ExpiredDate); exp != "" {
				form.Set(sPrefix+".expiredDate", exp)
				form.Set(sPrefix+".serialNumber.expiredDate", exp)
			}
		}
	}

	respBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/save-stock-opname-result.do", form)
	if err != nil {
		if errors.Is(err, accurate.ErrSessionExpired) {
			return accurate.OpnameResultSaveOutput{}, err
		}
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown, Messages: []string{err.Error()}}, nil
	}

	var envelope struct {
		S bool            `json:"s"`
		D json.RawMessage `json:"d"`
		R struct {
			ID     int64  `json:"id"`
			Number string `json:"number"`
		} `json:"r"`
	}
	if err := json.Unmarshal(respBytes, &envelope); err != nil {
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown, Messages: []string{"Unable to parse Accurate response"}}, nil
	}
	if envelope.S {
		if envelope.R.ID <= 0 || strings.TrimSpace(envelope.R.Number) == "" {
			return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown, Messages: []string{"Accurate returned success without document identity"}}, nil
		}
		return accurate.OpnameResultSaveOutput{
			State:  accurate.OpnameResultSaved,
			ID:     envelope.R.ID,
			Number: envelope.R.Number,
		}, nil
	}
	msgs, hasWarnings, isDuplicate := parseOpnameSaveErrors(envelope.D)
	if isDuplicate || len(msgs) == 0 {
		return accurate.OpnameResultSaveOutput{State: accurate.OpnameResultUnknown, Messages: msgs}, nil
	}
	return accurate.OpnameResultSaveOutput{
		State:       accurate.OpnameResultRejected,
		HasWarnings: hasWarnings,
		Messages:    msgs,
	}, nil
}

func (p *Provider) FindStockOpnameResultByMarker(ctx context.Context, marker string) (*accurate.OpnameResultIdentity, error) {
	sess, ok := p.TenantSession()
	if !ok {
		return nil, accurate.ErrSessionExpired
	}
	marker = strings.TrimSpace(marker)
	if marker == "" {
		return nil, fmt.Errorf("marker is required")
	}
	respBytes, err := p.client.PostTenant(ctx, sess, "/accurate/inventory/search-stock-opname-result.do", url.Values{
		"_dsi":        {sess.DSI},
		"keywords":    {marker},
		"sp.page":     {"1"},
		"sp.pageSize": {"20"},
	})
	if err != nil {
		return nil, err
	}
	var raw struct {
		S bool `json:"s"`
		D []struct {
			ID          int64   `json:"id"`
			Number      string  `json:"number"`
			Description *string `json:"description"`
		} `json:"d"`
	}
	if err := json.Unmarshal(respBytes, &raw); err != nil {
		return nil, fmt.Errorf("decode search stock-opname-result: %w", err)
	}
	if !raw.S {
		return nil, fmt.Errorf("search stock-opname-result returned error")
	}
	for _, row := range raw.D {
		desc := ""
		if row.Description != nil {
			desc = *row.Description
		}
		if row.ID > 0 && row.Number != "" && strings.Contains(desc, marker) {
			return &accurate.OpnameResultIdentity{
				ID:          row.ID,
				Number:      row.Number,
				Description: desc,
			}, nil
		}
	}
	return nil, nil
}
